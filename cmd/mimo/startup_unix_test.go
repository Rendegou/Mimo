//go:build linux || darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoginFiles(t *testing.T) {
	for _, platform := range []string{"darwin", "linux"} {
		dir := t.TempDir()
		exe := "/home/test/Space & 100%/Mimo"
		if on, err := loginFile(platform, dir, exe, nil); err != nil || on {
			t.Fatal(on, err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) > 0 {
			t.Fatal("read created login item")
		}
		for _, want := range []bool{true, true, false, false} {
			if on, err := loginFile(platform, dir, exe, &want); err != nil || on != want {
				t.Fatal(on, err)
			}
			if on, err := loginFile(platform, dir, exe, nil); err != nil || on != want {
				t.Fatal(on, err)
			}
		}
	}
}

func TestLegacyLoginMigration(t *testing.T) {
	for _, platform := range []string{"darwin", "linux"} {
		dir := t.TempDir()
		exe := "/opt/Mimo"
		enable := true
		if _, err := loginFile(platform, dir, exe, &enable); err != nil {
			t.Fatal(err)
		}
		files, _ := filepath.Glob(filepath.Join(dir, "*", "io.github.rendegou.mimo.*"))
		if len(files) != 1 {
			t.Fatal(files)
		}
		path := files[0]
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		old := strings.Replace(path, "rendegou.mimo", "rendegou.threadsmonitor", 1)
		if err = os.Rename(path, old); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(old, []byte(strings.Replace(string(data), "rendegou.mimo", "rendegou.threadsmonitor", 1)), 0600); err != nil {
			t.Fatal(err)
		}
		if on, err := loginFile(platform, dir, exe, nil); err != nil || !on {
			t.Fatal(platform, on, err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != string(data) {
			t.Fatal(platform, err)
		}
		if _, err = os.Stat(old); !os.IsNotExist(err) {
			t.Fatal("duplicate login item")
		}
	}
}
