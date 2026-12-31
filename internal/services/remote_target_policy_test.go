package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/models"
)

func TestCreateRemote_RejectsLocalAndUnsafeAliasTargets(t *testing.T) {
	tmpDir := t.TempDir()
	allowedRoot := filepath.Join(tmpDir, "allowed")
	protectedDir := filepath.Join(tmpDir, "config")
	outsideDir := filepath.Join(tmpDir, "outside")
	for _, d := range []string{allowedRoot, protectedDir, outsideDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	createCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/listremotes":
			_ = json.NewEncoder(w).Encode(map[string][]string{"remotes": {"host_local:", "bad_alias:"}})
		case "/config/get":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req["name"] {
			case "host_local":
				_ = json.NewEncoder(w).Encode(map[string]any{"type": "local"})
			case "bad_alias":
				_ = json.NewEncoder(w).Encode(map[string]any{"type": "alias", "remote": protectedDir})
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{"type": "drive"})
			}
		case "/config/create":
			createCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{})
		case "/operations/oauth/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "idle"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := &config.Config{
		RcloneConfigFile:  filepath.Join(protectedDir, "rclone.conf"),
		AllowedLocalRoots: []string{allowedRoot},
	}
	c := client.NewRcloneClient(server.URL, "", "")
	svc := NewRemoteWizardService(cfg, c, nil, nil, nil)

	tests := []struct {
		name    string
		req     models.CreateRemoteBridgeRequest
		wantErr string
	}{
		{"local type", models.CreateRemoteBridgeRequest{Name: "my_local", Type: "local"}, "disabled"},
		{"alias protected", models.CreateRemoteBridgeRequest{Name: "cfg_alias", Type: "alias", Parameters: map[string]any{"remote": protectedDir}}, "protected"},
		{"alias outside", models.CreateRemoteBridgeRequest{Name: "out_alias", Type: "alias", Parameters: map[string]any{"remote": outsideDir}}, "ALLOWED_LOCAL_ROOTS"},
		{"alias inline", models.CreateRemoteBridgeRequest{Name: "inline_alias", Type: "alias", Parameters: map[string]any{"remote": ":local:/etc"}}, "inline backend connection string"},
		{"alias chain local", models.CreateRemoteBridgeRequest{Name: "chain_local", Type: "alias", Parameters: map[string]any{"remote": "host_local:"}}, "local backend"},
		{"alias chain protected", models.CreateRemoteBridgeRequest{Name: "chain_alias", Type: "alias", Parameters: map[string]any{"remote": "bad_alias:sub"}}, "protected"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			createCalled = false
			_, err := svc.CreateRemote(context.Background(), tc.req, "test")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
			if createCalled {
				t.Fatalf("RC /config/create must not be called when validation fails")
			}
		})
	}

	t.Run("allows alias inside allowed roots", func(t *testing.T) {
		createCalled = false
		sub := filepath.Join(allowedRoot, "sub")
		if err := os.MkdirAll(sub, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", sub, err)
		}
		_, err := svc.CreateRemote(context.Background(), models.CreateRemoteBridgeRequest{
			Name: "ok_alias", Type: "alias", Parameters: map[string]any{"remote": sub},
		}, "test")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !createCalled {
			t.Fatalf("expected RC /config/create to be called for valid alias")
		}
	})
}

func TestWrapRemoteInCryptAndHasher_RejectsUnsafeTargets(t *testing.T) {
	tmpDir := t.TempDir()
	allowedRoot := filepath.Join(tmpDir, "allowed")
	protectedDir := filepath.Join(tmpDir, "config")
	outsideDir := filepath.Join(tmpDir, "outside")
	for _, d := range []string{allowedRoot, protectedDir, outsideDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	createCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/listremotes":
			_ = json.NewEncoder(w).Encode(map[string][]string{"remotes": {"host_local:"}})
		case "/config/get":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["name"] == "host_local" {
				_ = json.NewEncoder(w).Encode(map[string]any{"type": "local"})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"type": "drive"})
			}
		case "/core/obscure":
			_ = json.NewEncoder(w).Encode(map[string]string{"obscured": "obs"})
		case "/config/create":
			createCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := &config.Config{
		RcloneConfigFile:  filepath.Join(protectedDir, "rclone.conf"),
		AllowedLocalRoots: []string{allowedRoot},
	}
	c := client.NewRcloneClient(server.URL, "", "")
	cryptSvc := NewCryptService(cfg, c, nil, nil, nil)
	hasherSvc := NewHasherService(cfg, c, nil, nil, nil)

	for _, target := range []string{protectedDir, outsideDir, ":local:/etc", "host_local:", "local:" + protectedDir} {
		createCalled = false
		if _, err := cryptSvc.WrapRemoteInCrypt(context.Background(), models.CryptWrapRequest{Name: "c_test", Remote: target, Password: "pw"}, "test"); err == nil {
			t.Errorf("WrapRemoteInCrypt(%q): expected error", target)
		}
		if _, err := hasherSvc.WrapRemoteInHasher(context.Background(), models.HasherWrapRequest{Name: "h_test", Remote: target}, "test"); err == nil {
			t.Errorf("WrapRemoteInHasher(%q): expected error", target)
		}
		if createCalled {
			t.Errorf("RC /config/create called for unsafe target %q", target)
		}
	}
}

