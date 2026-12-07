package monitor

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

const (
	processInfoClass     = 5 // SystemProcessInformation, Windows amd64
	processHeaderSize    = 256
	threadInfoSize       = 80
	firstSnapshotSize    = 1 << 20
	maxSnapshotSize      = 8 << 20
	statusLengthMismatch = 0xc0000004
	statusBufferTooSmall = 0xc0000023
)

var (
	querySystemInfo     = syscall.NewLazyDLL("ntdll.dll").NewProc("NtQuerySystemInformation")
	timeKernel32        = syscall.NewLazyDLL("kernel32.dll")
	getSystemTimes      = timeKernel32.NewProc("GetSystemTimes")
	checkProcessorGroup = sync.OnceValue(func() error {
		count, _, _ := timeKernel32.NewProc("GetActiveProcessorGroupCount").Call()
		if count != 1 {
			return fmt.Errorf("GetSystemTimes requires one processor group for system-wide totals, got %d", count)
		}
		return nil
	})
)

// nativeSource owns a single reusable snapshot. The next capture invalidates
// all borrowed slices, including the absolute name pointers inside it.
type nativeSource struct {
	buf  []byte
	used uint32
}

func (s *nativeSource) capture() ([]byte, error) {
	if s.buf == nil {
		s.buf = make([]byte, firstSnapshotSize)
	}
	for {
		s.used = 0
		status, _, _ := syscall.SyscallN(querySystemInfo.Addr(), processInfoClass,
			uintptr(unsafe.Pointer(&s.buf[0])), uintptr(len(s.buf)), uintptr(unsafe.Pointer(&s.used)))
		switch uint32(status) {
		case 0:
			if s.used < processHeaderSize || int(s.used) > len(s.buf) {
				return nil, fmt.Errorf("bad NT snapshot length %d for capacity %d", s.used, len(s.buf))
			}
			return s.buf[:s.used:s.used], nil
		case statusLengthMismatch, statusBufferTooSmall:
			if s.used > maxSnapshotSize || len(s.buf) >= maxSnapshotSize {
				return nil, fmt.Errorf("NT snapshot exceeds %d bytes (requested %d)", maxSnapshotSize, s.used)
			}
			next := max(len(s.buf)*2, int(s.used)+int(s.used)/4)
			s.buf = make([]byte, min(next, maxSnapshotSize))
		default:
			return nil, fmt.Errorf("NtQuerySystemInformation(Process): NTSTATUS %#x", uint32(status))
		}
	}
}

// walkProcesses skips the thread array. Discard the entire partial result
// on a structural error. A malformed optional name only affects that row.
func walkProcesses(buf []byte, visit func(pid uint32, created, cpu uint64, name []byte)) (uint32, error) {
	return walkRecords(buf, func(pid uint32, created, cpu uint64, name, record []byte) {
		visit(pid, created, cpu, name)
	})
}

func walkRecords(buf []byte, visit func(pid uint32, created, cpu uint64, name, record []byte)) (uint32, error) {
	var threads uint32
	for len(buf) >= processHeaderSize {
		next := int(binary.LittleEndian.Uint32(buf))
		size := next
		if next == 0 {
			size = len(buf)
		} else if next%8 != 0 || next < processHeaderSize || next > len(buf)-processHeaderSize {
			return 0, fmt.Errorf("invalid NT process entry offset %d with %d bytes left", next, len(buf))
		}
		count := binary.LittleEndian.Uint32(buf[4:])
		endThreads := processHeaderSize + int(count)*threadInfoSize
		if endThreads > size {
			return 0, fmt.Errorf("NT process entry too short for %d threads", count)
		}
		threads += count
		id := binary.LittleEndian.Uint64(buf[80:])
		if id != 0 { // Idle is part of GetSystemTimes, never a ranking candidate.
			created := binary.LittleEndian.Uint64(buf[32:])
			user := binary.LittleEndian.Uint64(buf[40:])
			kernel := binary.LittleEndian.Uint64(buf[48:])
			if id > 0xffffffff || int64(created) < 0 || int64(user) < 0 || int64(kernel) < 0 {
				return 0, errors.New("invalid NT process ID or time")
			}
			visit(uint32(id), created, user+kernel, processNameBytes(buf[:size], endThreads), buf[:endThreads])
		}
		if next == 0 {
			return threads, nil
		}
		buf = buf[next:]
	}
	return 0, errors.New("truncated NT process header")
}

func processNameBytes(record []byte, lowerBound int) []byte {
	length := int(binary.LittleEndian.Uint16(record[56:]))
	maximum := int(binary.LittleEndian.Uint16(record[58:]))
	if length == 0 || length%2 != 0 || length > maximum || length > len(record) {
		return nil
	}
	// Subtraction in uintptr also rejects a pointer below the record by
	// wrapping it to a large offset. Never dereference a native pointer.
	address := uintptr(binary.LittleEndian.Uint64(record[64:]))
	offset := address - uintptr(unsafe.Pointer(&record[0]))
	if offset%2 != 0 || offset < uintptr(lowerBound) || offset > uintptr(len(record)-length) {
		return nil
	}
	end := int(offset) + length
	return record[offset:end:end]
}

func systemTimes() (idle, kernel, user uint64, err error) {
	if err = checkProcessorGroup(); err != nil {
		return
	}
	ok, _, callErr := syscall.SyscallN(getSystemTimes.Addr(), uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		err = fmt.Errorf("GetSystemTimes: %w", callErr)
	}
	return
}

func selfTimes() (created, cpu uint64, err error) {
	var start, exit, kernel, user syscall.Filetime
	err = syscall.GetProcessTimes(syscall.Handle(^uintptr(0)), &start, &exit, &kernel, &user)
	if err != nil {
		return 0, 0, fmt.Errorf("GetProcessTimes(self): %w", err)
	}
	return filetimeTicks(start), filetimeTicks(kernel) + filetimeTicks(user), nil
}

func filetimeTicks(t syscall.Filetime) uint64 {
	return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime)
}
