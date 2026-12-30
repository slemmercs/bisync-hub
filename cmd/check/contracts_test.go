package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckNoShadowInterfaces_CleanAndDuplicate(t *testing.T) {
	// Arrange
	root := t.TempDir()
	typesDir := filepath.Join(root, "dashboard/frontend/src/types")
	if err := os.MkdirAll(typesDir, 0755); err != nil {
		t.Fatal(err)
	}
	gen := []byte("export interface Profile {\n  id: string\n}\nexport interface ActionResponse {\n  status: string\n}\n")
	if err := os.WriteFile(filepath.Join(typesDir, "models.gen.ts"), gen, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(typesDir, "models.ts"), []byte("export type { Profile, ActionResponse } from './models.gen'\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Act & Assert: clean re-exports pass
	if err := checkNoShadowInterfaces(root, gen, false); err != nil {
		t.Fatalf("expected clean re-exports to pass, got: %v", err)
	}

	// Arrange: introduce a manual shadow interface
	if err := os.WriteFile(filepath.Join(typesDir, "shadow.ts"), []byte("export interface Profile {\n  id: string\n}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Act & Assert: shadow interface is rejected
	err := checkNoShadowInterfaces(root, gen, false)
	if err == nil || !strings.Contains(err.Error(), "shadow.ts: Profile") {
		t.Fatalf("expected error mentioning 'shadow.ts: Profile', got: %v", err)
	}
}
