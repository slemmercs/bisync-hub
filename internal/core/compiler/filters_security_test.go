package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateFiltersFilePath_Security(t *testing.T) {
	// Arrange
	tmpDir := t.TempDir()
	validFile := filepath.Join(tmpDir, "filters.txt")
	if err := os.WriteFile(validFile, []byte("- *.tmp\n"), 0600); err != nil {
		t.Fatalf("failed to write valid filters file: %v", err)
	}

	home, _ := os.UserHomeDir()
	cases := []struct {
		name    string
		input   string
		wantErr string
	}{
		{name: "traversal", input: "../../etc/filters.txt", wantErr: "path traversal forbidden"},
		{name: "leading_hyphen", input: "-bad.txt", wantErr: "leading hyphen forbidden"},
		{name: "crlf", input: validFile + "\n", wantErr: "control character forbidden"},
		{name: "null_byte", input: validFile + "\x00", wantErr: "control character forbidden"},
		{name: "protected_etc", input: "/etc/passwd", wantErr: "protected control-plane directory"},
		{name: "protected_rclone_config", input: filepath.Join(home, ".config", "rclone", "rclone.conf"), wantErr: "protected control-plane directory"},
		{name: "valid_file", input: validFile, wantErr: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got, err := ValidateFiltersFilePath(tc.input)

			// Assert
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil (result=%q)", tc.wantErr, got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == "" {
				t.Fatal("expected normalized non-empty path")
			}
		})
	}
}
