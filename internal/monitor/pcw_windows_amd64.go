package monitor

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// The PCW consumer ABI is private. Only enable the fast path on a tested
// Windows build, then check a live response against two NT snapshots.
var (
	pcwDLL     = syscall.NewLazyDLL("kernelbase.dll")
	pcwCreate  = pcwDLL.NewProc("PcwCreateQuery")
	pcwAdd     = pcwDLL.NewProc("PcwAddQueryItem")
	pcwCollect = pcwDLL.NewProc("PcwCollectData")
)

const pcwFields = 1<<perfCPU | 1<<perfThreads | 1<<perfStart | 1<<perfPID

type pcwSource struct {
	handle uintptr
	buf    []byte
	used   uint32
}

func pcwSupported() bool {
	var v [69]uint32
	// OSVERSIONINFOW contains five DWORDs and 128 UTF-16 code units.
	v[0] = uint32(unsafe.Sizeof(v))
	r, _, _ := syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&v)))
	return r == 0 && v[1] == 10 && v[3] == 26300
}

func (p *pcwSource) open() error {
	if !pcwSupported() {
		return errors.New("PCW consumer not validated for this Windows build")
	}
	for _, fn := range []*syscall.LazyProc{pcwCreate, pcwAdd, pcwCollect} {
		if err := fn.Find(); err != nil {
			return err
		}
	}
	r, _, _ := pcwCreate.Call(uintptr(unsafe.Pointer(&p.handle)), 0)
	if r != 0 {
		return fmt.Errorf("PcwCreateQuery: NTSTATUS %#x", uint32(r))
	}
	type unicodeString struct {
		length, maximum uint16
		data            *uint16
	}
	set, _ := syscall.UTF16FromString("Process V2")
	all := [2]uint16{'*', 0}
	name := unicodeString{uint16(2*len(set) - 2), uint16(2 * len(set)), &set[0]}
	wildcard := unicodeString{2, 4, &all[0]}
	var item uint32
	r, _, _ = pcwAdd.Call(uintptr(unsafe.Pointer(&item)), p.handle, 1, uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&wildcard)), 0xffffffff, pcwFields, 0)
	runtime.KeepAlive(set)
	runtime.KeepAlive(&all)
	if r != 0 {
		p.close()
		return fmt.Errorf("PcwAddQueryItem: NTSTATUS %#x", uint32(r))
	}
	p.buf = make([]byte, 96<<10)
	return nil
}
func (p *pcwSource) close() {
	if p.handle != 0 {
		syscall.CloseHandle(syscall.Handle(p.handle))
		p.handle = 0
	}
	p.buf = nil
}
func (p *pcwSource) capture() ([]byte, error) {
	for {
		p.used = 0
		r, _, _ := syscall.SyscallN(pcwCollect.Addr(), p.handle, uintptr(unsafe.Pointer(&p.buf[0])), uintptr(len(p.buf)), uintptr(unsafe.Pointer(&p.used)))
		switch uint32(r) {
		case 0:
			if p.used == 0 || int(p.used) > len(p.buf) {
				return nil, errors.New("invalid PCW byte count")
			}
			return p.buf[:p.used:p.used], nil
		case 0x80000005, statusBufferTooSmall:
			if len(p.buf) >= maxSnapshotSize {
				return nil, errors.New("PCW snapshot exceeds size limit")
			}
			p.buf = make([]byte, min(maxSnapshotSize, len(p.buf)*2))
		default:
			return nil, fmt.Errorf("PcwCollectData: NTSTATUS %#x", uint32(r))
		}
	}
}

// One query result, one item, and exactly four typed fields per process.
// Reject any ABI drift or incomplete record before publishing the frame.
func walkPCW(b []byte, visit func(uint32, uint64, uint64, []byte)) (uint32, error) {
	le := binary.LittleEndian
	if len(b) < 48 || int(le.Uint32(b)) != len(b) || le.Uint32(b[4:]) != 16 || le.Uint32(b[8:]) != 1 || int(le.Uint32(b[16:])) != len(b)-16 || le.Uint32(b[20:]) != 32 || le.Uint32(b[28:]) != 0 || le.Uint64(b[32:]) != pcwFields {
		return 0, errors.New("unexpected PCW result header")
	}
	count := int(le.Uint32(b[24:]))
	b = b[48:]
	var threads uint32
	for range count {
		if len(b) < 80 {
			return 0, errors.New("truncated PCW instance")
		}
		n := int(le.Uint32(b))
		id := le.Uint32(b[4:])
		head := int(le.Uint32(b[8:]))
		if n > len(b) || head < 16 || head%8 != 0 || head+64 != n || le.Uint32(b[12:]) != 4 {
			return 0, errors.New("invalid PCW record size")
		}
		data := b[head:n:n]
		for i, meta := range [...]uint32{8<<16 | perfCPU, 4<<16 | perfThreads, 8<<16 | perfStart, 4<<16 | perfPID} {
			if le.Uint32(data[i*16:]) != 16 || le.Uint32(data[i*16+4:]) != meta {
				return 0, errors.New("unexpected PCW field layout")
			}
		}
		pid := le.Uint32(data[56:])
		if pid != id {
			return 0, errors.New("PCW instance/PID mismatch")
		}
		if pid != 0 {
			start, cpu, nt := le.Uint64(data[40:]), le.Uint64(data[8:]), le.Uint32(data[24:])
			if start == 0 || pid == ^uint32(0) || nt > ^uint32(0)-threads {
				return 0, errors.New("invalid PCW process counters")
			}
			threads += nt
			visit(pid, start, cpu, perfBaseName(b[16:head:head], pid))
		}
		b = b[n:]
	}
	if count == 0 || len(b) != 0 {
		return 0, errors.New("invalid PCW instance count")
	}
	return threads, nil
}
