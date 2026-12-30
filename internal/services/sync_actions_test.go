package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/config"
)

func TestSyncActions_HeadlessDirectFallbackAndProcessGroupKill(t *testing.T) {
	// Arrange: force headless/no-systemd-run path and provide a fake executable that records args and sleeps.
	origSystemd := hasSystemdRunFn
	origExe := selfExecutableFn
	hasSystemdRunFn = func() bool { return false }
	defer func() {
		hasSystemdRunFn = origSystemd
		selfExecutableFn = origExe
	}()

	tmpDir := t.TempDir()
	argsFile := filepath.Join(tmpDir, "args.txt")
	childPidFile := filepath.Join(tmpDir, "child.pid")
	fakeBin := filepath.Join(tmpDir, "fake-bisync-hub")
	script := "#!/bin/sh\n" +
		"echo \"$@\" > \"" + argsFile + "\"\n" +
		"sleep 30 &\n" +
		"echo $! > \"" + childPidFile + "\"\n" +
		"wait\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0700); err != nil {
		t.Fatalf("failed to write fake binary: %v", err)
	}
	selfExecutableFn = func() (string, error) { return fakeBin, nil }

	svc := &SyncService{
		Config: &config.Config{
			BaseDir: tmpDir,
			LogFile: filepath.Join(tmpDir, "sync.log"),
		},
	}

	// Act: trigger dry_run in direct mode
	resp, err := svc.HandleAction(context.Background(), "dry_run")
	if err != nil {
		t.Fatalf("expected nil error starting direct dry_run, got: %v", err)
	}
	if resp.Status != "success" || !strings.Contains(resp.Msg, "direct") {
		t.Fatalf("expected direct success message, got status=%q msg=%q", resp.Status, resp.Msg)
	}

	// Wait briefly for fake binary to write args and spawn child.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(childPidFile); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	rawArgs, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("expected fake binary to record args: %v", err)
	}
	gotArgs := strings.TrimSpace(string(rawArgs))
	if gotArgs != "sync --origin=dashboard --dry-run" {
		t.Fatalf("unexpected direct sync args: %q", gotArgs)
	}

	// Assert: stop_sync sends SIGTERM to the entire process group (-pid).
	stopResp, err := svc.HandleAction(context.Background(), "stop_sync")
	if err != nil {
		t.Fatalf("expected nil error on stop_sync, got: %v", err)
	}
	if !strings.Contains(stopResp.Msg, "process group signaled") {
		t.Fatalf("expected stop_sync message to mention process group signaling, got: %q", stopResp.Msg)
	}

	// Wait for reaper goroutine to clear activeSyncCmd.
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		svc.syncMu.Lock()
		active := svc.activeSyncCmd
		svc.syncMu.Unlock()
		if active == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	svc.syncMu.Lock()
	active := svc.activeSyncCmd
	svc.syncMu.Unlock()
	if active != nil {
		// Cleanup just in case
		_ = syscall.Kill(-active.Process.Pid, syscall.SIGKILL)
		t.Fatalf("expected activeSyncCmd to be cleared after stop_sync")
	}
}

func TestSyncActions_UnknownAndRemoveLock(t *testing.T) {
	tmpDir := t.TempDir()
	lockFile := filepath.Join(tmpDir, "bisync.lock")
	if err := os.WriteFile(lockFile, []byte(""), 0600); err != nil {
		t.Fatalf("failed to write lock file: %v", err)
	}
	svc := &SyncService{
		Config: &config.Config{
			BaseDir:  tmpDir,
			LockFile: lockFile,
		},
	}

	resp, err := svc.HandleAction(context.Background(), "remove_lock")
	if err != nil || resp.Status != "success" {
		t.Fatalf("expected remove_lock success, got status=%q err=%v", resp.Status, err)
	}

	resp, err = svc.HandleAction(context.Background(), "nonexistent_action")
	if err != nil || resp.Status != "error" {
		t.Fatalf("expected error status for unknown action, got status=%q err=%v", resp.Status, err)
	}
}

func TestSyncActions_ConcurrentDirectStartRejected(t *testing.T) {
	origSystemd := hasSystemdRunFn
	origExe := selfExecutableFn
	hasSystemdRunFn = func() bool { return false }
	defer func() {
		hasSystemdRunFn = origSystemd
		selfExecutableFn = origExe
	}()

	tmpDir := t.TempDir()
	fakeBin := filepath.Join(tmpDir, "fake-bisync-hub")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\nsleep 10\n"), 0700); err != nil {
		t.Fatalf("failed to write fake binary: %v", err)
	}
	selfExecutableFn = func() (string, error) { return fakeBin, nil }

	svc := &SyncService{Config: &config.Config{BaseDir: tmpDir}}

	errCh := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			_, err := svc.HandleAction(context.Background(), "dry_run")
			errCh <- err
		}()
	}

	err1 := <-errCh
	err2 := <-errCh
	if (err1 == nil) == (err2 == nil) {
		t.Fatalf("expected exactly one concurrent start to succeed, got err1=%v err2=%v", err1, err2)
	}

	_, _ = svc.HandleAction(context.Background(), "stop_sync")
}

func TestSyncActions_StopEscalatesToSIGKILL(t *testing.T) {
	origSystemd := hasSystemdRunFn
	origExe := selfExecutableFn
	origGrace := syncStopGrace
	hasSystemdRunFn = func() bool { return false }
	syncStopGrace = 100 * time.Millisecond
	defer func() {
		hasSystemdRunFn = origSystemd
		selfExecutableFn = origExe
		syncStopGrace = origGrace
	}()

	tmpDir := t.TempDir()
	fakeBin := filepath.Join(tmpDir, "ignore-term")
	script := "#!/bin/sh\ntrap '' TERM\nwhile true; do sleep 0.1; done\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0700); err != nil {
		t.Fatalf("failed to write fake binary: %v", err)
	}
	selfExecutableFn = func() (string, error) { return fakeBin, nil }

	svc := &SyncService{Config: &config.Config{BaseDir: tmpDir}}
	if _, err := svc.HandleAction(context.Background(), "dry_run"); err != nil {
		t.Fatalf("failed to start ignore-term script: %v", err)
	}

	if _, err := svc.HandleAction(context.Background(), "stop_sync"); err != nil {
		t.Fatalf("stop_sync returned error: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		svc.syncMu.Lock()
		active := svc.activeSyncCmd
		svc.syncMu.Unlock()
		if active == nil {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("expected SIGKILL escalation to terminate process group trapping SIGTERM")
}
