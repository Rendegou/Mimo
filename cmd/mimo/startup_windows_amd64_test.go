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

func TestLoginUpgrade(t *testing.T) {
	path := fmt.Sprintf(`Software\MimoUpgrade-%d`, os.Getpid())
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, path)
	defer k.Close()
	exe := `C:\Program Files\Mimo.exe`
	for _, old := range []string{`"C:\other\Mimo.exe"`, `"` + exe + `"`} {
		if err := k.SetStringValue("Mimo", old); err != nil {
			t.Fatal(err)
		}
		on, err := runEntry(path, exe, nil)
		want := old
		if old == `"`+exe+`"` {
			want += " -background"
		}
		got, _, readErr := k.GetStringValue("Mimo")
		if err != nil || readErr != nil || got != want || on != (want != old) {
			t.Fatal(got, on, err, readErr)
		}
	}
}
