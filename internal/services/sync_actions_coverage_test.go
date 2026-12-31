package services

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/slemmercs/bisync-hub/internal/config"
)

func TestSyncService_ResolveSyncBinary_Fallbacks(t *testing.T) {
	origSelf := selfExecutableFn
	defer func() { selfExecutableFn = origSelf }()

	// 1. selfExecutableFn returns existing file
	tmp := t.TempDir()
	fakeExe := filepath.Join(tmp, "self-bin")
	if err := os.WriteFile(fakeExe, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	selfExecutableFn = func() (string, error) { return fakeExe, nil }
	svc := &SyncService{Config: &config.Config{BaseDir: tmp}}
	if got := svc.resolveSyncBinary(); got != fakeExe {
		t.Fatalf("expected self exe %q, got %q", fakeExe, got)
	}

	// 2. Fallback to BaseDir/rclone-bisync when selfExecutableFn fails
	selfExecutableFn = func() (string, error) { return "", errors.New("no self") }
	baseBin := filepath.Join(tmp, "rclone-bisync")
	if err := os.WriteFile(baseBin, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := svc.resolveSyncBinary(); got != baseBin {
		t.Fatalf("expected baseDir binary %q, got %q", baseBin, got)
	}

	// 3. Fallback to BaseDir/bin/rclone-bisync
	binSub := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binSub, 0o750); err != nil {
		t.Fatal(err)
	}
	nestedBin := filepath.Join(binSub, "rclone-bisync")
	if err := os.WriteFile(nestedBin, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := svc.resolveSyncBinary(); got != nestedBin {
		t.Fatalf("expected nested binary %q, got %q", nestedBin, got)
	}
}
