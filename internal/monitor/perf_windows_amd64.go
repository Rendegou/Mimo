package monitor

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

var (
	perfLib   = syscall.NewLazyDLL("advapi32.dll")
	perfOpen  = perfLib.NewProc("PerfOpenQueryHandle")
	perfAdd   = perfLib.NewProc("PerfAddCounters")
	perfQuery = perfLib.NewProc("PerfQueryCounterData")
	perfClose = perfLib.NewProc("PerfCloseQueryHandle")
)

// PERF_COUNTER_IDENTIFIER, a NUL-terminated "*" and 8-byte padding.
type perfIdentifier struct {
	Set                                         syscall.GUID
	Status, Size, ID, Instance, Index, Reserved uint32
	Name                                        [4]uint16
}

type perfSource struct {
	handle uintptr
	buf    []byte
	used   uint32
}

func (p *perfSource) open() error {
	for _, api := range []*syscall.LazyProc{perfOpen, perfAdd, perfQuery, perfClose} {
		if err := api.Find(); err != nil {
			return err
		}
	}
	r, _, _ := perfOpen.Call(0, uintptr(unsafe.Pointer(&p.handle)))
	if r != 0 {
		return fmt.Errorf("PerfOpenQueryHandle: %w", syscall.Errno(r))
	}
	// One wildcard identifier yields one instance block. Three separate
	// identifiers can cause three full passes through the kernel provider.
	id := perfIdentifier{
		Set:  syscall.GUID{Data1: 0xaa6dff9b, Data2: 0x22d5, Data3: 0x4340, Data4: [8]byte{0x8c, 0x93, 0x77, 0xbd, 0xda, 0x9d, 0x5d, 0x93}},
		Size: uint32(unsafe.Sizeof(perfIdentifier{})), ID: ^uint32(0), Instance: ^uint32(0), Name: [4]uint16{'*'},
	}
	r, _, _ = perfAdd.Call(p.handle, uintptr(unsafe.Pointer(&id)), unsafe.Sizeof(id))
	if r != 0 || id.Status != 0 {
		p.close()
		return fmt.Errorf("Process V2 counter registration: call=%d item=%d", r, id.Status)
	}
	p.buf = make([]byte, 256<<10)
	return nil
}

func (p *perfSource) close() {
	if p.handle != 0 {
		perfClose.Call(p.handle)
		p.handle = 0
	}
	p.buf = nil
}

func (p *perfSource) capture() ([]byte, error) {
	for {
		p.used = 0
		r, _, _ := syscall.SyscallN(perfQuery.Addr(), p.handle, uintptr(unsafe.Pointer(&p.buf[0])), uintptr(len(p.buf)), uintptr(unsafe.Pointer(&p.used)))
		switch r {
		case 0:
			if p.used == 0 || int(p.used) > len(p.buf) {
				return nil, errors.New("invalid Process V2 byte count")
			}
			return p.buf[:p.used:p.used], nil
		case 8: // ERROR_NOT_ENOUGH_MEMORY is the documented size retry.
			if p.used > maxSnapshotSize || len(p.buf) >= maxSnapshotSize {
				return nil, errors.New("Process V2 snapshot exceeds size limit")
			}
			p.buf = make([]byte, min(maxSnapshotSize, max(len(p.buf)*2, int(p.used))))
		default:
			return nil, fmt.Errorf("PerfQueryCounterData: %w", syscall.Errno(r))
		}
	}
}
