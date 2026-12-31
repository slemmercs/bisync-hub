package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDedupe_RejectsUnsafeInputsAndUsesDoubleDash(t *testing.T) {
	var lastArgs []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/core/command" {
			var body struct {
				Command string   `json:"command"`
				Arg     []string `json:"arg"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			lastArgs = body.Arg
			_ = json.NewEncoder(w).Encode(map[string]any{"error": false, "result": "ok"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	c := NewRcloneClient(server.URL, "", "")

	badCases := []struct {
		name   string
		remote string
		path   string
		mode   string
	}{
		{"empty remote", "", "", "list"},
		{"flag remote", "--log-file=/tmp/x:1", "", "list"},
		{"flag path", "gdrive", "--config=/etc/passwd", "list"},
		{"inline backend", ":local:/etc", "", "list"},
		{"traversal path", "gdrive", "../secret", "list"},
		{"crlf remote", "gdrive\n", "", "list"},
		{"invalid mode", "gdrive", "docs", "interactive"},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			lastArgs = nil
			if _, err := c.Dedupe(context.Background(), tc.remote, tc.path, tc.mode, false); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if lastArgs != nil {
				t.Fatalf("expected no RC call for invalid input %s, got args=%v", tc.name, lastArgs)
			}
		})
	}

	t.Run("inserts double dash before target", func(t *testing.T) {
		lastArgs = nil
		if _, err := c.Dedupe(context.Background(), "gdrive", "docs", "list", true); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(lastArgs) < 2 || lastArgs[len(lastArgs)-2] != "--" || lastArgs[len(lastArgs)-1] != "gdrive:docs" {
			t.Fatalf("expected '-- gdrive:docs' at end of args, got %v", lastArgs)
		}
	})
}
