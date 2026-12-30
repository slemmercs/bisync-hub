package selfcheck

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slemmercs/rclone-bisync/internal/audit"
	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/core/client"
	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/profiles"
	"github.com/slemmercs/rclone-bisync/internal/transfer"
)

type fakeProbeClient struct{ aboutErr error }

func (f fakeProbeClient) GetRemoteAboutWithError(_ context.Context, _ string) (map[string]interface{}, error) {
	if f.aboutErr != nil {
		return nil, f.aboutErr
	}
	return map[string]interface{}{"total": 100}, nil
}

func (f fakeProbeClient) ListDirectory(_ context.Context, _, _ string) client.DirectoryListing {
	return client.DirectoryListing{}
}

func findCheck(t *testing.T, report models.SelfCheckReport, id string) models.SelfCheckItem {
	t.Helper()
	for _, c := range report.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("check %q not found in report", id)
	return models.SelfCheckItem{}
}

func TestRun_HealthyAndTransfersDBSkipped(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	_ = os.MkdirAll(dataDir, 0700)
	_ = os.WriteFile(filepath.Join(dataDir, "RCLONE_TEST"), []byte("ok"), 0600)
	auditPath := filepath.Join(tmp, "audit.db")
	db, err := audit.OpenDB(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	isContainer := false
	report := Run(context.Background(), Options{
		Config:      &config.Config{BaseDir: tmp, AuditDBPath: auditPath, AllowedLocalRoots: []string{dataDir}, LockFile: filepath.Join(tmp, "bisync.lock"), MinFreeSpaceGB: 1},
		Profiles:    []*profiles.Profile{{ID: "p1", Name: "Docs", Enabled: true, LocalPath: dataDir, Remote: "gdrive", RemotePath: "docs"}},
		IsContainer: &isContainer,
		LookPath:    func(string) (string, error) { return "/usr/bin/rclone", nil },
		RunCommand:  func(context.Context, string, ...string) ([]byte, error) { return []byte("rclone v1.76.1"), nil },
		ProbeClient: fakeProbeClient{},
		Statfs:      func(string) (uint64, error) { return 10 * 1024 * 1024 * 1024, nil },
		DaemonPing:  func(context.Context) error { return nil },
	})
	if report.Status != models.SelfCheckStatusPass {
		t.Fatalf("expected PASS, got %s (%+v)", report.Status, report.Checks)
	}
	trCheck := findCheck(t, report, "sqlite_transfers_db")
	if trCheck.Status != models.SelfCheckStatusPass || !strings.Contains(trCheck.Message, "skipped") {
		t.Fatalf("expected transfers.db skipped PASS, got %+v", trCheck)
	}
}

func TestRun_TransfersDBCheckedWhenPresent(t *testing.T) {
	tmp := t.TempDir()
	auditPath := filepath.Join(tmp, "audit.db")
	adb, err := audit.OpenDB(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = adb.Close()
	st, err := transfer.OpenStore(filepath.Join(tmp, "transfers.db"))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	isContainer := false
	report := Run(context.Background(), Options{
		Config:      &config.Config{BaseDir: tmp, AuditDBPath: auditPath},
		IsContainer: &isContainer, Offline: true,
		LookPath:   func(string) (string, error) { return "/usr/bin/rclone", nil },
		RunCommand: func(context.Context, string, ...string) ([]byte, error) { return []byte("rclone v1.76.1"), nil },
	})
	trCheck := findCheck(t, report, "sqlite_transfers_db")
	if trCheck.Status != models.SelfCheckStatusPass || !strings.Contains(trCheck.Message, "WAL") {
		t.Fatalf("expected transfers.db WAL PASS, got %+v", trCheck)
	}
}

func TestRun_CorruptAuditDBAndMissingCanaryFail(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	_ = os.MkdirAll(dataDir, 0700)
	auditPath := filepath.Join(tmp, "audit.db")
	_ = os.WriteFile(auditPath, []byte("not a sqlite database"), 0600)

	isContainer := false
	report := Run(context.Background(), Options{
		Config:      &config.Config{BaseDir: tmp, AuditDBPath: auditPath, AllowedLocalRoots: []string{dataDir}},
		Profiles:    []*profiles.Profile{{ID: "p1", Name: "Docs", Enabled: true, LocalPath: dataDir, Remote: "gdrive", RemotePath: "docs"}},
		IsContainer: &isContainer, Offline: true,
		LookPath: func(string) (string, error) { return "", errors.New("not found") },
	})
	if report.Status != models.SelfCheckStatusFail {
		t.Fatalf("expected FAIL, got %s", report.Status)
	}
	for _, id := range []string{"rclone_binary", "sqlite_audit_db", "canary_p1"} {
		if got := findCheck(t, report, id).Status; got != models.SelfCheckStatusFail {
			t.Fatalf("expected %s FAIL, got %s", id, got)
		}
	}
}

func TestRun_DockerUIDAndRcloneConfigAndStaleLock(t *testing.T) {
	isContainer := true
	env := map[string]string{"PUID": "1000", "PGID": "1000", "DASHBOARD_HOST": "0.0.0.0"}
	tmp := t.TempDir()
	lockFile := filepath.Join(tmp, "bisync.lock")
	_ = os.WriteFile(lockFile, []byte("99999"), 0600)

	report := Run(context.Background(), Options{
		Config:      &config.Config{LockFile: lockFile},
		IsContainer: &isContainer, Offline: true,
		LookPath:   func(string) (string, error) { return "/usr/bin/rclone", nil },
		RunCommand: func(context.Context, string, ...string) ([]byte, error) { return []byte("rclone v1.76.1"), nil },
		GetEUID:    func() int { return 0 },
		GetEnv:     func(k string) string { return env[k] },
		CheckPID:   func(int) bool { return false },
	})
	uidCheck := findCheck(t, report, "docker_uid")
	if uidCheck.Status != models.SelfCheckStatusWarn || !strings.Contains(uidCheck.Hint, "docker exec --user 1000:1000") || strings.Contains(uidCheck.Message, "PUID=0") {
		t.Fatalf("unexpected docker_uid check: %+v", uidCheck)
	}
	if findCheck(t, report, "docker_dashboard_auth").Status != models.SelfCheckStatusWarn {
		t.Fatalf("expected dashboard auth WARN")
	}
	if findCheck(t, report, "daemon_lockfile").Status != models.SelfCheckStatusWarn {
		t.Fatalf("expected stale lockfile WARN")
	}

	cfgFile := filepath.Join(tmp, "rclone.conf")
	_ = os.WriteFile(cfgFile, append([]byte{0xEF, 0xBB, 0xBF}, []byte("[gdrive]\r\ntype = drive\r\n")...), 0600)
	if it := checkRcloneConfigFile(cfgFile); it.Status != models.SelfCheckStatusWarn || !strings.Contains(it.Message, "BOM") || !strings.Contains(it.Message, "CRLF") {
		t.Fatalf("expected BOM+CRLF WARN, got %+v", it)
	}
	linkFile := filepath.Join(tmp, "rclone-link.conf")
	_ = os.Symlink(cfgFile, linkFile)
	if it := checkRcloneConfigFile(linkFile); it.Status != models.SelfCheckStatusFail {
		t.Fatalf("expected symlink FAIL, got %+v", it)
	}
}
