package monitor

import (
	"syscall"
	"unsafe"
)

// On x64 each SYSTEM_PROCESSOR_PERFORMANCE_INFORMATION occupies 48 bytes.
// The three counters include the same idle time in KernelTime as GetSystemTimes.
type processorTimes struct {
	idle, kernel, user uint64
	reserved           [3]uint64
}

type systemSource struct {
	rows  [64]processorTimes
	used  uint32
	count int
}

func (s *systemSource) read() (counters, error) {
	if s.count == 0 {
		if err := checkProcessorGroup(); err != nil {
			return counters{}, err
		}
		n, _, _ := timeKernel32.NewProc("GetActiveProcessorCount").Call(0)
		if n == 0 || n > uintptr(len(s.rows)) {
			s.count = -1
		} else {
			s.count = int(n)
		}
	}
	if s.count > 0 {
		const processorPerformance = 8
		// NT may return success and a prefix when given too little space.
		// Supply a whole processor group even when fewer CPUs are active.
		expected := uintptr(s.count) * unsafe.Sizeof(s.rows[0])
		s.used = 0
		status, _, _ := syscall.SyscallN(querySystemInfo.Addr(), processorPerformance,
			uintptr(unsafe.Pointer(&s.rows[0])), unsafe.Sizeof(s.rows), uintptr(unsafe.Pointer(&s.used)))
		if status == 0 && uintptr(s.used) == expected {
			var now counters
			for i := 0; i < s.count; i++ {
				row := &s.rows[i]
				now.idle += row.idle
				now.kernel += row.kernel
				now.user += row.user
			}
			return now, nil
		}
		// A topology or ABI change must never result in a partial denominator.
		s.count = -1
	}
	i, k, u, e := systemTimes()
	return counters{i, k, u}, e
}
