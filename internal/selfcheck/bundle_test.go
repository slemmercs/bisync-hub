package selfcheck

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/profiles"
)

func TestBuildDiagnosticBundle_RedactsPlantedSecretsAndWebhookURLs(t *testing.T) {
	tmp := t.TempDir()
	logFile := filepath.Join(tmp, "bisync.log")

	plantedGH := "ghp_" + strings.Repeat("a", 36)
	plantedRC := "super_secret_rc_pass_12345"
	plantedAPIKey := "dash_api_key_secret_98765"
	plantedWebhook := "https://discord.com/api/webhooks/123456/secret-webhook-token-xyz"
	plantedWatchdog := "https://hc-ping.com/11111111-2222-3333-4444-555555555555"
	plantedApprise := "slack://TokenA/TokenB/TokenC"

	logContent := strings.Join([]string{
		"INFO sync started",
		"ERROR auth failed token=" + plantedGH,
		"WARN notifying " + plantedWebhook,
		"WARN apprise target " + plantedApprise,
		"INFO watchdog ping " + plantedWatchdog,
		"DEBUG --rc-pass=" + plantedRC,
	}, "\n")
	if err := os.WriteFile(logFile, []byte(logContent), 0600); err != nil {
		t.Fatal(err)
	}
	// Plant a sensitive rclone.conf that must NEVER enter the bundle.
	if err := os.WriteFile(filepath.Join(tmp, "rclone.conf"), []byte("[gdrive]\ntoken = secret_oauth\n"), 0600); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		BaseDir:         tmp,
		LogFile:         logFile,
		RCPass:          plantedRC,
		DashboardAPIKey: plantedAPIKey,
		WebhookURL:      plantedWebhook,
		WebhookURLs:     plantedApprise + ", https://example.com/other",
		WatchdogPingURL: plantedWatchdog,
	}
	report := models.SelfCheckReport{
		Status: models.SelfCheckStatusWarn,
		Checks: []models.SelfCheckItem{{
			ID:      "test",
			Name:    "Test",
			Status:  models.SelfCheckStatusWarn,
			Message: "failed pinging " + plantedWatchdog + " with " + plantedGH,
		}},
	}

	data, err := BuildDiagnosticBundle(BundleOptions{
		Report:   report,
		Config:   cfg,
		Profiles: []*profiles.Profile{{ID: "p1", Name: "Docs", Enabled: true, Remote: "gdrive"}},
	})
	if err != nil {
		t.Fatalf("BuildDiagnosticBundle failed: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}

	files := make(map[string]string)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(b)
	}

	if _, ok := files["rclone.conf"]; ok {
		t.Fatal("rclone.conf must never be included in diagnostic bundle")
	}
	for _, required := range []string{"selfcheck-report.json", "config-sanitized.json", "logs/bisync.log"} {
		if _, ok := files[required]; !ok {
			t.Fatalf("missing required zip entry %q", required)
		}
	}

	secrets := []string{plantedGH, plantedRC, plantedAPIKey, plantedWebhook, plantedWatchdog, plantedApprise, "secret_oauth"}
	for name, content := range files {
		for _, sec := range secrets {
			if strings.Contains(content, sec) {
				t.Fatalf("secret %q leaked in bundle entry %s", sec, name)
			}
		}
	}
	if !strings.Contains(files["logs/bisync.log"], "[REDACTED_URL]") {
		t.Fatalf("expected [REDACTED_URL] marker in logs/bisync.log, got:\n%s", files["logs/bisync.log"])
	}
}
