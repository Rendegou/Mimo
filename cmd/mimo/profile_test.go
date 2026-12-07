package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProfileMigration(t *testing.T) {
	dir := t.TempDir()
	old, current := filepath.Join(dir, "ThreadsMonitor"), filepath.Join(dir, "Mimo")
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"language", "mcp.key", "units.json", "gpu.json"} {
		if err := os.WriteFile(filepath.Join(old, name), []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if migrateDir(current, old) != current {
		t.Fatal("migration failed")
	}
	for _, name := range []string{"language", "mcp.key", "units.json", "gpu.json"} {
		if data, err := os.ReadFile(filepath.Join(current, name)); err != nil || string(data) != "sample" {
			t.Fatal(name, err)
		}
	}
	if err := os.Rename(current, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(current, 0700); err != nil {
		t.Fatal(err)
	}
	if migrateDir(current, old) != current {
		t.Fatal("overrode current profile")
	}
	if _, err := os.Stat(filepath.Join(current, "mcp.key")); !os.IsNotExist(err) {
		t.Fatal("revived old MCP key")
	}
}
