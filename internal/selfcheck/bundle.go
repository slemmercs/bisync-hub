package selfcheck

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/core/logger"
	"github.com/slemmercs/rclone-bisync/internal/core/security"
	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/profiles"
)

const (
	defaultMaxLogLines = 500
	defaultMaxLogBytes = 512 * 1024
	redactedURL        = "[REDACTED_URL]"
)

// BundleOptions configures redacted diagnostic zip generation.
type BundleOptions struct {
	Report      models.SelfCheckReport
	Config      *config.Config
	Profiles    []*profiles.Profile
	MaxLogLines int
	MaxLogBytes int
}

// BuildDiagnosticBundle creates an in-memory zip archive containing:
// - selfcheck-report.json (redacted)
// - config-sanitized.json (allowlisted non-secret metadata, redacted)
// - logs/*.log (bounded tails scrubbed with logger.MaskLine, token regexes, and configured webhook/watchdog URLs)
// Never includes rclone.conf, rc-secrets.env, raw bisync.env, audit.db, or transfers.db.
func BuildDiagnosticBundle(opts BundleOptions) ([]byte, error) {
	maxLines := opts.MaxLogLines
	if maxLines <= 0 {
		maxLines = defaultMaxLogLines
	}
	maxBytes := opts.MaxLogBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxLogBytes
	}

	secretURLs := collectSecretURLs(opts.Config)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// 1. selfcheck-report.json
	reportBytes, err := marshalRedactedJSON(opts.Report, secretURLs)
	if err != nil {
		return nil, fmt.Errorf("marshal selfcheck report: %w", err)
	}
	if err := addZipEntry(zw, "selfcheck-report.json", reportBytes); err != nil {
		return nil, err
	}

	// 2. config-sanitized.json
	sanitized := buildSanitizedConfig(opts.Config, opts.Profiles)
	cfgBytes, err := marshalRedactedJSON(sanitized, secretURLs)
	if err != nil {
		return nil, fmt.Errorf("marshal sanitized config: %w", err)
	}
	if err := addZipEntry(zw, "config-sanitized.json", cfgBytes); err != nil {
		return nil, err
	}

	// 3. Bounded redacted log tails
	if opts.Config != nil {
		logCandidates := []struct {
			zipName string
			paths   []string
		}{
			{
				zipName: "logs/bisync.log",
				paths: []string{
					opts.Config.LogFile,
					joinIfBase(opts.Config.BaseDir, "logs", "bisync.log"),
					joinIfBase(opts.Config.BaseDir, "bisync.log"),
				},
			},
			{
				zipName: "logs/rclone-daemon.log",
				paths: []string{
					joinIfBase(opts.Config.BaseDir, "rclone-daemon.log"),
					joinIfBase(opts.Config.BaseDir, "logs", "rclone-daemon.log"),
				},
			},
			{
				zipName: "logs/bisync-hub.log",
				paths: []string{
					joinIfBase(opts.Config.BaseDir, "bisync-hub.log"),
					joinIfBase(opts.Config.BaseDir, "logs", "bisync-hub.log"),
				},
			},
		}
		for _, cand := range logCandidates {
			for _, p := range cand.paths {
				if p == "" {
					continue
				}
				tail, ok, readErr := readRedactedLogTail(p, maxLines, maxBytes, secretURLs)
				if readErr != nil || !ok {
					continue
				}
				if err := addZipEntry(zw, cand.zipName, tail); err != nil {
					return nil, err
				}
				break
			}
		}
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("finalize zip archive: %w", err)
	}
	return buf.Bytes(), nil
}

// WriteBundleAtomic writes diagnostic bundle bytes atomically with mode 0600 using a random temp file.
func WriteBundleAtomic(targetPath string, data []byte) error {
	clean := filepath.Clean(targetPath)
	dir := filepath.Dir(clean)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(clean)+".tmp.*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, clean); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func addZipEntry(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func joinIfBase(base string, elems ...string) string {
	if base == "" {
		return ""
	}
	parts := append([]string{base}, elems...)
	return filepath.Join(parts...)
}

func collectSecretURLs(cfg *config.Config) []string {
	if cfg == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if _, exists := seen[trimmed]; exists {
			return
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	add(cfg.WebhookURL)
	for _, entry := range strings.Split(cfg.WebhookURLs, ",") {
		add(entry)
	}
	add(cfg.WatchdogPingURL)
	for _, h := range strings.Split(cfg.WebhookHeaders, "\n") {
		if _, val, ok := strings.Cut(h, ":"); ok {
			add(val)
		}
	}
	// Also strip trailing-slash variants so slightly normalized URLs are redacted.
	for _, u := range append([]string(nil), out...) {
		if trimmed := strings.TrimRight(u, "/"); trimmed != "" && trimmed != u {
			add(trimmed)
		}
	}
	return out
}

func scrubLine(line string, secretURLs []string) string {
	out := logger.MaskLine(line)
	for _, pat := range security.SensitiveValueRegexes {
		out = pat.ReplaceAllString(out, security.RedactedString)
	}
	for _, u := range secretURLs {
		if u != "" && strings.Contains(out, u) {
			out = strings.ReplaceAll(out, u, redactedURL)
		}
	}
	return out
}

func marshalRedactedJSON(v interface{}, secretURLs []string) ([]byte, error) {
	redacted := security.RedactSecrets(v)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(redacted); err != nil {
		return nil, err
	}
	s := buf.String()
	for _, u := range secretURLs {
		if u != "" && strings.Contains(s, u) {
			s = strings.ReplaceAll(s, u, redactedURL)
		}
	}
	return []byte(s), nil
}

func readRedactedLogTail(logPath string, maxLines, maxBytes int, secretURLs []string) ([]byte, bool, error) {
	root, err := os.OpenRoot(filepath.Dir(logPath))
	if err != nil {
		return nil, false, err
	}
	defer root.Close()

	f, err := root.Open(filepath.Base(logPath))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	limit := int64(maxBytes)
	if info.Size() > limit {
		if _, err := f.Seek(info.Size()-limit, io.SeekStart); err != nil {
			return nil, false, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return nil, false, err
	}

	lines := strings.Split(string(data), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	for i, line := range lines {
		lines[i] = scrubLine(strings.TrimRight(line, "\r"), secretURLs)
	}
	return []byte(strings.Join(lines, "\n")), true, nil
}

func buildSanitizedConfig(cfg *config.Config, profs []*profiles.Profile) map[string]interface{} {
	out := map[string]interface{}{
		"profiles_count": len(profs),
	}
	if cfg != nil {
		out["rc_host"] = cfg.RCHost
		out["rc_port"] = cfg.RCPort
		out["rc_auth_enabled"] = cfg.RCAuthEnabled
		out["mcp_enabled"] = cfg.MCPEnabled
		out["mcp_host"] = cfg.MCPHost
		out["mcp_port"] = cfg.MCPPort
		out["dashboard_api_key_set"] = strings.TrimSpace(cfg.DashboardAPIKey) != ""
		out["webhook_url_set"] = strings.TrimSpace(cfg.WebhookURL) != "" || strings.TrimSpace(cfg.WebhookURLs) != ""
		out["webhook_mode"] = cfg.WebhookMode
		out["watchdog_ping_url_set"] = strings.TrimSpace(cfg.WatchdogPingURL) != ""
		out["allowed_local_roots"] = cfg.AllowedLocalRoots
		out["min_free_space_gb"] = cfg.MinFreeSpaceGB
		out["preflight_remote_probe"] = cfg.PreflightRemoteProbe
		out["review_backup_ttl_hours"] = cfg.ReviewBackupTTLHours
		out["review_backup_max_size_mb"] = cfg.ReviewBackupMaxSizeMB
		out["debug_mode"] = cfg.DebugMode
		out["features"] = cfg.Features
	}
	var summaries []map[string]interface{}
	for _, p := range profs {
		if p == nil {
			continue
		}
		summaries = append(summaries, map[string]interface{}{
			"id":                p.ID,
			"name":              p.Name,
			"enabled":           p.Enabled,
			"archived":          p.Archived,
			"remote":            p.Remote,
			"schedule":          p.Schedule,
			"review_mode":       p.ReviewMode,
			"notification_pref": p.NotificationPref,
		})
	}
	out["profiles"] = summaries
	return out
}
