package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsProcessLookup(t *testing.T) {
	wantPath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const marker = "mimo process detail argument"
	child := exec.Command(wantPath, "-test.run=^TestWindowsProcessChild$", "--", marker)
	child.Env = append(os.Environ(), "MIMO_PROCESS_TEST_CHILD=1")
	input, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		input.Close()
		child.Wait()
	}()
	pid := uint32(child.Process.Pid)
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	var start, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &start, &exit, &kernel, &user); err != nil {
		t.Fatal(err)
	}
	created := uint64(start.HighDateTime)<<32 | uint64(start.LowDateTime)
	got := lookupProcess(pid, &created, true)
	if got.Status != processRunning || !strings.EqualFold(filepath.Clean(got.Path), filepath.Clean(wantPath)) ||
		got.CommandLineDenied || !strings.Contains(got.CommandLine, marker) {
		t.Fatalf("child lookup: %+v", got)
	}
	wrong := created - 1
	stale := lookupProcess(pid, &wrong, true)
	input.Close()
	if status, err := windows.WaitForSingleObject(h, 5000); err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatalf("child did not exit: %d, %v", status, err)
	}
	for _, got := range []processDetails{stale, lookupProcess(pid, &created, true), lookupProcess(^uint32(0), nil, true)} {
		if got.Status != processExited || got.Path != "" || got.CommandLine != "" {
			t.Fatalf("stale or missing process: %+v", got)
		}
	}
}

func TestWindowsProcessChild(t *testing.T) {
	if os.Getenv("MIMO_PROCESS_TEST_CHILD") != "1" {
		return
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
}
