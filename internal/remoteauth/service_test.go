package remoteauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/core/client"
	"github.com/slemmercs/rclone-bisync/internal/models"
)

func TestAuditLogger(t *testing.T) {
	// Arrange
	logger := NewAuditLogger(3)

	// Act 1: Log events within capacity
	logger.LogEvent("oauth_reconnect_started", "gdrive", "started", "Beginning re-authentication")
	logger.LogEvent("oauth_credentials_updated", "gdrive", "success", "Updated custom OAuth app credentials")
	logger.LogEvent("oauth_reconnect_success", "gdrive", "success", "Connected")

	// Assert 1: Items retrieved newest-first
	events := logger.GetEvents(10)
	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %d", len(events))
	}
	if events[0].Event != "oauth_reconnect_success" {
		t.Fatalf("expected newest event first, got %s", events[0].Event)
	}

	// Act 2: Exceed capacity to trigger ring-buffer eviction
	logger.LogEvent("oauth_validation_success", "onedrive", "success", "Valid")
	eventsAfterEviction := logger.GetEvents(10)
	if len(eventsAfterEviction) != 3 {
		t.Fatalf("expected capacity capped at 3, got %d", len(eventsAfterEviction))
	}
	if eventsAfterEviction[0].Event != "oauth_validation_success" {
		t.Fatalf("expected newest event to be oauth_validation_success, got %s", eventsAfterEviction[0].Event)
	}

	// Act 3: Verify sensitive string redaction in details
	logger.LogEvent("oauth_secret_leak_test", "gdrive", "info", "ya29.sensitive_token_value_here_123456789")
	latest := logger.GetEvents(1)
	if latest[0].Details != "********" {
		t.Fatalf("expected sensitive details to be masked with ********, got: %s", latest[0].Details)
	}

	// Act 4: Limit edge cases (negative, zero, and excessively large limit values)
	if eventsNeg := logger.GetEvents(-5); len(eventsNeg) == 0 {
		t.Fatal("expected fallback to total events for negative limit")
	}
	if eventsZero := logger.GetEvents(0); len(eventsZero) == 0 {
		t.Fatal("expected fallback to total events for zero limit")
	}
	if eventsHuge := logger.GetEvents(50000); len(eventsHuge) > 3 {
		t.Fatalf("expected clamped events length, got %d", len(eventsHuge))
	}

	// Act 5: Clear
	logger.Clear()
	if len(logger.GetEvents(10)) != 0 {
		t.Fatal("expected empty events after Clear")
	}
}

func TestValidator(t *testing.T) {
	// Arrange
	var aboutHandler func(w http.ResponseWriter, r *http.Request)
	var listHandler func(w http.ResponseWriter, r *http.Request)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/operations/about":
			if aboutHandler != nil {
				aboutHandler(w, r)
			} else {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"total": 1000}`))
			}
		case "/operations/list":
			if listHandler != nil {
				listHandler(w, r)
			} else {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"list": []}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	rClient := client.NewRcloneClient(server.URL, "user", "pass")
	svc := NewRemoteAuthService(&config.Config{}, rClient, nil)
	ctx := context.Background()

	// Scenario 1: operations/about succeeds
	resp1, err := svc.ValidateRemote(ctx, "gdrive")
	if err != nil || !resp1.Valid || resp1.Status != models.AuthStatusConnected {
		t.Fatalf("expected connected for about success: %+v, err=%v", resp1, err)
	}

	// Scenario 2: operations/about fails, operations/list succeeds
	aboutHandler = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}
	resp2, err := svc.ValidateRemote(ctx, "gdrive")
	if err != nil || !resp2.Valid || resp2.Status != models.AuthStatusConnected {
		t.Fatalf("expected connected for list fallback success: %+v, err=%v", resp2, err)
	}

	// Scenario 3: operations/about and operations/list fail with OAuth expired error
	listHandler = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error": "oauth2: cannot fetch token: 400 Bad Request, invalid_grant"}`))
	}
	resp3, err := svc.ValidateRemote(ctx, "gdrive")
	if err != nil || resp3.Valid || resp3.Status != models.AuthStatusAuthorizationRequired {
		t.Fatalf("expected authorization_required for invalid_grant error: %+v, err=%v", resp3, err)
	}

	// Scenario 4: operations/list fails with generic connection error
	listHandler = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`dial tcp 1.2.3.4: connection refused`))
	}
	resp4, err := svc.ValidateRemote(ctx, "gdrive")
	if err != nil || resp4.Valid || resp4.Status != models.AuthStatusError {
		t.Fatalf("expected error status for connection refused: %+v, err=%v", resp4, err)
	}

	// Scenario 5: User-initiated ValidateRemote records audit events
	auditEvents := svc.GetAuditEvents(10)
	if len(auditEvents) == 0 {
		t.Fatal("expected audit events to be recorded for ValidateRemote calls")
	}
}

func TestHealthAssessment(t *testing.T) {
	// Arrange
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/listremotes":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"remotes": ["gdrive_shared", "gdrive_custom", "s3_backup", "dropbox_no_token", "broken_remote"]}`))
		case "/config/get":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req["name"] {
			case "gdrive_shared":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"type":"drive","client_id":"","token":"{\"access_token\":\"ya29.sample\",\"expiry\":\"2026-10-22T20:00:00Z\"}"}`))
			case "gdrive_custom":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"type":"drive","client_id":"custom-app-id.apps.googleusercontent.com","client_secret":"sec123","token":"{\"access_token\":\"ya29.sample\"}"}`))
			case "s3_backup":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"type":"s3","endpoint":"s3.amazonaws.com"}`))
			case "dropbox_no_token":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"type":"dropbox"}`))
			case "broken_remote":
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`internal rclone error`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		case "/operations/about":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["fs"] == "gdrive_shared:" || req["fs"] == "gdrive_custom:" || req["fs"] == "s3_backup:" {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"total": 5000000}`))
			} else {
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	cfg := &config.Config{
		RemotePath: "gdrive_shared:",
	}
	rClient := client.NewRcloneClient(server.URL, "user", "pass")
	svc := NewRemoteAuthService(cfg, rClient, nil)
	ctx := context.Background()

	// Act & Assert 1: Google Drive with shared client_id -> Migration Required
	h1, err := svc.GetRemoteAuthHealth(ctx, "gdrive_shared")
	if err != nil {
		t.Fatalf("unexpected error for gdrive_shared: %v", err)
	}
	if h1.Status != models.AuthStatusMigrationRequired {
		t.Fatalf("expected status %s, got %s", models.AuthStatusMigrationRequired, h1.Status)
	}
	if !h1.IsActiveTarget {
		t.Fatal("expected gdrive_shared to be marked as active target")
	}

	// Act & Assert 2: Google Drive with custom credentials -> Connected
	h2, err := svc.GetRemoteAuthHealth(ctx, "gdrive_custom")
	if err != nil {
		t.Fatalf("unexpected error for gdrive_custom: %v", err)
	}
	if h2.Status != models.AuthStatusConnected {
		t.Fatalf("expected status %s, got %s", models.AuthStatusConnected, h2.Status)
	}
	if !h2.HasClientSecret {
		t.Fatal("expected has_client_secret to be true")
	}

	// Act & Assert 3: Non-OAuth provider (s3) -> Connected, is_oauth=false
	h3, err := svc.GetRemoteAuthHealth(ctx, "s3_backup")
	if err != nil {
		t.Fatalf("unexpected error for s3_backup: %v", err)
	}
	if h3.IsOAuth || h3.Status != models.AuthStatusConnected {
		t.Fatalf("expected non-oauth connected for s3, got isOAuth=%v, status=%s", h3.IsOAuth, h3.Status)
	}

	// Act & Assert 4: OAuth provider without token -> Authorization Required
	h4, err := svc.GetRemoteAuthHealth(ctx, "dropbox_no_token")
	if err != nil {
		t.Fatalf("unexpected error for dropbox_no_token: %v", err)
	}
	if h4.Status != models.AuthStatusAuthorizationRequired {
		t.Fatalf("expected status %s for missing token, got %s", models.AuthStatusAuthorizationRequired, h4.Status)
	}

	// Act & Assert 5: Remote with broken config/get -> Error
	h5, err := svc.GetRemoteAuthHealth(ctx, "broken_remote")
	if err != nil {
		t.Fatalf("unexpected error for broken_remote: %v", err)
	}
	if h5.Status != models.AuthStatusError {
		t.Fatalf("expected status %s for broken config, got %s", models.AuthStatusError, h5.Status)
	}

	// Act & Assert 6: Query aggregate auth status
	allResp, err := svc.GetAllRemotesAuthStatus(ctx)
	if err != nil {
		t.Fatalf("unexpected GetAllRemotesAuthStatus error: %v", err)
	}
	if allResp.Summary.TotalRemotes != 5 {
		t.Fatalf("expected 5 total remotes, got %d", allResp.Summary.TotalRemotes)
	}
	if allResp.Summary.OAuthRemotes != 3 {
		t.Fatalf("expected 3 OAuth remotes, got %d", allResp.Summary.OAuthRemotes)
	}
	if allResp.Summary.MigrationRequired != 1 {
		t.Fatalf("expected 1 migration required, got %d", allResp.Summary.MigrationRequired)
	}
	if allResp.Summary.AuthorizationRequired != 1 {
		t.Fatalf("expected 1 authorization required, got %d", allResp.Summary.AuthorizationRequired)
	}
	if allResp.Summary.Connected != 2 {
		t.Fatalf("expected 2 connected, got %d", allResp.Summary.Connected)
	}
	if allResp.Summary.Errors != 1 {
		t.Fatalf("expected 1 error, got %d", allResp.Summary.Errors)
	}

	// Act & Assert 7: Passive health assessment must NEVER pollute the audit log
	if len(svc.GetAuditEvents(10)) != 0 {
		t.Fatalf("expected 0 audit events during passive health assessment, got %d", len(svc.GetAuditEvents(10)))
	}

	// Act & Assert 8: Explicit CheckAllRemotesAuth validates and records audit events
	checkResp, err := svc.CheckAllRemotesAuth(ctx)
	if err != nil {
		t.Fatalf("unexpected CheckAllRemotesAuth error: %v", err)
	}
	if checkResp.Summary.TotalRemotes != 5 {
		t.Fatalf("expected 5 total remotes, got %d", checkResp.Summary.TotalRemotes)
	}
	if len(svc.GetAuditEvents(10)) == 0 {
		t.Fatal("expected audit events to be recorded for explicit CheckAllRemotesAuth")
	}
}

func TestMigrationUpdateCredentials(t *testing.T) {
	// Arrange
	var receivedPayload map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/config/update" {
			_ = json.NewDecoder(r.Body).Decode(&receivedPayload)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	rClient := client.NewRcloneClient(server.URL, "user", "pass")
	svc := NewRemoteAuthService(&config.Config{}, rClient, nil)
	ctx := context.Background()

	// Act 1: Validation checks on inputs
	if err := svc.UpdateCredentials(ctx, "", "id", "sec"); err == nil {
		t.Fatal("expected error on empty remote name")
	}
	if err := svc.UpdateCredentials(ctx, "gdrive", "", "sec"); err == nil {
		t.Fatal("expected error on empty client_id")
	}

	// Act 2: Valid update
	err := svc.UpdateCredentials(ctx, "gdrive:", "my-client-id", "my-client-secret")
	if err != nil {
		t.Fatalf("expected UpdateCredentials to succeed: %v", err)
	}

	// Assert 2: Verify received parameters
	if receivedPayload["name"] != "gdrive" {
		t.Fatalf("expected name gdrive, got %v", receivedPayload["name"])
	}
	params, ok := receivedPayload["parameters"].(map[string]interface{})
	if !ok || params["client_id"] != "my-client-id" || params["client_secret"] != "my-client-secret" {
		t.Fatalf("unexpected parameters payload: %v", params)
	}

	// Assert 3: Audit event recorded without leaking client_secret
	events := svc.GetAuditEvents(5)
	if len(events) == 0 {
		t.Fatal("expected audit event for credentials update")
	}
	if strings.Contains(events[0].Details, "my-client-secret") {
		t.Fatal("security violation: client_secret leaked into audit details")
	}
}

func TestReconnectRemote(t *testing.T) {
	origHeadless := isHeadlessFn
	isHeadlessFn = func() bool { return false }
	defer func() { isHeadlessFn = origHeadless }()

	// Arrange
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/oauthstatus":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status": "running", "authUrl": "http://127.0.0.1:53682/auth?state=xyz"}`))
		case "/config/oauthstop":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	mockRunnerCalled := false
	mockRunner := func(ctx context.Context, name string, env []string, args ...string) (string, error) {
		mockRunnerCalled = true
		if len(args) != 4 || args[0] != "config" || args[1] != "reconnect" || args[2] != "gdrive:" || args[3] != "--auto-confirm" {
			return "", fmt.Errorf("unexpected args: %v", args)
		}
		return "Log in to Google Drive in your browser", nil
	}

	rClient := client.NewRcloneClient(server.URL, "user", "pass")
	svc := NewRemoteAuthService(&config.Config{}, rClient, mockRunner)
	ctx := context.Background()

	// Act 1: Empty remote
	if _, err := svc.ReconnectRemote(ctx, ""); err == nil {
		t.Fatal("expected error on empty remote")
	}

	// Act 2: Successful reconnect
	resp, err := svc.ReconnectRemote(ctx, "gdrive")
	if err != nil {
		t.Fatalf("expected ReconnectRemote to succeed: %v", err)
	}
	if !mockRunnerCalled {
		t.Fatal("expected mockRunner to be invoked")
	}
	if resp.Status != "success" || resp.Remote != "gdrive" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.AuthURL != "http://127.0.0.1:53682/auth?state=xyz" {
		t.Fatalf("expected authUrl to be populated from OAuthStatus, got: %s", resp.AuthURL)
	}

	// Act 3: Concurrency protection (overlapping reconnects on the same remote)
	var wg sync.WaitGroup
	started := make(chan struct{})
	blockRunner := func(ctx context.Context, name string, env []string, args ...string) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	}

	blockingSvc := NewRemoteAuthService(&config.Config{}, rClient, blockRunner)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = blockingSvc.ReconnectRemote(ctx, "gdrive")
	}()

	<-started // Wait for first reconnect to begin
	// Attempt concurrent second reconnect on the same remote
	respOverlap, errOverlap := blockingSvc.ReconnectRemote(ctx, "gdrive")
	if errOverlap == nil || respOverlap.Status != "error" {
		t.Fatalf("expected overlapping reconnect to be rejected: %+v, err=%v", respOverlap, errOverlap)
	}

	// Stop OAuth to release the blocked goroutine
	if err := blockingSvc.StopOAuth(ctx); err != nil {
		t.Fatalf("expected StopOAuth to succeed: %v", err)
	}
	wg.Wait()

	// Test CancelReconnect
	var wg2 sync.WaitGroup
	started2 := make(chan struct{})
	blockRunner2 := func(ctx context.Context, name string, env []string, args ...string) (string, error) {
		close(started2)
		<-ctx.Done()
		return "", ctx.Err()
	}
	cancellingSvc := NewRemoteAuthService(&config.Config{}, rClient, blockRunner2)
	wg2.Add(1)
	go func() {
		defer wg2.Done()
		_, _ = cancellingSvc.ReconnectRemote(ctx, "gdrive")
	}()
	<-started2
	if !cancellingSvc.CancelReconnect("gdrive") {
		t.Fatal("expected CancelReconnect to return true for active reconnect")
	}
	if cancellingSvc.CancelReconnect("nonexistent") {
		t.Fatal("expected CancelReconnect to return false for nonexistent reconnect")
	}
	wg2.Wait()

	// Act 4: Runner error handling
	failRunner := func(ctx context.Context, name string, env []string, args ...string) (string, error) {
		return "", errors.New("browser execution failed")
	}
	failSvc := NewRemoteAuthService(&config.Config{}, rClient, failRunner)
	failResp, failErr := failSvc.ReconnectRemote(ctx, "onedrive")
	if failErr == nil || failResp.Status != "error" {
		t.Fatalf("expected error on failed runner: %+v, err=%v", failResp, failErr)
	}
}

func TestServiceConstructorAndLabels(t *testing.T) {
	// Arrange
	mockRC := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer mockRC.Close()

	cfg := &config.Config{
		RCAPIURL: mockRC.URL,
		RCUser:   "admin",
		RCPass:   "secret",
	}

	// Act 1: Constructor with nil client & runner
	svc := NewRemoteAuthService(cfg, nil, nil)
	if svc == nil || svc.Client == nil || svc.Runner == nil {
		t.Fatal("expected NewRemoteAuthService to initialize default client and runner")
	}

	// Act 2: Constructor with invalid capacity for logger
	logger := NewAuditLogger(0)
	if logger.maxSize != DefaultMaxAuditEvents {
		t.Fatalf("expected default max size %d, got %d", DefaultMaxAuditEvents, logger.maxSize)
	}

	// Act 3: GetProviderLabel fallbacks
	if lbl := GetProviderLabel("drive"); lbl != "Google Drive" {
		t.Fatalf("expected Google Drive, got %s", lbl)
	}
	if lbl := GetProviderLabel("customprovider"); lbl != "Customprovider" {
		t.Fatalf("expected Customprovider, got %s", lbl)
	}
	if lbl := GetProviderLabel(""); lbl != "Unknown" {
		t.Fatalf("expected Unknown, got %s", lbl)
	}

	// Act 4: IsOAuthProvider
	if !IsOAuthProvider("onedrive") || !IsOAuthProvider("DROPBOX") {
		t.Fatal("expected onedrive and dropbox to be oauth providers")
	}
	if IsOAuthProvider("s3") || IsOAuthProvider("local") {
		t.Fatal("expected s3 and local not to be oauth providers")
	}
}

func TestCollectSessionEnvironment(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	configDir := filepath.Join(tmpDir, ".config")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}

	dbusContent := `# DBus session variables
DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/dbus-test
# comment line

DISPLAY=:0
INVALID_LINE_NO_EQUALS
`
	if err := os.WriteFile(filepath.Join(configDir, "dbus-vars"), []byte(dbusContent), 0600); err != nil {
		t.Fatalf("failed to write dbus-vars: %v", err)
	}

	env := collectSessionEnvironment()
	if len(env) == 0 {
		t.Fatal("expected non-empty environment")
	}
	foundDbus, foundDisplay := false, false
	for _, entry := range env {
		if entry == "DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/dbus-test" {
			foundDbus = true
		}
		if entry == "DISPLAY=:0" {
			foundDisplay = true
		}
	}
	if !foundDbus {
		t.Errorf("expected DBUS_SESSION_BUS_ADDRESS in env")
	}
	if !foundDisplay {
		t.Errorf("expected DISPLAY in env")
	}
}

func TestValidateRemoteName(t *testing.T) {
	testCases := []struct {
		name    string
		remote  string
		wantErr bool
	}{
		{"valid simple", "drive", false},
		{"valid with colon", "drive:", false},
		{"valid with dots and dashes", "gdrive-backup_2.0", false},
		{"empty string", "", true},
		{"whitespace only", "   ", true},
		{"leading dash/flag", "--config", true},
		{"leading dash single", "-drive", true},
		{"path traversal forward", "drive/../../etc", true},
		{"path traversal backslash", "drive\\..\\etc", true},
		{"command injection semicolon", "drive;rm -rf /", true},
		{"command injection dollar", "drive$FOO", true},
		{"leading dot", ".hidden", true},
		{"too long (>64)", strings.Repeat("a", 65), true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateRemoteName(tc.remote)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateRemoteName(%q) err = %v, wantErr = %v", tc.remote, err, tc.wantErr)
			}
		})
	}
}

func TestReconnectRemote_ConfigFlag(t *testing.T) {
	origHeadless := isHeadlessFn
	isHeadlessFn = func() bool { return false }
	defer func() { isHeadlessFn = origHeadless }()

	var capturedArgs []string
	runner := func(ctx context.Context, name string, env []string, args ...string) (string, error) {
		capturedArgs = args
		return "reconnected", nil
	}

	cfg := &config.Config{
		RcloneConfigFile: "/custom/path/rclone.conf",
	}

	service := NewRemoteAuthService(cfg, nil, runner)
	resp, err := service.ReconnectRemote(context.Background(), "myremote")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "success" {
		t.Fatalf("expected status success, got %s", resp.Status)
	}

	// Verify --config was passed
	foundConfig := false
	for i, arg := range capturedArgs {
		if arg == "--config" && i+1 < len(capturedArgs) && capturedArgs[i+1] == "/custom/path/rclone.conf" {
			foundConfig = true
			break
		}
	}
	if !foundConfig {
		t.Fatalf("expected --config /custom/path/rclone.conf in args, got %v", capturedArgs)
	}
}

func TestReconnectRemote_HeadlessAndSubmitToken(t *testing.T) {
	origHeadless := isHeadlessFn
	isHeadlessFn = func() bool { return true }
	defer func() { isHeadlessFn = origHeadless }()

	var updatedParams map[string]string
	var updatedOpt map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "drive"})
		case "/config/update":
			var body struct {
				Name       string            `json:"name"`
				Parameters map[string]string `json:"parameters"`
				Opt        map[string]any    `json:"opt"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			updatedParams = body.Parameters
			updatedOpt = body.Opt
			_ = json.NewEncoder(w).Encode(map[string]any{})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	runnerCalled := false
	runner := func(ctx context.Context, name string, env []string, args ...string) (string, error) {
		runnerCalled = true
		return "", nil
	}

	rClient := client.NewRcloneClient(server.URL, "", "")
	svc := NewRemoteAuthService(&config.Config{}, rClient, runner)

	// 1. Headless ReconnectRemote returns immediately with rclone authorize command
	resp, err := svc.ReconnectRemote(context.Background(), "gdrive")
	if err != nil {
		t.Fatalf("unexpected error in headless reconnect: %v", err)
	}
	if runnerCalled {
		t.Fatalf("expected runner NOT to be called in headless mode")
	}
	if resp.Status != "headless_required" || resp.AuthorizeCommand != `rclone authorize "drive"` {
		t.Fatalf("unexpected headless response: %+v", resp)
	}

	// 2. SubmitToken rejects invalid JSON without echoing raw token
	_, err = svc.SubmitToken(context.Background(), "gdrive", "not-json-SECRET_XYZ")
	if err == nil {
		t.Fatalf("expected error for invalid token JSON")
	}
	if strings.Contains(err.Error(), "SECRET_XYZ") {
		t.Fatalf("error leaked raw token value: %v", err)
	}

	// 3. SubmitToken persists valid token JSON via config/update
	validTok := `{"access_token":"tok123","expiry":"2099-01-01T00:00:00Z"}`
	tokResp, err := svc.SubmitToken(context.Background(), "gdrive", validTok)
	if err != nil {
		t.Fatalf("unexpected error submitting valid token: %v", err)
	}
	if tokResp.Status != "success" || updatedParams["token"] != validTok {
		t.Fatalf("unexpected token update result: resp=%+v params=%+v", tokResp, updatedParams)
	}
	if updatedOpt["nonInteractive"] != true {
		t.Fatalf("expected opt.nonInteractive=true in /config/update payload, got %+v", updatedOpt)
	}

	// 3b. SubmitToken surfaces multi-step State responses as config_step_required
	stepSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"State":  "choose_drive",
			"Option": map[string]any{"Help": "Select your OneDrive drive."},
		})
	}))
	defer stepSrv.Close()
	stepSvc := NewRemoteAuthService(&config.Config{}, client.NewRcloneClient(stepSrv.URL, "", ""), runner)
	stepResp, err := stepSvc.SubmitToken(context.Background(), "onedrive_remote", validTok)
	if err != nil {
		t.Fatalf("unexpected error on config_step_required: %v", err)
	}
	if stepResp.Status != "config_step_required" || stepResp.Msg != "Select your OneDrive drive." {
		t.Fatalf("unexpected config_step_required response: %+v", stepResp)
	}

	// 4. Malformed provider type in config falls back to <provider>
	malformedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"type":"drive$(whoami)"}`))
	}))
	defer malformedSrv.Close()
	malformedSvc := NewRemoteAuthService(&config.Config{}, client.NewRcloneClient(malformedSrv.URL, "", ""), runner)
	malResp, err := malformedSvc.ReconnectRemote(context.Background(), "gdrive")
	if err != nil {
		t.Fatalf("unexpected error for malformed provider type: %v", err)
	}
	if malResp.AuthorizeCommand != `rclone authorize "<provider>"` {
		t.Fatalf("expected fallback authorize command, got %q", malResp.AuthorizeCommand)
	}
}

func TestContinueConfig_MultiStepOneDriveFlow(t *testing.T) {
	var calls []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls = append(calls, body)
		opt, _ := body["opt"].(map[string]any)
		switch opt["state"] {
		case "choose_type_done":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"State": "choose_drive",
				"Option": map[string]any{
					"Name":    "config_driveid",
					"Help":    "Select drive you want to use",
					"Default": "0",
					"Examples": []map[string]any{
						{"Value": "drv-123", "Help": "OneDrive Personal"},
					},
				},
			})
		case "choose_drive":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"State": "drive_ok",
				"Option": map[string]any{
					"Name":    "config_drive_ok",
					"Help":    "Found drive 'OneDrive'. Is this okay?",
					"Default": true,
				},
			})
		case "drive_ok":
			_ = json.NewEncoder(w).Encode(map[string]any{})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	svc := NewRemoteAuthService(&config.Config{}, client.NewRcloneClient(server.URL, "", ""), nil)

	r1, err := svc.ContinueConfig(context.Background(), "onedrive_remote", "choose_type_done", "onedrive")
	if err != nil {
		t.Fatalf("step 1 failed: %v", err)
	}
	if r1.Status != "config_step_required" || r1.ConfigState != "choose_drive" || r1.ConfigOption == nil || len(r1.ConfigOption.Examples) != 1 || r1.ConfigOption.Examples[0].Value != "drv-123" {
		t.Fatalf("unexpected step 1 response: %+v", r1)
	}

	r2, err := svc.ContinueConfig(context.Background(), "onedrive_remote", "choose_drive", "drv-123")
	if err != nil {
		t.Fatalf("step 2 failed: %v", err)
	}
	if r2.Status != "config_step_required" || r2.ConfigState != "drive_ok" || r2.ConfigOption == nil || r2.ConfigOption.Default != "true" {
		t.Fatalf("unexpected step 2 response: %+v", r2)
	}

	r3, err := svc.ContinueConfig(context.Background(), "onedrive_remote", "drive_ok", "true")
	if err != nil {
		t.Fatalf("step 3 failed: %v", err)
	}
	if r3.Status != "success" || r3.ConfigState != "" {
		t.Fatalf("unexpected step 3 response: %+v", r3)
	}
	if len(calls) != 3 {
		t.Fatalf("expected 3 RC calls, got %d", len(calls))
	}
}

func TestContinueConfig_ValidationAndRedaction(t *testing.T) {
	rcCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rcCalled = true
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Error": "token rejected: bearer ya29.secret_token_value",
		})
	}))
	defer server.Close()

	svc := NewRemoteAuthService(&config.Config{}, client.NewRcloneClient(server.URL, "", ""), nil)

	// SEC-P1-01: Empty state -> ErrInvalidConfigState, no RC call
	if _, err := svc.ContinueConfig(context.Background(), "onedrive_remote", "", "foo"); !errors.Is(err, ErrInvalidConfigState) {
		t.Fatalf("expected ErrInvalidConfigState for empty state, got %v", err)
	}
	// SEC-P1-02: Control char / oversized state -> ErrInvalidConfigState, no RC call
	if _, err := svc.ContinueConfig(context.Background(), "onedrive_remote", "choose_drive\n--rc-no-auth", "foo"); !errors.Is(err, ErrInvalidConfigState) {
		t.Fatalf("expected ErrInvalidConfigState for newline state, got %v", err)
	}
	if _, err := svc.ContinueConfig(context.Background(), "onedrive_remote", strings.Repeat("a", maxConfigStateLen+1), "foo"); !errors.Is(err, ErrInvalidConfigState) {
		t.Fatalf("expected ErrInvalidConfigState for oversized state, got %v", err)
	}
	if rcCalled {
		t.Fatal("expected RC /config/update not to be called for invalid states")
	}

	// SEC-P2-01: RC resp.Error secret is redacted before returning/logging and classified as ErrConfigStepRejected
	resp, err := svc.ContinueConfig(context.Background(), "onedrive_remote", "choose_drive", "drv-123")
	if err == nil {
		t.Fatal("expected error when RC returns Error field")
	}
	if !errors.Is(err, ErrConfigStepRejected) {
		t.Fatalf("expected ErrConfigStepRejected, got %v", err)
	}
	if strings.Contains(resp.Error, "ya29.secret_token_value") || strings.Contains(err.Error(), "ya29.secret_token_value") {
		t.Fatalf("expected bearer token to be redacted, got resp.Error=%q err=%q", resp.Error, err.Error())
	}
}

func TestUpdateCredentials_CacheInvalidation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{})
	}))
	defer server.Close()

	rcClient := client.NewRcloneClient(server.URL, "", "")
	service := NewRemoteAuthService(nil, rcClient, nil)

	// Set a cached status time
	service.mu.Lock()
	service.cachedStatusTime = time.Now()
	service.mu.Unlock()

	// Updating credentials should invalidate cache
	err := service.UpdateCredentials(context.Background(), "myremote", "client123", "secret456")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	service.mu.Lock()
	cacheTime := service.cachedStatusTime
	service.mu.Unlock()

	if !cacheTime.IsZero() {
		t.Fatalf("expected cachedStatusTime to be zero after credential update, got %v", cacheTime)
	}
}
