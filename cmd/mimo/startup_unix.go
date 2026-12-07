//go:build linux || darwin

package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func startup(exe string, change *bool) (bool, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return false, err
	}
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false, err
		}
		dir = filepath.Join(home, "Library")
	}
	return loginFile(runtime.GOOS, dir, exe, change)
}
func loginFile(platform, dir, exe string, change *bool) (bool, error) {
	var file, content string
	if platform == "darwin" {
		file = filepath.Join(dir, "LaunchAgents", "io.github.rendegou.mimo.plist")
		var path bytes.Buffer
		if err := xml.EscapeText(&path, []byte(exe)); err != nil {
			return false, err
		}
		content = xml.Header + `<plist version="1.0"><dict><key>Label</key><string>io.github.rendegou.mimo</string><key>ProgramArguments</key><array><string>` + path.String() + `</string></array><key>RunAtLoad</key><true/></dict></plist>`
	} else {
		file = filepath.Join(dir, "autostart", "io.github.rendegou.mimo.desktop")
		if strings.ContainsAny(exe, "\r\n") {
			return false, os.ErrInvalid
		}
		escaped := strings.NewReplacer("\\", "\\\\\\\\", "\"", "\\\\\"", "$", "\\\\$", "`", "\\\\`", "%", "%%").Replace(exe)
		content = "[Desktop Entry]\nType=Application\nName=Mimo\nExec=\"" + escaped + "\"\n"
	}
	data, err := os.ReadFile(file)
	legacyContent := strings.Replace(content, "<string>io.github.rendegou.mimo</string>", "<string>io.github.rendegou.threadsmonitor</string>", 1)
	// Only migrate a login item generated for this exact executable.
	if errors.Is(err, os.ErrNotExist) {
		legacy := filepath.Join(filepath.Dir(file), "io.github.rendegou.threadsmonitor"+filepath.Ext(file))
		old, readErr := os.ReadFile(legacy)
		if readErr == nil && string(old) == legacyContent {
			if err = os.Rename(legacy, file); err != nil {
				return false, err
			}
			data = old
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if platform == "darwin" && string(data) == legacyContent {
		if change != nil && !*change {
			return false, os.Remove(file)
		}
		enable := true
		change = &enable
	}
	enabled := string(data) == content
	if change == nil || enabled == *change {
		return enabled, nil
	}
	if !*change {
		return false, os.Remove(file)
	}
	if err = os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".mimo-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(content)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	return err == nil, err
}
