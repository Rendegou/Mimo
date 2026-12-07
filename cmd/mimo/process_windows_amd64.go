package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/Rendegou/Mimo/internal/monitor"
	"golang.org/x/sys/windows"
)

func lookupProcess(pid uint32, created *uint64, readCommandLine bool) processDetails {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return windowsProcessFailure(pid, err)
	}
	defer windows.CloseHandle(h)
	if err := checkWindowsProcess(h); err != nil {
		return windowsProcessFailure(pid, err)
	}

	var start, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &start, &exit, &kernel, &user); err != nil {
		return windowsProcessFailure(pid, err)
	}
	filetime := uint64(start.HighDateTime)<<32 | uint64(start.LowDateTime)
	if created != nil && *created != filetime && !monitor.MatchesCounterCreation(pid, *created) {
		return processDetails{PID: pid, Status: processExited}
	}

	details := processDetails{PID: pid, Status: processRunning, Path: processImagePath(h)}
	if readCommandLine {
		details.CommandLine, err = windowsCommandLine(h)
		details.CommandLineDenied = errors.Is(err, windows.STATUS_ACCESS_DENIED) ||
			errors.Is(err, windows.STATUS_PRIVILEGE_NOT_HELD)
	}
	if err := checkWindowsProcess(h); err != nil {
		return windowsProcessFailure(pid, err)
	}
	return details
}

func checkWindowsProcess(h windows.Handle) error {
	status, err := windows.WaitForSingleObject(h, 0)
	switch status {
	case uint32(windows.WAIT_TIMEOUT):
		return nil
	case windows.WAIT_OBJECT_0:
		return windows.STATUS_PROCESS_IS_TERMINATING
	default:
		return err
	}
}

func windowsProcessFailure(pid uint32, err error) processDetails {
	status := processDenied
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) ||
		errors.Is(err, windows.STATUS_PROCESS_IS_TERMINATING) {
		status = processExited
	}
	return processDetails{PID: pid, Status: status}
}

func windowsCommandLine(h windows.Handle) (string, error) {
	// The kernel copies a UNICODE_STRING and its contents into our buffer.
	type unicodeString struct {
		length, maximum uint16
		text            *uint16
	}
	const headerSize = unsafe.Sizeof(unicodeString{})
	var required uint32
	err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, nil, 0, &required)
	if !errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) && !errors.Is(err, windows.STATUS_BUFFER_TOO_SMALL) {
		return "", err
	}
	if uintptr(required) < headerSize || uintptr(required) > headerSize+1<<16 {
		return "", nil
	}
	buf := make([]byte, required)
	err = windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &required)
	if err != nil {
		return "", err
	}
	value := (*unicodeString)(unsafe.Pointer(&buf[0]))
	base, address := uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(value.text))
	size := uintptr(value.length)
	if size == 0 || size%2 != 0 || address%2 != 0 || address < base+headerSize ||
		address-base > uintptr(len(buf)) || size > uintptr(len(buf))-(address-base) {
		return "", nil
	}
	return windows.UTF16ToString(unsafe.Slice(value.text, size/2)), nil
}

func desktopRevealer() func(string) error {
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return nil
	}
	return func(path string) error {
		cmd := exec.Command(filepath.Join(dir, "explorer.exe"))
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		return nil
	}
}
