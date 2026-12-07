package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows/registry"
	"strings"
	"unicode/utf16"
)

func startup(exe string, change *bool) (bool, error) {
	return runEntry(`Software\Microsoft\Windows\CurrentVersion\Run`, exe, change)
}
func runEntry(path, exe string, change *bool) (bool, error) {
	legacy := `"` + exe + `"`
	command := legacy + " -background"
	var key registry.Key
	var err error
	if change != nil && *change {
		if len(utf16.Encode([]rune(command))) >= 260 {
			return false, fmt.Errorf("startup path too long")
		}
		key, _, err = registry.CreateKey(registry.CURRENT_USER, path, registry.QUERY_VALUE|registry.SET_VALUE)
	} else {
		flags := uint32(registry.QUERY_VALUE)
		if change != nil {
			flags |= registry.SET_VALUE
		}
		key, err = registry.OpenKey(registry.CURRENT_USER, path, flags)
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	const name = "Mimo"
	current, _, err := key.GetStringValue(name)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	old := strings.EqualFold(current, legacy)
	enabled := strings.EqualFold(current, command) || old
	if old && change == nil {
		// Upgrade only our exact executable, never create a new login item here.
		on := true
		return runEntry(path, exe, &on)
	}
	if change == nil || (!old && enabled == *change) {
		return enabled, nil
	}
	if *change {
		if current != "" && !old && !strings.HasSuffix(strings.ToLower(strings.TrimSuffix(current, " -background")), `\mimo.exe"`) {
			return false, fmt.Errorf("startup name occupied")
		}
		err = key.SetStringValue(name, command)
	} else {
		err = key.DeleteValue(name)
	}
	if err != nil {
		return false, err
	}
	stored, _, err := key.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return strings.EqualFold(stored, command), err
}
