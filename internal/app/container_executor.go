package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/core/logger"
	"github.com/slemmercs/bisync-hub/internal/core/security"
	"github.com/slemmercs/bisync-hub/internal/engine/runner"
	"github.com/slemmercs/bisync-hub/internal/profiles"
)

// isNilInterface checks if an interface value is either nil or holds a typed nil pointer.
func isNilInterface(i interface{}) bool {
	if i == nil {
		return true
	}
	val := reflect.ValueOf(i)
	switch val.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func:
		return val.IsNil()
	default:
		return false
	}
}

// DefaultProfileExecutor returns a SyncExecutor wiring profile parameters to SyncRunner.
func DefaultProfileExecutor(cfg *config.Config) profiles.SyncExecutor {
	return NewProfileExecutor(cfg, nil, nil, nil)
}

// NewProfileExecutor creates a SyncExecutor with injected shared dependencies to avoid handle leaks.
func NewProfileExecutor(
	cfg *config.Config,
	rcClient *client.RcloneClient,
	runLogger *logger.Logger,
	auditRec runner.AuditRecorder,
	tm ...*security.TicketManager,
) profiles.SyncExecutor {
	return NewProfileExecutorWithVerifier(cfg, rcClient, runLogger, auditRec, nil, tm...)
}

// NewProfileExecutorWithVerifier creates a SyncExecutor with optional ticket and parity verifiers.
func NewProfileExecutorWithVerifier(
	cfg *config.Config,
	rcClient *client.RcloneClient,
	runLogger *logger.Logger,
	auditRec runner.AuditRecorder,
	verifier runner.IntegrityVerifier,
	tm ...*security.TicketManager,
) profiles.SyncExecutor {
	var tickets *security.TicketManager
	if len(tm) > 0 {
		tickets = tm[0]
	}
	return func(ctx context.Context, p *profiles.Profile, opts profiles.SyncOptions) error {
		if p == nil || cfg == nil {
			return fmt.Errorf("profile and config must not be nil")
		}
		localPath := p.LocalPath
		if strings.HasPrefix(localPath, "~") {
			home, err := os.UserHomeDir()
			if err == nil {
				if localPath == "~" {
					localPath = home
				} else if strings.HasPrefix(localPath, "~/") {
					localPath = filepath.Join(home, localPath[2:])
				}
			}
		}
		// #nosec G301 - local profile directory creation
		if err := os.MkdirAll(localPath, 0750); err != nil {
			return fmt.Errorf("failed to create local path %s: %w", localPath, err)
		}
		profCfg := *cfg
		profCfg.ProfileID = p.ID
		profCfg.ProfileName = p.Name
		profCfg.EngineMode = string(p.EffectiveEngineMode())
		profCfg.RemotePath = p.FullRemoteTarget()
		profCfg.LocalPath = localPath
		profCfg.LockFile = p.LockFilePath()

		overrides := &profiles.ExecutionOverrides{
			DryRun: &opts.DryRun,
			Resync: &opts.Resync,
			Force:  &opts.Force,
		}
		if p.EffectiveEngineMode() == profiles.EngineModeOneWayCopy {
			// Build copy-only arguments without global bisync defaults (e.g. --resilient, --conflict-resolve).
			copyArgs, err := profiles.BuildCopyArgs(p, cfg.GlobalDefaults, overrides)
			if err != nil {
				return fmt.Errorf("failed to build copy arguments for profile %s: %w", p.ID, err)
			}
			profCfg.RcloneCommonArgs = copyArgs
			// rclone copy does not support --check-access/--check-filename; carry the resolved
			// canary flag so SyncRunner enforces RCLONE_TEST as a Bisync Hub pre-flight check.
			profCfg.GlobalDefaults.CanaryValidation = profiles.ResolveFlags(p, cfg.GlobalDefaults, overrides).CanaryValidation
			opts.Resync = false
			opts.Force = false
		} else {
			// Build operational arguments from 3-tier flag hierarchy
			cliArgs, err := profiles.BuildCLIArgs(p, cfg.GlobalDefaults, overrides)
			if err != nil {
				return fmt.Errorf("failed to build CLI arguments for profile %s: %w", p.ID, err)
			}

			commonArgs := append([]string{}, profCfg.RcloneCommonArgs...)
			commonArgs = append(commonArgs, cliArgs...)
			profCfg.RcloneCommonArgs = commonArgs
		}

		syncRunner := runner.NewSyncRunnerWithDeps(&profCfg, rcClient, runLogger, auditRec)
		if tickets != nil {
			syncRunner.SetTicketManager(tickets)
		}
		if verifier != nil && !isNilInterface(verifier) {
			syncRunner.SetIntegrityVerifier(verifier)
		}
		origin := opts.Origin
		if origin == "" {
			if opts.Force || opts.Resync || opts.DryRun {
				origin = "dashboard"
			} else {
				origin = "scheduler"
			}
		}
		success, err := syncRunner.RunWithError(ctx, opts.Resync, opts.Force, opts.DryRun, origin, "", false)
		if !success {
			if err != nil {
				return fmt.Errorf("profile %s: %w", p.ID, err)
			}
			return fmt.Errorf("sync failed for profile %s", p.ID)
		}
		return nil
	}
}
