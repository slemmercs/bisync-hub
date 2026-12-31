package services

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/slemmercs/bisync-hub/internal/audit"
	"github.com/slemmercs/bisync-hub/internal/core/notifier"
	"github.com/slemmercs/bisync-hub/internal/core/security"
	"github.com/slemmercs/bisync-hub/internal/models"
	"github.com/slemmercs/bisync-hub/internal/profiles"
)

// hasPathTraversal checks if any path segment contains ".." before or after cleaning, or escapes root.
func hasPathTraversal(p string) bool {
	raw := strings.TrimSpace(p)
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '/' || r == '\\'
	})
	for _, part := range parts {
		if part == ".." {
			return true
		}
	}
	clean := filepath.Clean(raw)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return true
	}
	return false
}

// validateCreateRequest verifies arguments, constraints, and provider incompatibilities.
func (s *RemoteWizardService) validateCreateRequest(req models.CreateRemoteBridgeRequest, cleanName, cleanType string) error {
	if cleanName == "" {
		return fmt.Errorf("remote name cannot be empty")
	}
	if !validRemoteNameRegex.MatchString(cleanName) {
		return fmt.Errorf("invalid remote name %q: must contain only alphanumeric, period, dash, or underscore", cleanName)
	}
	if cleanType == "" {
		return fmt.Errorf("remote type cannot be empty")
	}
	cleanTypeLower := strings.ToLower(cleanType)

	if cleanTypeLower == "local" {
		return fmt.Errorf("creating remotes of type %q is disabled; use built-in local storage", cleanTypeLower)
	}

	if isBisyncIncompatible(cleanTypeLower) && req.CreateProfile {
		return fmt.Errorf("profile creation rejected: %s remotes are unsupported as targets for bidirectional sync", cleanType)
	}
	if CategorizeProvider(cleanTypeLower) == models.CategoryVirtual {
		if req.EncryptRemote {
			return fmt.Errorf("cannot wrap virtual remote %q (type: %s) in crypt", cleanName, cleanType)
		}
		if req.AccelerateHasher {
			return fmt.Errorf("cannot wrap virtual remote %q (type: %s) in hasher", cleanName, cleanType)
		}
	}
	subpathClean := strings.Trim(req.RemoteSubpath, "/\\ ")
	if isBucketBased(cleanTypeLower) && (req.EncryptRemote || req.AccelerateHasher) && subpathClean == "" {
		return fmt.Errorf("wrapping bucket-based provider %q in crypt or hasher requires specifying a bucket in remote_subpath", cleanType)
	}
	if req.CreateProfile && req.LocalPath != "" && hasPathTraversal(req.LocalPath) {
		return fmt.Errorf("invalid local_path %q: path traversal forbidden", req.LocalPath)
	}
	return nil
}

// CreateRemote validates configuration, calls /config/create, flushes caches, and optionally creates a sync profile.
func (s *RemoteWizardService) CreateRemote(ctx context.Context, req models.CreateRemoteBridgeRequest, actor string) (*models.CreateRemoteResult, error) {
	if s.Client == nil {
		return nil, fmt.Errorf("rclone client not configured")
	}

	cleanName := strings.TrimRight(strings.TrimSpace(req.Name), ":")
	cleanType := strings.TrimSpace(req.Type)
	if err := s.validateCreateRequest(req, cleanName, cleanType); err != nil {
		return nil, err
	}
	if err := validateVirtualCreateParameters(ctx, s.Config, s.Client, strings.ToLower(cleanType), req.Parameters); err != nil {
		return nil, err
	}

	unlock := s.lockRemote(cleanName)
	defer unlock()

	subpathClean := strings.Trim(req.RemoteSubpath, "/\\ ")

	// Guard against existing remote collision
	existing, err := s.Client.ListRemotes(ctx)
	if err == nil {
		for _, r := range existing {
			if strings.TrimRight(r, ":") == cleanName {
				return nil, fmt.Errorf("remote %q already exists", cleanName)
			}
		}
	}

	// Validate pasted OAuth token JSON shape before sending to rclone (never echo token content in errors)
	hasToken := false
	if rawToken, ok := req.Parameters["token"].(string); ok && strings.TrimSpace(rawToken) != "" {
		if models.IsOAuthProvider(cleanType) {
			var parsed map[string]any
			if err := json.Unmarshal([]byte(strings.TrimSpace(rawToken)), &parsed); err != nil || len(parsed) == 0 {
				return nil, fmt.Errorf("invalid OAuth token JSON: paste the complete JSON object output by 'rclone authorize %q'", cleanType)
			}
			at, _ := parsed["access_token"].(string)
			rt, _ := parsed["refresh_token"].(string)
			if strings.TrimSpace(at) == "" && strings.TrimSpace(rt) == "" {
				return nil, fmt.Errorf("invalid OAuth token JSON: paste the complete JSON object output by 'rclone authorize %q' containing access_token or refresh_token", cleanType)
			}
		}
		hasToken = true
	}

	// Build effective options; force nonInteractive in headless mode or when a token is already supplied
	// so rclone rcd never blocks waiting for xdg-open / a local browser on 127.0.0.1:53682.
	effectiveOpt := make(map[string]interface{}, len(req.Opt)+1)
	for k, v := range req.Opt {
		effectiveOpt[k] = v
	}
	isHeadless := notifier.IsHeadless()
	if _, explicit := effectiveOpt["nonInteractive"]; !explicit && (isHeadless || hasToken) {
		effectiveOpt["nonInteractive"] = true
	}

	// Issue Rclone RC config/create and inspect follow-up State for multi-step OAuth providers
	createResp, err := s.Client.CreateRemoteWithResponse(ctx, cleanName, cleanType, req.Parameters, effectiveOpt)
	if err != nil {
		return nil, fmt.Errorf("failed to create remote %q: %w", cleanName, err)
	}
	if createResp != nil && strings.TrimSpace(createResp.Error) != "" {
		return nil, fmt.Errorf("failed to create remote %q: %s", cleanName, createResp.Error)
	}

	if s.Telemetry != nil {
		s.Telemetry.FlushRemotesCache()
	}

	// Safeguard #1: Surface non-empty follow-up State from multi-step OAuth providers (OneDrive/SharePoint/Drive)
	if createResp != nil && strings.TrimSpace(createResp.State) != "" {
		cfgOpt := models.ParseConfigOption(createResp.Option)
		nextStep := fmt.Sprintf("Additional provider configuration is required (state: %s). Run 'rclone config update %s:' to finish setup.", createResp.State, cleanName)
		if cfgOpt != nil && cfgOpt.Help != "" {
			nextStep = cfgOpt.Help
		}
		res := &models.CreateRemoteResult{
			RemoteName:   cleanName,
			RemoteType:   cleanType,
			NeedsAuth:    false,
			ConfigState:  createResp.State,
			ConfigOption: cfgOpt,
			NextStep:     nextStep,
			Status:       "config_step_required",
			Success:      true,
			Message:      fmt.Sprintf("Remote %q created, but requires an additional configuration step: %s", cleanName, nextStep),
		}
		if s.Logger != nil {
			s.Logger.Info(fmt.Sprintf("[remotes] Remote %q (type: %s) created by %s (status: %s, state: %s)", cleanName, cleanType, actor, res.Status, res.ConfigState))
		}
		if s.Audit != nil {
			redactedParams := security.RedactSecrets(req.Parameters)
			_, _ = s.Audit.RecordEvent("", audit.ActionRemoteCreated, actor, map[string]any{
				"remote":       cleanName,
				"type":         cleanType,
				"config_state": createResp.State,
				"parameters":   redactedParams,
			})
		}
		return res, nil
	}

	// Probe OAuth status in case this provider initiated an interactive OAuth flow
	needsAuth := false
	authURL := ""
	status := "created"
	if s.Client != nil && !hasToken {
		if oStatus, oURL, err := s.Client.OAuthStatus(ctx); err == nil && (oStatus == "running" || oURL != "") {
			needsAuth = true
			authURL = oURL
			status = "oauth_pending"
		}
	}

	if !needsAuth && !hasToken && isHeadless && models.IsOAuthProvider(cleanType) {
		needsAuth = true
		status = "headless_auth_required"
	}

	if s.Logger != nil {
		s.Logger.Info(fmt.Sprintf("[remotes] Remote %q (type: %s) created by %s (status: %s)", cleanName, cleanType, actor, status))
	}

	res := &models.CreateRemoteResult{
		RemoteName: cleanName,
		RemoteType: cleanType,
		NeedsAuth:  needsAuth,
		AuthURL:    authURL,
		Status:     status,
		Success:    true,
		Message:    fmt.Sprintf("Remote %q created successfully", cleanName),
	}
	if needsAuth && authURL != "" {
		res.Message = fmt.Sprintf("Remote %q created. Browser authorization required at: %s", cleanName, authURL)
	} else if status == "headless_auth_required" {
		res.Message = fmt.Sprintf("Remote %q created. Headless mode requires pasting a token from: rclone authorize %q", cleanName, cleanType)
	}

	targetRemoteForProfile, targetRemoteSubpath, cryptErr := s.applyCryptOverlay(ctx, req, cleanName, subpathClean, actor, res)
	if cryptErr != nil {
		return res, nil
	}

	targetRemoteForProfile, targetRemoteSubpath, hasherErr := s.applyHasherOverlay(ctx, req, cleanName, targetRemoteForProfile, targetRemoteSubpath, actor, res)
	if hasherErr != nil {
		return res, nil
	}

	if req.CreateProfile {
		s.provisionProfile(ctx, req, targetRemoteForProfile, targetRemoteSubpath, cleanName, res)
	}

	if s.Audit != nil {
		redactedParams := security.RedactSecrets(req.Parameters)
		details := map[string]any{
			"remote":     cleanName,
			"type":       cleanType,
			"parameters": redactedParams,
		}
		if res.ProfileID != "" {
			details["profile_id"] = res.ProfileID
		}
		if targetRemoteForProfile != cleanName {
			details["overlay_remote"] = targetRemoteForProfile
		}
		_, _ = s.Audit.RecordEvent("", audit.ActionRemoteCreated, actor, details)
	}

	return res, nil
}

// provisionProfile provisions an associated sync profile for the created remote.
func (s *RemoteWizardService) provisionProfile(
	ctx context.Context,
	req models.CreateRemoteBridgeRequest,
	targetRemoteForProfile string,
	targetRemoteSubpath string,
	cleanName string,
	res *models.CreateRemoteResult,
) {
	localPath := strings.TrimSpace(req.LocalPath)
	if localPath == "" {
		res.Message += " (profile skipped: local_path required)"
		return
	}

	if hasPathTraversal(localPath) {
		res.Message += " (profile skipped: invalid path traversal in local_path)"
		return
	}

	cleanLocal := filepath.Clean(localPath)
	if s.Profiles == nil {
		res.Message += " (profile skipped: profiles service not initialized)"
		return
	}

	profName := strings.TrimSpace(req.ProfileName)
	if profName == "" {
		profName = targetRemoteForProfile
	}

	newProf := &profiles.Profile{
		Name:       profName,
		Remote:     targetRemoteForProfile,
		RemotePath: targetRemoteSubpath,
		LocalPath:  cleanLocal,
		Schedule:   strings.TrimSpace(req.Schedule),
	}

	createdProf, err := s.Profiles.Create(ctx, newProf)
	if err != nil {
		res.Message = fmt.Sprintf("Remote %q created, but profile provisioning failed: %v", cleanName, err)
		return
	}

	res.ProfileID = createdProf.ID
	res.ProfileName = createdProf.Name
	res.Message = fmt.Sprintf("Remote %q and profile %q created successfully", targetRemoteForProfile, createdProf.Name)
}
