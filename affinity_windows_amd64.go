package monitor

import (
	"encoding/binary"
	"errors"
	"syscall"
	"unsafe"
)

var (
	affinityKernel    = syscall.NewLazyDLL("kernel32.dll")
	getThreadAffinity = affinityKernel.NewProc("GetThreadGroupAffinity")
	setThreadAffinity = affinityKernel.NewProc("SetThreadAffinityMask")
)

const (
	affinityProcess = ^uintptr(0) // GetCurrentProcess pseudo-handle
	affinityThread  = ^uintptr(1) // GetCurrentThread pseudo-handle
)

type groupAffinity struct {
	mask     uintptr
	group    uint16
	reserved [3]uint16
}

// HighQoS is only a hint for this sampling thread. Keep an explicit caller
// policy, and never override a setting we cannot read back and restore.
func preferHighQoS() func() {
	noop := func() {}
	get := affinityKernel.NewProc("GetThreadInformation")
	set := affinityKernel.NewProc("SetThreadInformation")
	if get.Find() != nil || set.Find() != nil {
		return noop
	}
	const throttling = 3
	old := [3]uint32{1, 0, 0}
	if ok, _, _ := get.Call(affinityThread, throttling, uintptr(unsafe.Pointer(&old)), unsafe.Sizeof(old)); ok == 0 || old[0] != 1 || old[1] != 0 {
		return noop
	}
	high := [3]uint32{1, 1, 0}
	if ok, _, _ := set.Call(affinityThread, throttling, uintptr(unsafe.Pointer(&high)), unsafe.Sizeof(high)); ok == 0 {
		return noop
	}
	return func() { set.Call(affinityThread, throttling, uintptr(unsafe.Pointer(&old)), unsafe.Sizeof(old)) }
}

// The caller keeps the goroutine locked to one OS thread until restore returns.
// A zero mask leaves scheduling to Windows.
func preferPerformanceCores() (mask uintptr, restore func(), err error) {
	noop := func() {}
	groups, _, _ := affinityKernel.NewProc("GetActiveProcessorGroupCount").Call()
	if groups != 1 {
		return 0, noop, nil
	}
	query := affinityKernel.NewProc("GetSystemCpuSetInformation")
	if err := query.Find(); err != nil {
		return 0, noop, err
	}
	// Preserve explicit soft CPU sets. A hard affinity could override them.
	for name, handle := range map[string]uintptr{
		"GetProcessDefaultCpuSets": affinityProcess,
		"GetThreadSelectedCpuSets": affinityThread,
	} {
		var count uint32
		proc := affinityKernel.NewProc(name)
		if err := proc.Find(); err != nil {
			return 0, noop, err
		}
		ok, _, err := proc.Call(handle, 0, 0, uintptr(unsafe.Pointer(&count)))
		if count != 0 {
			return 0, noop, nil
		}
		if ok == 0 {
			return 0, noop, err
		}
	}
	var processMask, systemMask uintptr
	ok, _, err := affinityKernel.NewProc("GetProcessAffinityMask").Call(affinityProcess,
		uintptr(unsafe.Pointer(&processMask)), uintptr(unsafe.Pointer(&systemMask)))
	if ok == 0 {
		return 0, noop, err
	}
	var current groupAffinity
	ok, _, err = getThreadAffinity.Call(affinityThread, uintptr(unsafe.Pointer(&current)))
	if ok == 0 {
		return 0, noop, err
	}
	if current.group != 0 {
		return 0, noop, nil
	}
	var needed uint32
	ok, _, err = query.Call(0, 0, uintptr(unsafe.Pointer(&needed)), affinityProcess, 0)
	if ok == 0 && err != syscall.ERROR_INSUFFICIENT_BUFFER {
		return 0, noop, err
	}
	if needed == 0 {
		return 0, noop, nil
	}
	buf := make([]byte, needed)
	ok, _, err = query.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&needed)), affinityProcess, 0)
	if ok == 0 {
		return 0, noop, err
	}
	if int(needed) > len(buf) {
		return 0, noop, errors.New("invalid CPU set buffer size")
	}
	mask, err = performanceMask(buf[:needed], processMask&current.mask)
	if err != nil || mask == 0 {
		return 0, noop, err
	}
	previous, _, err := setThreadAffinity.Call(affinityThread, mask)
	if previous == 0 {
		return 0, noop, err
	}
	return mask, func() { setThreadAffinity.Call(affinityThread, previous) }, nil
}

// SYSTEM_CPU_SET_INFORMATION entries are variable-length. Higher efficiency
// class numbers designate faster cores, irrespective of processor numbering.
func performanceMask(data []byte, allowed uintptr) (uintptr, error) {
	invalid := errors.New("malformed SYSTEM_CPU_SET_INFORMATION")
	var fastest uintptr
	var low, high byte = 255, 0
	for len(data) != 0 {
		if len(data) < 8 {
			return 0, invalid
		}
		size := binary.LittleEndian.Uint32(data)
		if size < 8 || int(size) > len(data) {
			return 0, invalid
		}
		entry := data[:size]
		data = data[size:]
		if binary.LittleEndian.Uint32(entry[4:]) != 0 { // CpuSetInformation
			continue
		}
		if size < 32 || entry[14] >= 64 {
			return 0, invalid
		}
		if binary.LittleEndian.Uint16(entry[12:]) != 0 {
			return 0, nil
		}
		class, flags := entry[18], entry[19]
		low = min(low, class)
		if class > high {
			high, fastest = class, 0
		}
		const allocated, toProcess = 2, 4
		if class == high && flags&(allocated|toProcess) != allocated {
			fastest |= uintptr(1) << entry[14]
		}
	}
	if low >= high {
		return 0, nil
	}
	return fastest & allowed, nil
}
