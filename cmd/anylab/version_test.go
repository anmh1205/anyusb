package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestVersionMatchesDesktopPackage(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "desktop", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		t.Fatal(err)
	}
	if version != pkg.Version {
		t.Fatalf("cmd/anylab version = %q, desktop/package.json = %q", version, pkg.Version)
	}
}
