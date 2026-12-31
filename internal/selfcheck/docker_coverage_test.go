package selfcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/models"
)

func TestCheckDockerRuntimeAndContainerUID(t *testing.T) {
	tmp := t.TempDir()
	logsDir := filepath.Join(tmp, "logs")
	if err := os.MkdirAll(logsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	rcConf := filepath.Join(tmp, "rclone.conf")
	if err := os.WriteFile(rcConf, []byte("[remote]\ntype = memory\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := Options{
		Config: &config.Config{
			BaseDir:          tmp,
			RcloneConfigFile: rcConf,
		},
		GetEUID: func() int { return 0 },
		GetEnv: func(k string) string {
			switch k {
			case "PUID":
				return "1000"
			case "PGID":
				return "1000"
			case "DASHBOARD_HOST":
				return "0.0.0.0"
			default:
				return ""
			}
		},
	}

	items := checkDockerRuntime(opts, true)
	if len(items) < 4 {
		t.Fatalf("expected at least 4 docker checks, got %d: %+v", len(items), items)
	}
	var uidItem, authItem models.SelfCheckItem
	for _, it := range items {
		switch it.ID {
		case "docker_uid":
			uidItem = it
		case "docker_dashboard_auth":
			authItem = it
		}
	}
	if uidItem.Status != models.SelfCheckStatusWarn || !strings.Contains(uidItem.Hint, "1000:1000") {
		t.Fatalf("unexpected docker_uid item: %+v", uidItem)
	}
	if authItem.Status != models.SelfCheckStatusWarn {
		t.Fatalf("expected docker_dashboard_auth warn for 0.0.0.0 without API key, got %+v", authItem)
	}

	// PUID=0 branch
	optsRoot := opts
	optsRoot.GetEnv = func(k string) string {
		if k == "PUID" {
			return "0"
		}
		return ""
	}
	if got := checkContainerUID(optsRoot); got.Status != models.SelfCheckStatusWarn || !strings.Contains(got.Message, "PUID=0") {
		t.Fatalf("expected PUID=0 warning, got %+v", got)
	}

	// Non-root with PUID/PGID
	optsNonRoot := opts
	optsNonRoot.GetEUID = func() int { return 1000 }
	if got := checkContainerUID(optsNonRoot); got.Status != models.SelfCheckStatusPass || !strings.Contains(got.Message, "PUID=1000") {
		t.Fatalf("expected non-root pass, got %+v", got)
	}

	// Non-root without PUID/PGID
	optsAnon := optsNonRoot
	optsAnon.GetEnv = func(string) string { return "" }
	if got := checkContainerUID(optsAnon); got.Status != models.SelfCheckStatusPass {
		t.Fatalf("expected non-root pass without PUID, got %+v", got)
	}

	// EUID=0 with PUID only (no PGID)
	optsPuidOnly := opts
	optsPuidOnly.GetEnv = func(k string) string {
		if k == "PUID" {
			return "1001"
		}
		return ""
	}
	if got := checkContainerUID(optsPuidOnly); !strings.Contains(got.Hint, "1001") {
		t.Fatalf("expected PUID-only hint, got %+v", got)
	}

	// Dashboard auth with API key configured
	optsAuthOK := opts
	optsAuthOK.Config = &config.Config{BaseDir: tmp, DashboardAPIKey: "secret"}
	if got := checkDashboardExposure(optsAuthOK); got.Status != models.SelfCheckStatusPass {
		t.Fatalf("expected safe dashboard auth with API key, got %+v", got)
	}
}

func TestCheckRcloneConfigFile_EdgeCases(t *testing.T) {
	tmp := t.TempDir()

	// Missing file -> warn
	if got := checkRcloneConfigFile(filepath.Join(tmp, "missing.conf")); got.Status != models.SelfCheckStatusWarn {
		t.Fatalf("expected warn for missing rclone.conf, got %+v", got)
	}

	// Symlink file -> fail
	realFile := filepath.Join(tmp, "real.conf")
	if err := os.WriteFile(realFile, []byte("[r]\ntype=memory\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	symFile := filepath.Join(tmp, "sym.conf")
	if err := os.Symlink(realFile, symFile); err != nil {
		t.Fatal(err)
	}
	if got := checkRcloneConfigFile(symFile); got.Status != models.SelfCheckStatusFail {
		t.Fatalf("expected fail for symlink rclone.conf, got %+v", got)
	}

	// Symlink parent dir -> fail
	symDir := filepath.Join(tmp, "symdir")
	if err := os.Symlink(tmp, symDir); err != nil {
		t.Fatal(err)
	}
	if got := checkRcloneConfigFile(filepath.Join(symDir, "real.conf")); got.Status != models.SelfCheckStatusFail {
		t.Fatalf("expected fail for symlink parent dir, got %+v", got)
	}

	// BOM + CRLF -> warn
	bomFile := filepath.Join(tmp, "bom.conf")
	if err := os.WriteFile(bomFile, append([]byte{0xEF, 0xBB, 0xBF}, []byte("[r]\r\ntype=memory\r\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := checkRcloneConfigFile(bomFile); got.Status != models.SelfCheckStatusWarn ||
		!strings.Contains(got.Message, "BOM") || !strings.Contains(got.Message, "CRLF") {
		t.Fatalf("expected BOM+CRLF warn, got %+v", got)
	}
}
