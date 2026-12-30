package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/selfcheck"
)

func TestSelfCheck_JSONAndExitCodes(t *testing.T) {
	tmp := t.TempDir()
	envPath := filepath.Join(tmp, "bisync.env")
	if err := os.WriteFile(envPath, []byte("BASE_DIR="+tmp+"\nRC_PASS=testpass123\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Case 1: WARN exits 0 and emits valid JSON.
	var out, errOut bytes.Buffer
	code := runSelfCheckExec(
		selfCheckCLIOptions{EnvFile: envPath, JSON: true, Offline: true},
		&out, &errOut,
		func(_ context.Context, opts selfcheck.Options) models.SelfCheckReport {
			if !opts.Offline {
				t.Error("expected Offline=true to be propagated")
			}
			return models.SelfCheckReport{
				Status: models.SelfCheckStatusWarn,
				Summary: models.SelfCheckSummary{
					Pass: 1, Warn: 1, Fail: 0,
				},
				Checks: []models.SelfCheckItem{
					{ID: "a", Name: "Check A", Status: models.SelfCheckStatusPass, Message: "ok"},
					{ID: "b", Name: "Check B", Status: models.SelfCheckStatusWarn, Message: "heads up", Hint: "fix it"},
				},
			}
		},
	)
	if code != 0 {
		t.Fatalf("expected exit 0 on WARN, got %d (stderr=%s)", code, errOut.String())
	}
	var parsed models.SelfCheckReport
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, out.String())
	}
	if parsed.Status != models.SelfCheckStatusWarn {
		t.Fatalf("expected WARN status, got %s", parsed.Status)
	}

	// Case 2: FAIL exits 1 and writes bundle when --bundle is set.
	bundlePath := filepath.Join(tmp, "diag.zip")
	out.Reset()
	errOut.Reset()
	code = runSelfCheckExec(
		selfCheckCLIOptions{EnvFile: envPath, BundlePath: bundlePath, Offline: true},
		&out, &errOut,
		func(_ context.Context, _ selfcheck.Options) models.SelfCheckReport {
			return models.SelfCheckReport{
				Status:  models.SelfCheckStatusFail,
				Summary: models.SelfCheckSummary{Fail: 1},
				Checks: []models.SelfCheckItem{
					{ID: "c", Name: "Check C", Status: models.SelfCheckStatusFail, Message: "broken", Hint: "repair"},
				},
			}
		},
	)
	if code != 1 {
		t.Fatalf("expected exit 1 on FAIL, got %d", code)
	}
	if !strings.Contains(out.String(), "[FAIL]") || !strings.Contains(out.String(), "repair") {
		t.Fatalf("expected human output to include [FAIL] and remediation, got:\n%s", out.String())
	}
	zr, err := zip.OpenReader(bundlePath)
	if err != nil {
		t.Fatalf("expected valid zip at %s: %v", bundlePath, err)
	}
	_ = zr.Close()
}
