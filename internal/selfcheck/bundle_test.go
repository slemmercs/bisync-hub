package selfcheck

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

func TestBuildDiagnosticBundle_BoundedTailAndAmpersandURLRedaction(t *testing.T) {
	tmp := t.TempDir()
	logFile := filepath.Join(tmp, "bisync.log")
	bigLog := strings.Repeat("A", 16*1024) + "\nTAIL_MARKER\n"
	if err := os.WriteFile(logFile, []byte(bigLog), 0600); err != nil {
		t.Fatal(err)
	}

	plantedURL := "https://example.test/hook?k=1&token=supersecretvalue/"
	plantedHeaderVal := "hdr-secret-998877"
	cfg := &config.Config{
		BaseDir:        tmp,
		LogFile:        logFile,
		WebhookURL:     plantedURL,
		WebhookHeaders: "X-Custom-Auth: " + plantedHeaderVal,
	}
	report := models.SelfCheckReport{
		Status: models.SelfCheckStatusWarn,
		Checks: []models.SelfCheckItem{{
			ID:      "url_amp",
			Name:    "URL Ampersand Test",
			Status:  models.SelfCheckStatusWarn,
			Message: "failed calling " + plantedURL + " header=" + plantedHeaderVal,
		}},
	}

	data, err := BuildDiagnosticBundle(BundleOptions{
		Report:      report,
		Config:      cfg,
		MaxLogBytes: 1024,
	})
	if err != nil {
		t.Fatalf("BuildDiagnosticBundle: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		content := string(b)
		if f.Name == "logs/bisync.log" {
			if len(b) > 1024 {
				t.Fatalf("expected tail <= 1024 bytes, got %d", len(b))
			}
			if !strings.Contains(content, "TAIL_MARKER") {
				t.Fatalf("expected TAIL_MARKER in bounded tail, got %q", content)
			}
		}
		if strings.Contains(content, "supersecretvalue") || strings.Contains(content, plantedHeaderVal) {
			t.Fatalf("secret leaked in %s: %s", f.Name, content)
		}
	}
}

func TestWriteBundleAtomic_ConcurrentNoLeftoverTempFiles(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "diag.zip")
	payload := []byte("zip-bytes")

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := WriteBundleAtomic(target, payload); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("WriteBundleAtomic failed: %v", err)
	}

	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "diag.zip" {
		t.Fatalf("expected only diag.zip with no leftover temp files, got %v", entries)
	}
}
