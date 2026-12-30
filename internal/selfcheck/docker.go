package selfcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"

	"github.com/slemmercs/rclone-bisync/internal/models"
)

// detectContainer returns true when running inside a Linux container.
func detectContainer(envGetter func(string) string) bool {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	if _, err := os.Stat("/run/.containerenv"); err == nil {
		return true
	}
	if data, err := os.ReadFile("/proc/1/cgroup"); err == nil {
		s := string(data)
		if strings.Contains(s, "docker") || strings.Contains(s, "containerd") || strings.Contains(s, "kubepods") || strings.Contains(s, "podman") {
			return true
		}
	}
	if envGetter != nil && envGetter("container") != "" {
		return true
	}
	return false
}

// checkDockerRuntime inspects container-specific UID/PUID, exposure, and rclone.conf health.
func checkDockerRuntime(opts Options, isContainer bool) []models.SelfCheckItem {
	var items []models.SelfCheckItem
	if isContainer {
		items = append(items, checkContainerUID(opts), checkDashboardExposure(opts))
	}
	if opts.Config != nil && opts.Config.RcloneConfigFile != "" {
		items = append(items, checkRcloneConfigFile(opts.Config.RcloneConfigFile))
	}
	if isContainer && opts.Config != nil && opts.Config.BaseDir != "" {
		logsDir := filepath.Join(opts.Config.BaseDir, "logs")
		if info, err := os.Stat(logsDir); err == nil && info.IsDir() {
			status, msg, hint := models.SelfCheckStatusPass, "Container log directory is writable", ""
			if !isDirWritable(logsDir) {
				status = models.SelfCheckStatusWarn
				msg = "Container log directory is not writable"
				hint = "Ensure /config/bisync-hub/logs is mounted :rw and writable by PUID:PGID."
			}
			items = append(items, models.SelfCheckItem{
				ID: "docker_logs_dir", Category: "docker", Name: "Container Log Directory",
				Status: status, Message: msg, Detail: logsDir, Hint: hint,
			})
		}
	}
	return items
}

// checkContainerUID distinguishes PUID=0 configuration from invoking `docker exec` without `--user`.
func checkContainerUID(opts Options) models.SelfCheckItem {
	euid := opts.getEUID()
	puid := strings.TrimSpace(opts.getEnv("PUID"))
	pgid := strings.TrimSpace(opts.getEnv("PGID"))
	item := models.SelfCheckItem{ID: "docker_uid", Category: "docker", Name: "Container User & PUID"}

	if puid == "0" {
		item.Status = models.SelfCheckStatusWarn
		item.Message = "Container is configured with PUID=0 (root)"
		item.Hint = "Running with PUID=0 is discouraged; set a non-root PUID/PGID matching your host user."
		return item
	}
	if euid == 0 {
		suggested := "$PUID:$PGID"
		if puid != "" && pgid != "" {
			suggested = puid + ":" + pgid
		} else if puid != "" {
			suggested = puid
		}
		item.Status = models.SelfCheckStatusWarn
		item.Message = "Self-check is running as UID 0 inside the container (PUID is non-root)"
		item.Detail = "Effective UID 0 bypasses standard Unix permission checks on mounted directories."
		item.Hint = "Run: docker exec --user " + suggested + " bisync-hub bisync-hub selfcheck"
		return item
	}
	item.Status = models.SelfCheckStatusPass
	if puid != "" && pgid != "" {
		item.Message = "Running as non-root user (PUID=" + puid + ", PGID=" + pgid + ")"
	} else {
		item.Message = "Running as non-root user"
	}
	return item
}

// checkDashboardExposure warns when DASHBOARD_HOST=0.0.0.0 without DASHBOARD_API_KEY.
func checkDashboardExposure(opts Options) models.SelfCheckItem {
	host := strings.TrimSpace(opts.getEnv("DASHBOARD_HOST"))
	apiKey := opts.getEnv("DASHBOARD_API_KEY")
	if opts.Config != nil && opts.Config.DashboardAPIKey != "" {
		apiKey = opts.Config.DashboardAPIKey
	}
	if host == "0.0.0.0" && strings.TrimSpace(apiKey) == "" {
		return models.SelfCheckItem{
			ID: "docker_dashboard_auth", Category: "docker", Name: "Dashboard Exposure & API Key",
			Status:  models.SelfCheckStatusWarn,
			Message: "DASHBOARD_HOST=0.0.0.0 with empty DASHBOARD_API_KEY",
			Hint:    "Keep port 8080 bound to 127.0.0.1 behind a reverse proxy or configure DASHBOARD_API_KEY.",
		}
	}
	return models.SelfCheckItem{
		ID: "docker_dashboard_auth", Category: "docker", Name: "Dashboard Exposure & API Key",
		Status: models.SelfCheckStatusPass, Message: "Dashboard exposure configuration looks safe",
	}
}

// checkRcloneConfigFile validates rclone.conf is not a symlink, checks writability, and scans for UTF-8 BOM/CRLF.
// Uses os.OpenRoot to avoid symlink escapes and never modifies the file.
func checkRcloneConfigFile(cfgPath string) models.SelfCheckItem {
	item := models.SelfCheckItem{ID: "rclone_config_file", Category: "docker", Name: "Rclone Configuration File", Detail: cfgPath}
	dir, base := filepath.Dir(cfgPath), filepath.Base(cfgPath)

	if fi, err := os.Lstat(dir); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		item.Status, item.Message = models.SelfCheckStatusFail, "rclone config directory is a symlink"
		item.Hint = "Mount a real directory at /config/rclone instead of a symlink."
		return item
	}
	fi, err := os.Lstat(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			item.Status, item.Message = models.SelfCheckStatusWarn, "rclone.conf does not exist yet"
			item.Hint = "Configure a remote via the dashboard or mount an existing rclone.conf."
			return item
		}
		item.Status, item.Message, item.Detail = models.SelfCheckStatusFail, "Cannot inspect rclone.conf", err.Error()
		return item
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		item.Status, item.Message = models.SelfCheckStatusFail, "rclone.conf is a symlink"
		item.Hint = "Replace the symlink with a regular file so atomic OAuth token refreshes stay confined."
		return item
	}

	var warnings []string
	if !isDirWritable(dir) || !isFileWritable(cfgPath) {
		warnings = append(warnings, "read-only (OAuth token refresh requires :rw local mount)")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		item.Status, item.Message, item.Detail = models.SelfCheckStatusFail, "Cannot open rclone config directory", err.Error()
		return item
	}
	defer root.Close()

	data, err := root.ReadFile(base)
	if err != nil {
		item.Status, item.Message, item.Detail = models.SelfCheckStatusFail, "Cannot read rclone.conf", err.Error()
		return item
	}
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		warnings = append(warnings, "contains UTF-8 BOM")
	}
	if bytes.Contains(data, []byte("\r\n")) {
		warnings = append(warnings, "contains CRLF line endings")
	}
	if len(warnings) > 0 {
		item.Status = models.SelfCheckStatusWarn
		item.Message = "rclone.conf warning: " + strings.Join(warnings, "; ")
		item.Hint = "Ensure /config/rclone is mounted :rw and convert rclone.conf to UTF-8 (no BOM) with LF line endings."
		return item
	}
	item.Status, item.Message = models.SelfCheckStatusPass, "rclone.conf is a regular writable file with clean LF encoding"
	return item
}
