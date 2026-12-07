package main

import (
	"os/exec"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

func unixProcessPath(pid uint32) string {
	p := process.Process{Pid: int32(pid)}
	path, _ := p.Exe()
	return path
}

func unixProcessCommandLine(pid uint32) (string, error) {
	data, err := exec.Command("/bin/ps", "-ww", "-p", strconv.FormatUint(uint64(pid), 10), "-o", "command=").Output()
	return strings.TrimSuffix(string(data), "\n"), err
}

func desktopRevealer() func(string) error {
	return func(path string) error { return exec.Command("/usr/bin/open", "-R", path).Run() }
}
