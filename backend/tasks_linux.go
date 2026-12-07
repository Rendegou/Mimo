package backend

import (
	"github.com/shirou/gopsutil/v4/cpu"
	"os"
	"strconv"
	"strings"
)

func stat(data string) (task, bool) {
	a, b := strings.IndexByte(data, '('), strings.LastIndexByte(data, ')')
	if a < 0 || b <= a {
		return task{}, false
	}
	fields := strings.Fields(data[b+1:])
	if len(fields) < 22 {
		return task{}, false
	}
	u, e1 := strconv.ParseUint(fields[11], 10, 64)
	k, e2 := strconv.ParseUint(fields[12], 10, 64)
	start, e3 := strconv.ParseUint(fields[19], 10, 64)
	rss, e4 := strconv.ParseUint(fields[21], 10, 64)
	return task{name: data[a+1 : b], created: start, ticks: uint64(float64(u+k) * 1e7 / cpu.ClocksPerSec), rss: rss * uint64(os.Getpagesize())}, e1 == nil && e2 == nil && e3 == nil && e4 == nil
}

func tasks() []task {
	var rows []task
	procs, _ := os.ReadDir("/proc")
	for _, p := range procs {
		pid, err := strconv.ParseUint(p.Name(), 10, 32)
		if err != nil {
			continue
		}
		base := "/proc/" + p.Name()
		data, _ := os.ReadFile(base + "/stat")
		proc, ok := stat(string(data))
		if !ok {
			continue
		}
		proc.pid = uint32(pid)
		if data, err := os.ReadFile(base + "/io"); err == nil {
			proc.io = parseIO(string(data))
		}
		rows = append(rows, proc)
		threads, _ := os.ReadDir(base + "/task")
		for _, t := range threads {
			tid, err := strconv.ParseUint(t.Name(), 10, 64)
			if err != nil {
				continue
			}
			data, _ = os.ReadFile(base + "/task/" + t.Name() + "/stat")
			th, ok := stat(string(data))
			if !ok {
				continue
			}
			th.pid, th.tid, th.name = proc.pid, tid, proc.name
			rows = append(rows, th)
		}
	}
	return rows
}

func physical(name string) bool {
	if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") {
		return false
	}
	_, err := os.Stat("/sys/block/" + name + "/device")
	return err == nil
}
func parseIO(data string) *[2]uint64 {
	var out [2]uint64
	for i, label := range []string{"read_bytes: ", "write_bytes: "} {
		_, tail, ok := strings.Cut("\n"+data, "\n"+label)
		if !ok {
			return nil
		}
		raw, _, _ := strings.Cut(tail, "\n")
		value, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return nil
		}
		out[i] = value
	}
	return &out
}
