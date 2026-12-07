//go:build linux || darwin

package main

import (
	"errors"
	"os"
	"syscall"

	"github.com/Rendegou/Mimo/backend"
)

func lookupProcess(pid uint32, created *uint64, readCommandLine bool) processDetails {
	start, err := backend.ProcessCreation(pid)
	if err != nil {
		return unixProcessFailure(pid, err)
	}
	if created != nil && *created != start {
		return processDetails{PID: pid, Status: processExited}
	}

	details := processDetails{PID: pid, Status: processRunning, Path: unixProcessPath(pid)}
	if readCommandLine {
		details.CommandLine, err = unixProcessCommandLine(pid)
		details.CommandLineDenied = errors.Is(err, os.ErrPermission)
	}
	current, err := backend.ProcessCreation(pid)
	if err != nil {
		return unixProcessFailure(pid, err)
	}
	if current != start {
		return processDetails{PID: pid, Status: processExited}
	}
	return details
}

func unixProcessFailure(pid uint32, err error) processDetails {
	status := processDenied
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		status = processExited
	}
	return processDetails{PID: pid, Status: status}
}
