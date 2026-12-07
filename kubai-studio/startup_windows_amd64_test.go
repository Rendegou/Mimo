package main

import (
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os"
	"testing"
)

func TestLoginEntry(t *testing.T) {
	path := fmt.Sprintf(`Software\MimoTest-%d`, os.Getpid())
	defer registry.DeleteKey(registry.CURRENT_USER, path)
	exe := `C:\Program Files\测试\Mimo.exe`
	if on, err := runEntry(path, exe, nil); err != nil || on {
		t.Fatal(on, err)
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.READ); err == nil {
		k.Close()
		t.Fatal("query created a key")
	}
	for _, want := range []bool{true, true, false, false} {
		if on, err := runEntry(path, exe, &want); err != nil || on != want {
			t.Fatal(on, err)
		}
		if on, err := runEntry(path, exe, nil); err != nil || on != want {
			t.Fatal(on, err)
		}
	}
}
