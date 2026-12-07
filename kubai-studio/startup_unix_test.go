//go:build linux || darwin

package main

import (
	"os"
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
