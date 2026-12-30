package services

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/core/notifier"
	"github.com/slemmercs/rclone-bisync/internal/core/state"
	"github.com/slemmercs/rclone-bisync/internal/models"
)

var (
	hasSystemdRunFn = func() bool {
		_, err := exec.LookPath("systemd-run")
		return err == nil
	}
	selfExecutableFn = os.Executable
	syncStopGrace    = 5 * time.Second
)

// HandleAction executes system actions (start_sync, stop_sync, force_resync, etc.).
func (s *SyncService) HandleAction(ctx context.Context, action string) (models.ActionResponse, error) {
	if s.Config == nil {
		return models.ActionResponse{Status: "error", Msg: "configuration not initialized"}, nil
	}

	switch action {
	case "start_sync":
		if s.IsSyncing() {
			return models.ActionResponse{Status: "error", Msg: "Sync already in progress."}, nil
		}
		var profileID string
		if s.Config != nil {
			profileID = s.Config.ProfileID
		}
		if s.Review != nil && s.Review.HasBlockingReview(profileID) {
			return models.ActionResponse{
				Status: "error",
				Msg:    "Sync blocked: unresolved interactive review session requires action. Review pending deletions or dismiss the session.",
			}, nil
		}
		mode, err := s.runBisync(ctx, nil, "bisync-sync-manual", "dashboard")
		if err != nil {
			return models.ActionResponse{}, err
		}
		return models.ActionResponse{Status: "success", Msg: fmt.Sprintf("Sync started via %s (origin: dashboard)", mode)}, nil

	case "stop_sync":
		stopped := 0
		if s.Client != nil {
			for _, jobID := range s.Client.ListJobs(ctx) {
				if s.Client.StopJob(ctx, jobID) {
					stopped++
				}
			}
		}
		directStopped := 0
		if s.stopActiveDirectSync() {
			directStopped = 1
		}
		if hasSystemdRunFn() {
			_ = exec.CommandContext(ctx, "systemctl", "--user", "stop",
				"bisync-sync-manual.service",
				"bisync-sync-resync.service",
				"bisync-sync-force.service",
				"bisync-sync-dryrun.service",
				"bisync-gdrive.service",
				"bisync-gdrive-manual.service",
				"bisync-gdrive-resync.service",
				"bisync-gdrive-force.service",
				"bisync-gdrive-dryrun.service",
			).Run()
		}
		msg := fmt.Sprintf("Sync stopped (%d daemon jobs halted)", stopped)
		if directStopped > 0 {
			msg = fmt.Sprintf("Sync stopped (%d daemon jobs halted, %d direct process group signaled)", stopped, directStopped)
		}
		return models.ActionResponse{
			Status: "success",
			Msg:    msg,
		}, nil

	case "force_resync":
		if s.IsSyncing() {
			return models.ActionResponse{Status: "error", Msg: "Cannot resync: another sync is actively running."}, nil
		}
		var profileID string
		if s.Config != nil {
			profileID = s.Config.ProfileID
		}
		if s.Review != nil && s.Review.HasBlockingReview(profileID) {
			return models.ActionResponse{
				Status: "error",
				Msg:    "Resync blocked: unresolved interactive review session requires action. Review pending deletions or dismiss the session.",
			}, nil
		}
		mode, err := s.runBisync(ctx, []string{"--resync"}, "bisync-sync-resync", "dashboard")
		if err != nil {
			return models.ActionResponse{}, err
		}
		return models.ActionResponse{Status: "success", Msg: fmt.Sprintf("Resync initiated via %s (origin: dashboard)", mode)}, nil

	case "force_sync":
		if s.IsSyncing() {
			return models.ActionResponse{Status: "error", Msg: "Cannot force sync: another sync is actively running."}, nil
		}
		var profileID string
		if s.Config != nil {
			profileID = s.Config.ProfileID
		}
		if s.Review != nil && s.Review.HasBlockingReview(profileID) {
			return models.ActionResponse{
				Status: "error",
				Msg:    "Force sync blocked: unresolved interactive review session requires action. Review pending deletions or dismiss the session.",
			}, nil
		}
		mode, err := s.runBisync(ctx, []string{"--force"}, "bisync-sync-force", "dashboard")
		if err != nil {
			return models.ActionResponse{}, err
		}
		return models.ActionResponse{Status: "success", Msg: fmt.Sprintf("Force sync initiated via %s (deletions authorized)", mode)}, nil

	case "dry_run":
		if s.IsSyncing() {
			return models.ActionResponse{Status: "error", Msg: "Cannot start dry run: another sync is actively running."}, nil
		}
		mode, err := s.runBisync(ctx, []string{"--dry-run"}, "bisync-sync-dryrun", "dashboard")
		if err != nil {
			return models.ActionResponse{}, err
		}
		return models.ActionResponse{Status: "success", Msg: fmt.Sprintf("Dry-run simulation started via %s (origin: dashboard)", mode)}, nil

	case "remove_lock":
		if s.IsSyncing() {
			return models.ActionResponse{Status: "error", Msg: "Cannot remove lock: a synchronization run is actively in progress."}, nil
		}
		if _, err := os.Stat(s.Config.LockFile); err == nil {
			_ = os.Remove(s.Config.LockFile)
			return models.ActionResponse{Status: "success", Msg: "Lock file removed"}, nil
		}
		return models.ActionResponse{Status: "info", Msg: "No lock file found"}, nil

	case "clear_rate_limit":
		if state.ClearRateLimitBackoff(s.Config.RateLimitBackoffFile) {
			return models.ActionResponse{Status: "success", Msg: "Rate limit backoff cleared"}, nil
		}
		return models.ActionResponse{Status: "info", Msg: "No active rate limit flag found"}, nil

	default:
		return models.ActionResponse{Status: "error", Msg: fmt.Sprintf("Unknown action: '%s'", action)}, nil
	}
}

func (s *SyncService) runBisync(ctx context.Context, extraArgs []string, unitName, origin string) (string, error) {
	if !notifier.IsHeadless() && hasSystemdRunFn() {
		if err := s.runBisyncSystemd(ctx, extraArgs, unitName, origin); err != nil {
			return "systemd", err
		}
		return "systemd", nil
	}
	if err := s.runBisyncDirect(extraArgs, unitName, origin); err != nil {
		return "direct", err
	}
	return "direct", nil
}

func (s *SyncService) resolveSyncBinary() string {
	if selfExecutableFn != nil {
		if exe, err := selfExecutableFn(); err == nil && strings.TrimSpace(exe) != "" {
			if _, statErr := os.Stat(exe); statErr == nil {
				return exe
			}
		}
	}
	binPath := filepath.Join(s.Config.BaseDir, "bin", "rclone-bisync")
	if _, err := os.Stat(binPath); os.IsNotExist(err) {
		if _, err := os.Stat(filepath.Join(s.Config.BaseDir, "rclone-bisync")); err == nil {
			binPath = filepath.Join(s.Config.BaseDir, "rclone-bisync")
		} else if p, err := exec.LookPath("rclone-bisync"); err == nil {
			binPath = p
		} else if p, err := exec.LookPath("bisync-hub"); err == nil {
			binPath = p
		}
	}
	return binPath
}

func (s *SyncService) runBisyncDirect(extraArgs []string, unitName, origin string) error {
	s.syncMu.Lock()
	if s.activeSyncStarting || s.activeSyncCmd != nil {
		s.syncMu.Unlock()
		return fmt.Errorf("direct sync already in progress")
	}
	s.activeSyncStarting = true
	s.syncMu.Unlock()

	clearStarting := func() {
		s.syncMu.Lock()
		s.activeSyncStarting = false
		s.syncMu.Unlock()
	}

	binPath := s.resolveSyncBinary()
	args := []string{"sync", fmt.Sprintf("--origin=%s", origin)}
	if len(extraArgs) > 0 {
		args = append(args, extraArgs...)
	}

	// #nosec G204 - direct invocation of resolved bisync binary with structured flags
	cmd := exec.Command(binPath, args...)
	if s.Config.BaseDir != "" {
		cmd.Dir = s.Config.BaseDir
	}
	cmd.Env = os.Environ()
	// Place child in its own process group so stop_sync can signal -pid and prevent orphaned rclone children.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	var logFile *os.File
	if s.Config.LogFile != "" {
		if err := os.MkdirAll(filepath.Dir(s.Config.LogFile), 0700); err == nil {
			// #nosec G304 - LogFile comes from validated runtime config
			if f, err := os.OpenFile(s.Config.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600); err == nil {
				logFile = f
				cmd.Stdout = f
				cmd.Stderr = f
			}
		}
	}
	if logFile == nil {
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
	}

	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		clearStarting()
		return fmt.Errorf("failed to start direct sync process: %w", err)
	}

	s.syncMu.Lock()
	s.activeSyncStarting = false
	s.activeSyncCmd = cmd
	s.activeSyncUnit = unitName
	s.syncMu.Unlock()

	go func() {
		_ = cmd.Wait()
		if logFile != nil {
			_ = logFile.Close()
		}
		s.syncMu.Lock()
		if s.activeSyncCmd == cmd {
			s.activeSyncCmd = nil
			s.activeSyncUnit = ""
		}
		s.syncMu.Unlock()
	}()

	return nil
}

func (s *SyncService) stopActiveDirectSync() bool {
	s.syncMu.Lock()
	cmd := s.activeSyncCmd
	s.syncMu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return false
	}
	pid := cmd.Process.Pid
	if pid <= 0 {
		return false
	}
	// Negative PID targets the entire process group created via Setpgid: true.
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		return false
	}
	// Escalate to SIGKILL if this exact process group is still alive after syncStopGrace.
	grace := syncStopGrace
	go func() {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		<-timer.C
		s.syncMu.Lock()
		stillActive := s.activeSyncCmd == cmd
		s.syncMu.Unlock()
		if stillActive && syscall.Kill(-pid, 0) == nil {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	}()
	return true
}

func (s *SyncService) runBisyncSystemd(ctx context.Context, extraArgs []string, unitName, origin string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	// #nosec G204 - systemd unit reset using systemctl with controlled unitName
	_ = exec.CommandContext(ctx, "systemctl", "--user", "reset-failed", unitName).Run()

	homeDir, _ := os.UserHomeDir()
	binPath := filepath.Join(s.Config.BaseDir, "bin", "rclone-bisync")
	if _, err := os.Stat(binPath); os.IsNotExist(err) {
		// Fallback to rclone-bisync in BaseDir or PATH
		if _, err := os.Stat(filepath.Join(s.Config.BaseDir, "rclone-bisync")); err == nil {
			binPath = filepath.Join(s.Config.BaseDir, "rclone-bisync")
		} else if p, err := exec.LookPath("rclone-bisync"); err == nil {
			binPath = p
		}
	}

	execArgs := []string{binPath, "sync", fmt.Sprintf("--origin=%s", origin)}
	if len(extraArgs) > 0 {
		execArgs = append(execArgs, extraArgs...)
	}

	cmdArgs := []string{
		"systemd-run", "--user",
		fmt.Sprintf("--unit=%s", unitName),
		"--service-type=oneshot",
		fmt.Sprintf("--working-directory=%s", s.Config.BaseDir),
		fmt.Sprintf("--property=EnvironmentFile=-%s/.config/dbus-vars", homeDir),
		fmt.Sprintf("--property=EnvironmentFile=%s", filepath.Join(s.Config.BaseDir, "rc-secrets.env")),
		fmt.Sprintf("--property=EnvironmentFile=%s", filepath.Join(s.Config.BaseDir, "bisync.env")),
		"--property=MemoryMax=1G",
		"--property=CPUQuota=80%",
		"--property=NoNewPrivileges=true",
		"--property=PrivateTmp=true",
		"--property=StandardOutput=journal",
		"--property=StandardError=journal",
		"--property=SyslogIdentifier=bisync-hub",
	}
	cmdArgs = append(cmdArgs, execArgs...)

	// #nosec G204 - systemd-run invocation with strictly structured parameters
	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		outStr := strings.TrimSpace(string(out))
		if outStr != "" {
			return fmt.Errorf("%s: %s", err, outStr)
		}
		return err
	}
	return nil
}
