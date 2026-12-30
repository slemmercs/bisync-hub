package remoteauth

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/core/logger"
	"github.com/slemmercs/rclone-bisync/internal/core/notifier"
	"github.com/slemmercs/rclone-bisync/internal/models"
)

const maxConfigStateLen = 128

var (
	// ErrInvalidToken indicates a malformed or empty OAuth token JSON payload.
	ErrInvalidToken = errors.New("invalid OAuth token JSON")
	// ErrInvalidConfigState indicates an empty, oversized, or malformed multi-step config state.
	ErrInvalidConfigState = errors.New("invalid config continuation state")
	// ErrClientNotConfigured indicates the Rclone RC client is nil.
	ErrClientNotConfigured = errors.New("rclone client not configured")
	// ErrConfigStepRejected indicates Rclone rejected a multi-step config continuation value.
	ErrConfigStepRejected = errors.New("config step rejected")
)

// isHeadlessFn allows tests to override headless detection deterministically.
var isHeadlessFn = notifier.IsHeadless

// CommandRunner defines the execution contract for running external CLI processes.
type CommandRunner func(ctx context.Context, name string, env []string, args ...string) (string, error)

// DefaultCommandRunner executes the system rclone binary with the provided arguments and environment.
func DefaultCommandRunner(ctx context.Context, name string, env []string, args ...string) (string, error) {
	// #nosec G204 - external process execution wrapper for rclone authorization
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	output := strings.TrimSpace(stdout.String())
	if err != nil {
		errStr := strings.TrimSpace(stderr.String())
		if errStr != "" {
			return output, fmt.Errorf("%w: %s", err, errStr)
		}
		return output, err
	}
	return output, nil
}

// collectSessionEnvironment extracts desktop session variables to enable browser launching.
func collectSessionEnvironment() []string {
	// Base environment
	env := os.Environ()

	// If systemd user session file exists, merge DBus session vars
	home, err := os.UserHomeDir()
	if err == nil {
		dbusPath := filepath.Join(home, ".config", "dbus-vars")
		// #nosec G304 - reading fixed user config file for dbus session variables
		if f, err := os.Open(filepath.Clean(dbusPath)); err == nil {
			defer f.Close()
			scanner := bufio.NewScanner(f)
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if line != "" && !strings.HasPrefix(line, "#") && strings.Contains(line, "=") {
					env = append(env, line)
				}
			}
		}
	}

	return env
}

func isSafeProviderType(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlnum && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// ReconnectRemote executes the desktop-integrated OAuth re-authentication flow for a remote.
func (s *RemoteAuthService) ReconnectRemote(ctx context.Context, remoteName string) (models.ReconnectResponse, error) {
	if err := ValidateRemoteName(remoteName); err != nil {
		return models.ReconnectResponse{
			Status: "error",
			Error:  err.Error(),
		}, err
	}
	cleanName := strings.TrimRight(strings.TrimSpace(remoteName), ":")

	// In headless/Docker environments, do not invoke `rclone config reconnect` (no browser / xdg-open).
	// Return immediately with an exact copyable `rclone authorize` command for token-paste flow.
	if isHeadlessFn() {
		providerType := "<provider>"
		if s.Client != nil {
			if cfg := s.Client.GetRemoteConfig(ctx, cleanName); cfg != nil {
				if t, ok := cfg["type"].(string); ok && strings.TrimSpace(t) != "" {
					cand := strings.TrimSpace(t)
					if isSafeProviderType(cand) {
						providerType = cand
					}
				}
			}
		}
		authCmd := fmt.Sprintf("rclone authorize %q", providerType)
		s.logAuditEvent("oauth_reconnect_headless_required", cleanName, "info", "Headless environment requires pasted OAuth token")
		return models.ReconnectResponse{
			Status:           "headless_required",
			Remote:           cleanName,
			AuthorizeCommand: authCmd,
			Msg:              "Headless/Docker environment detected. Run the command below on a machine with a browser, then paste the returned JSON token.",
		}, nil
	}

	// Prevent overlapping concurrent reconnects for the same remote
	s.mu.Lock()
	if _, exists := s.activeReconnects[cleanName]; exists {
		s.mu.Unlock()
		return models.ReconnectResponse{
			Status: "error",
			Remote: cleanName,
			Error:  fmt.Sprintf("Reconnect flow already in progress for remote '%s'", cleanName),
		}, fmt.Errorf("reconnect flow already in progress for remote '%s'", cleanName)
	}

	// Create cancellable context with 3-minute timeout for interactive browser authorization
	reconnectCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	s.activeReconnects[cleanName] = cancel
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.activeReconnects, cleanName)
		s.mu.Unlock()
	}()

	s.logAuditEvent("oauth_reconnect_started", cleanName, "started", "Initiating desktop OAuth reconnect flow")

	// Check if rclone RC already has an active OAuth server running with an auth URL
	authURL := ""
	if s.Client != nil {
		_, authURL, _ = s.Client.OAuthStatus(ctx)
	}

	// Execute `rclone config reconnect <remoteName>: --auto-confirm`
	env := collectSessionEnvironment()
	args := []string{"config", "reconnect", fmt.Sprintf("%s:", cleanName), "--auto-confirm"}
	if s.Config != nil && s.Config.RcloneConfigFile != "" {
		args = append(args, "--config", s.Config.RcloneConfigFile)
	}

	output, err := s.Runner(reconnectCtx, "rclone", env, args...)
	if err != nil {
		s.logAuditEvent("oauth_reconnect_failed", cleanName, "failed", err.Error())
		return models.ReconnectResponse{
			Status:  "error",
			Remote:  cleanName,
			AuthURL: authURL,
			Error:   fmt.Sprintf("Reconnect failed: %v", err),
		}, err
	}

	// Log success, invalidate cache and return
	s.InvalidateAuthCache()
	s.logAuditEvent("oauth_reconnect_success", cleanName, "success", "OAuth authorization completed successfully")

	return models.ReconnectResponse{
		Status:  "success",
		Remote:  cleanName,
		AuthURL: authURL,
		Msg:     fmt.Sprintf("Successfully re-authenticated remote '%s'. %s", cleanName, output),
	}, nil
}

// SubmitToken validates a pasted OAuth token JSON object and updates the remote via /config/update.
// The raw token content is never echoed in errors, logs, or audit records.
func (s *RemoteAuthService) SubmitToken(ctx context.Context, remoteName, rawToken string) (models.ReconnectResponse, error) {
	if err := ValidateRemoteName(remoteName); err != nil {
		return models.ReconnectResponse{Status: "error", Error: err.Error()}, err
	}
	cleanName := strings.TrimRight(strings.TrimSpace(remoteName), ":")

	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		err := fmt.Errorf("%w: token JSON cannot be empty", ErrInvalidToken)
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: err.Error()}, err
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil || len(parsed) == 0 || !hasOAuthTokenField(parsed) {
		err := fmt.Errorf("%w: paste the complete JSON object output by 'rclone authorize' containing access_token or refresh_token", ErrInvalidToken)
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: err.Error()}, err
	}

	if s.Client == nil {
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: ErrClientNotConfigured.Error()}, ErrClientNotConfigured
	}

	resp, err := s.Client.UpdateRemoteConfigWithOptions(
		ctx,
		cleanName,
		map[string]string{"token": trimmed},
		map[string]interface{}{"nonInteractive": true},
	)
	if err != nil {
		s.logAuditEvent("oauth_token_update_failed", cleanName, "failed", "Failed to update remote OAuth token")
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: fmt.Sprintf("Failed to update token: %v", err)}, err
	}

	if resp != nil && strings.TrimSpace(resp.State) != "" {
		cfgOpt := models.ParseConfigOption(resp.Option)
		state := strings.TrimSpace(resp.State)
		nextStep := ""
		if cfgOpt != nil && cfgOpt.Help != "" {
			nextStep = cfgOpt.Help
		}
		if nextStep == "" {
			nextStep = fmt.Sprintf("Token saved, but Rclone requires an additional configuration step (%s). Finish setup below or run 'rclone config'.", state)
		}
		s.InvalidateAuthCache()
		s.logAuditEvent("oauth_token_config_step_required", cleanName, "info", "OAuth token saved; follow-up config step required")
		return models.ReconnectResponse{
			Status:       "config_step_required",
			Remote:       cleanName,
			ConfigState:  state,
			ConfigOption: cfgOpt,
			Msg:          nextStep,
		}, nil
	}

	s.InvalidateAuthCache()
	s.logAuditEvent("oauth_token_updated", cleanName, "success", "OAuth token updated via pasted JSON")

	return models.ReconnectResponse{
		Status: "success",
		Remote: cleanName,
		Msg:    fmt.Sprintf("OAuth token updated for remote '%s'.", cleanName),
	}, nil
}

// ContinueConfig advances a multi-step non-interactive Rclone RC /config/update state machine
// (e.g., OneDrive choose_type_done -> choose_drive -> drive_ok, or Google Drive Shared Drive selection).
func (s *RemoteAuthService) ContinueConfig(ctx context.Context, remoteName, state, result string) (models.ReconnectResponse, error) {
	if err := ValidateRemoteName(remoteName); err != nil {
		return models.ReconnectResponse{Status: "error", Error: err.Error()}, err
	}
	cleanName := strings.TrimRight(strings.TrimSpace(remoteName), ":")
	cleanState := strings.TrimSpace(state)
	if cleanState == "" {
		err := fmt.Errorf("%w: config state cannot be empty", ErrInvalidConfigState)
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: "Config state cannot be empty"}, err
	}
	if len(cleanState) > maxConfigStateLen || strings.ContainsAny(cleanState, "\r\n") {
		err := fmt.Errorf("%w: config state is malformed", ErrInvalidConfigState)
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: "Config state is malformed"}, err
	}
	if s.Client == nil {
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: ErrClientNotConfigured.Error()}, ErrClientNotConfigured
	}

	resp, err := s.Client.UpdateRemoteConfigWithOptions(
		ctx,
		cleanName,
		map[string]string{},
		map[string]interface{}{
			"nonInteractive": true,
			"state":          cleanState,
			"result":         result,
		},
	)
	if err != nil {
		safeErr := logger.RedactString(err.Error())
		slog.Warn("remote config continue failed", "remote", cleanName, "state", cleanState, "error", safeErr)
		s.logAuditEvent("oauth_config_step_failed", cleanName, "failed", "Failed to advance remote configuration step")
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: fmt.Sprintf("Failed to continue configuration: %s", safeErr)}, err
	}
	if resp != nil && strings.TrimSpace(resp.Error) != "" {
		safeErr := logger.RedactString(strings.TrimSpace(resp.Error))
		slog.Warn("remote config continue rejected by rclone", "remote", cleanName, "state", cleanState, "error", safeErr)
		s.logAuditEvent("oauth_config_step_failed", cleanName, "failed", safeErr)
		return models.ReconnectResponse{Status: "error", Remote: cleanName, Error: safeErr}, fmt.Errorf("%w: %s", ErrConfigStepRejected, safeErr)
	}

	if resp != nil && strings.TrimSpace(resp.State) != "" {
		cfgOpt := models.ParseConfigOption(resp.Option)
		nextState := strings.TrimSpace(resp.State)
		nextStep := ""
		if cfgOpt != nil && cfgOpt.Help != "" {
			nextStep = cfgOpt.Help
		}
		if nextStep == "" {
			nextStep = fmt.Sprintf("Additional configuration step required (%s).", nextState)
		}
		s.InvalidateAuthCache()
		s.logAuditEvent("oauth_config_step_required", cleanName, "info", "Advanced config step; follow-up step required")
		return models.ReconnectResponse{
			Status:       "config_step_required",
			Remote:       cleanName,
			ConfigState:  nextState,
			ConfigOption: cfgOpt,
			Msg:          nextStep,
		}, nil
	}

	s.InvalidateAuthCache()
	s.logAuditEvent("oauth_config_completed", cleanName, "success", "Multi-step remote configuration completed")
	return models.ReconnectResponse{
		Status: "success",
		Remote: cleanName,
		Msg:    fmt.Sprintf("Configuration completed for remote '%s'.", cleanName),
	}, nil
}

func hasOAuthTokenField(parsed map[string]any) bool {
	if at, ok := parsed["access_token"].(string); ok && strings.TrimSpace(at) != "" {
		return true
	}
	if rt, ok := parsed["refresh_token"].(string); ok && strings.TrimSpace(rt) != "" {
		return true
	}
	return false
}

// CancelReconnect cancels any ongoing reconnect runner for a specific remote and releases its lock.
func (s *RemoteAuthService) CancelReconnect(remoteName string) bool {
	if err := ValidateRemoteName(remoteName); err != nil {
		return false
	}
	cleanName := strings.TrimRight(strings.TrimSpace(remoteName), ":")
	s.mu.Lock()
	cancel, exists := s.activeReconnects[cleanName]
	if exists {
		cancel()
		delete(s.activeReconnects, cleanName)
	}
	s.mu.Unlock()

	if exists {
		s.logAuditEvent("oauth_reconnect_cancelled", cleanName, "info", "User cancelled OAuth reconnect process")
	}
	return exists
}

// StopOAuth cancels any ongoing reconnect runners and stops the rclone OAuth web server.
func (s *RemoteAuthService) StopOAuth(ctx context.Context) error {
	s.mu.Lock()
	for name, cancel := range s.activeReconnects {
		cancel()
		delete(s.activeReconnects, name)
	}
	s.mu.Unlock()

	var err error
	if s.Client != nil {
		err = s.Client.OAuthStop(ctx)
	}
	s.InvalidateAuthCache()
	s.logAuditEvent("oauth_stop", "all", "info", "Stopped OAuth authentication processes")
	return err
}
