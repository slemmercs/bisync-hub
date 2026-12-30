package selfcheck

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/core/lock"
	"github.com/slemmercs/rclone-bisync/internal/core/notifier"
	"github.com/slemmercs/rclone-bisync/internal/core/preflight"
	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/profiles"
	"golang.org/x/sys/unix"
)

const (
	minRcloneMajor = 1
	minRcloneMinor = 60
)

var rcloneVersionRegex = regexp.MustCompile(`rclone\s+v?(\d+)\.(\d+)(?:\.(\d+))?`)

// Options configures a self-check run with injectable dependencies for tests.
type Options struct {
	Config      *config.Config
	Profiles    []*profiles.Profile
	Version     string
	Offline     bool
	IsContainer *bool

	LookPath    func(file string) (string, error)
	RunCommand  func(ctx context.Context, name string, args ...string) ([]byte, error)
	ProbeClient preflight.RemoteProbeClient
	Statfs      preflight.StatfsFunc
	CheckPID    func(pid int) bool
	GetEnv      func(key string) string
	GetEUID     func() int
	DaemonPing  func(ctx context.Context) error
	Now         func() time.Time
}

func (o Options) getEnv(key string) string {
	if o.GetEnv != nil {
		return o.GetEnv(key)
	}
	return os.Getenv(key)
}

func (o Options) getEUID() int {
	if o.GetEUID != nil {
		return o.GetEUID()
	}
	return os.Geteuid()
}

func (o Options) lookPath(file string) (string, error) {
	if o.LookPath != nil {
		return o.LookPath(file)
	}
	return exec.LookPath(file)
}

func (o Options) runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	if o.RunCommand != nil {
		return o.RunCommand(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- fixed "rclone version" command
	return cmd.CombinedOutput()
}

func (o Options) checkPID(pid int) bool {
	if o.CheckPID != nil {
		return o.CheckPID(pid)
	}
	return lock.CheckPIDExists(pid)
}

func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

// Run executes all read-only self-checks and returns a structured SelfCheckReport.
func Run(ctx context.Context, opts Options) models.SelfCheckReport {
	isContainer := detectContainer(opts.getEnv)
	if opts.IsContainer != nil {
		isContainer = *opts.IsContainer
	}

	var checks []models.SelfCheckItem
	checks = append(checks, checkRcloneBinary(ctx, opts))
	checks = append(checks, checkSQLiteDatabases(ctx, opts)...)
	checks = append(checks, checkLocalRootsAndDisk(opts, isContainer)...)
	checks = append(checks, checkCanaries(opts)...)
	checks = append(checks, checkRemoteProbes(ctx, opts)...)
	checks = append(checks, checkDaemonAndLock(ctx, opts)...)
	checks = append(checks, checkDockerRuntime(opts, isContainer)...)

	summary := models.SelfCheckSummary{Total: len(checks)}
	for _, c := range checks {
		switch c.Status {
		case models.SelfCheckStatusPass:
			summary.Pass++
		case models.SelfCheckStatusWarn:
			summary.Warn++
		case models.SelfCheckStatusFail:
			summary.Fail++
		}
	}

	overall := models.SelfCheckStatusPass
	if summary.Fail > 0 {
		overall = models.SelfCheckStatusFail
	} else if summary.Warn > 0 {
		overall = models.SelfCheckStatusWarn
	}

	ver := opts.Version
	if ver == "" {
		ver = "dev"
	}

	return models.SelfCheckReport{
		Status:  overall,
		Summary: summary,
		Checks:  checks,
		SystemInfo: models.SelfCheckSystemInfo{
			Version:     ver,
			GoVersion:   runtime.Version(),
			OS:          runtime.GOOS,
			Arch:        runtime.GOARCH,
			IsContainer: isContainer,
			IsHeadless:  notifier.IsHeadless(),
			EUID:        opts.getEUID(),
			PUID:        strings.TrimSpace(opts.getEnv("PUID")),
			PGID:        strings.TrimSpace(opts.getEnv("PGID")),
			Offline:     opts.Offline,
		},
		Timestamp: opts.now().UTC().Format(time.RFC3339),
	}
}

func checkRcloneBinary(ctx context.Context, opts Options) models.SelfCheckItem {
	item := models.SelfCheckItem{ID: "rclone_binary", Category: "rclone", Name: "Rclone Binary & Version"}
	binPath, err := opts.lookPath("rclone")
	if err != nil {
		item.Status, item.Message = models.SelfCheckStatusFail, "rclone binary not found in PATH"
		item.Hint = "Install rclone >= 1.60 or ensure it is mounted on PATH."
		return item
	}
	out, err := opts.runCommand(ctx, binPath, "version")
	if err != nil {
		item.Status, item.Message, item.Detail, item.Hint = models.SelfCheckStatusFail, "Failed to execute rclone version", binPath, err.Error()
		return item
	}
	firstLine := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	item.Detail = fmt.Sprintf("%s (%s)", firstLine, binPath)

	m := rcloneVersionRegex.FindStringSubmatch(firstLine)
	if len(m) < 3 {
		item.Status, item.Message = models.SelfCheckStatusWarn, "Could not parse rclone version output"
		return item
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < minRcloneMajor || (major == minRcloneMajor && minor < minRcloneMinor) {
		item.Status = models.SelfCheckStatusWarn
		item.Message = fmt.Sprintf("rclone version %d.%d is older than recommended %d.%d", major, minor, minRcloneMajor, minRcloneMinor)
		item.Hint = "Upgrade rclone to 1.60+ for full bisync compatibility."
		return item
	}
	item.Status, item.Message = models.SelfCheckStatusPass, fmt.Sprintf("rclone %d.%d detected", major, minor)
	return item
}

func checkRemoteProbes(ctx context.Context, opts Options) []models.SelfCheckItem {
	if opts.Offline {
		return []models.SelfCheckItem{{ID: "remotes_probe", Category: "remotes", Name: "Remote OAuth & Reachability", Status: models.SelfCheckStatusWarn, Message: "Skipped (--offline mode enabled)"}}
	}
	seen := make(map[string]string)
	for _, p := range opts.Profiles {
		if p != nil && p.Enabled {
			remoteSpec := strings.TrimSpace(p.Remote)
			if remoteSpec != "" && !strings.Contains(remoteSpec, ":") {
				remoteSpec += ":" + strings.TrimLeft(p.RemotePath, "/")
			} else if remoteSpec == "" {
				remoteSpec = p.RemotePath
			}
			if r := preflight.ExtractRemoteName(remoteSpec); r != "" {
				seen[r] = remoteSpec
			}
		}
	}
	if len(seen) == 0 && opts.Config != nil {
		if r := preflight.ExtractRemoteName(opts.Config.RemotePath); r != "" {
			seen[r] = opts.Config.RemotePath
		}
	}
	if len(seen) == 0 {
		return []models.SelfCheckItem{{ID: "remotes_probe", Category: "remotes", Name: "Remote OAuth & Reachability", Status: models.SelfCheckStatusPass, Message: "No configured cloud remotes for enabled profiles"}}
	}
	if opts.ProbeClient == nil {
		return []models.SelfCheckItem{{ID: "remotes_probe", Category: "remotes", Name: "Remote OAuth & Reachability", Status: models.SelfCheckStatusWarn, Message: "Skipped (RC daemon probe client unavailable)", Hint: "Start the dashboard/daemon or rerun without --offline once rclone rcd is reachable."}}
	}
	var names []string
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	var items []models.SelfCheckItem
	for _, name := range names {
		res := preflight.ProbeRemoteHealth(ctx, seen[name], opts.ProbeClient, preflight.DefaultRemoteProbeTimeout)
		status := models.SelfCheckStatusPass
		if !res.OK {
			status = models.SelfCheckStatusFail
		}
		items = append(items, models.SelfCheckItem{ID: "remote_" + sanitizeID(name), Category: "remotes", Name: "Remote: " + name, Status: status, Message: res.Message, Hint: res.Guidance})
	}
	return items
}

func isDirReadable(path string) bool  { return unix.Access(path, unix.R_OK|unix.X_OK) == nil }
func isDirWritable(path string) bool  { return unix.Access(path, unix.W_OK|unix.X_OK) == nil }
func isFileWritable(path string) bool { return unix.Access(path, unix.W_OK) == nil }

func sanitizeID(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if res := strings.Trim(b.String(), "_"); res != "" {
		return res
	}
	return "default"
}
