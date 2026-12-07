package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"unsafe"

	monitor "github.com/Rendegou/Mimo"
)

var (
	kernel     = syscall.NewLazyDLL("kernel32.dll")
	getMemory  = kernel.NewProc("K32GetProcessMemoryInfo")
	getCycles  = kernel.NewProc("QueryProcessCycleTime")
	getHandles = kernel.NewProc("GetProcessHandleCount")
)

const self = ^uintptr(0)

// PROCESS_MEMORY_COUNTERS_EX2 on 64-bit Windows. PrivateUsage measures commit.
type memoryCounters struct {
	Size, Faults                                                          uint32
	PeakWorkingSet, WorkingSet                                            uintptr
	PeakPagedPool, PagedPool, PeakNonPagedPool, NonPagedPool              uintptr
	Pagefile, PeakPagefile, PrivateUsage, PrivateWorkingSet, SharedCommit uintptr
}

type measurement struct {
	file, coverage *os.File
	log            *bufio.Writer
	cmd            *exec.Cmd
	pipe           io.WriteCloser
	line           []byte
	ids            []uint32
	mem            memoryCounters
	cycles         uint64
	handles        uint32
}

func startMeasurement(dir, verifier string) (m *measurement, err error) {
	if err = os.Mkdir(dir, 0755); err != nil {
		return nil, err
	}
	state := &measurement{}
	defer func() {
		if err != nil {
			state.close()
		}
	}()
	state.file, err = os.Create(filepath.Join(dir, "samples.csv"))
	if err != nil {
		return nil, err
	}
	state.log = bufio.NewWriterSize(state.file, 16384)
	_, err = fmt.Fprintln(state.log, "seq,unix_ms,elapsed_ns,interval_ns,capture_us,quality,skipped,pids,compared,new,invalid,threads,top_count,system_ticks,busy_ticks,accounted_ticks,process_cpu_ticks,cycles,private_ws,private_commit,working_set,peak_working_set,handles,mask,kernel_ticks,user_ticks,source,system_us,process_us")
	if err != nil {
		return nil, err
	}
	if verifier != "" {
		state.coverage, err = os.Create(filepath.Join(dir, "coverage.csv"))
		if err != nil {
			return nil, err
		}
		cmd := exec.Command(verifier)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		cmd.Stdout = state.coverage
		cmd.Stderr = os.Stderr
		state.pipe, err = cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		if err = cmd.Start(); err != nil {
			return nil, err
		}
		state.cmd = cmd
	}
	return state, nil
}

func (m *measurement) close() error {
	var errs []error
	if m.pipe != nil {
		errs = append(errs, m.pipe.Close())
	}
	if m.cmd != nil {
		errs = append(errs, m.cmd.Wait())
	}
	if m.coverage != nil {
		errs = append(errs, m.coverage.Close())
	}
	if m.log != nil {
		errs = append(errs, m.log.Flush())
	}
	if m.file != nil {
		errs = append(errs, m.file.Close())
	}
	return errors.Join(errs...)
}

func (m *measurement) checkPIDs(s *monitor.Sampler, f monitor.Frame) error {
	b := strconv.AppendUint(m.line[:0], f.Sequence, 10)
	b = strconv.AppendInt(append(b, ' '), f.UnixMS, 10)
	sep := byte(' ')
	m.ids = s.AppendPIDs(m.ids[:0])
	for _, id := range m.ids {
		b = strconv.AppendUint(append(b, sep), uint64(id), 10)
		sep = ','
	}
	m.line = append(b, '\n')
	_, err := m.pipe.Write(m.line)
	return err
}

func (m *measurement) record(s *monitor.Sampler, f monitor.Frame) error {
	if m.pipe != nil && f.Sequence > 0 && f.Sequence%30 == 0 {
		if err := m.checkPIDs(s, f); err != nil {
			return err
		}
	}
	var start, exit, k, u syscall.Filetime
	if err := syscall.GetProcessTimes(syscall.Handle(self), &start, &exit, &k, &u); err != nil {
		return err
	}
	cpu := uint64(k.HighDateTime)<<32 + uint64(k.LowDateTime) + uint64(u.HighDateTime)<<32 + uint64(u.LowDateTime)
	m.mem.Size = uint32(unsafe.Sizeof(m.mem))
	if ok, _, e := syscall.SyscallN(getMemory.Addr(), self, uintptr(unsafe.Pointer(&m.mem)), uintptr(m.mem.Size)); ok == 0 {
		return fmt.Errorf("memory: %w", e)
	}
	if ok, _, e := syscall.SyscallN(getCycles.Addr(), self, uintptr(unsafe.Pointer(&m.cycles))); ok == 0 {
		return fmt.Errorf("cycles: %w", e)
	}
	if ok, _, e := syscall.SyscallN(getHandles.Addr(), self, uintptr(unsafe.Pointer(&m.handles))); ok == 0 {
		return fmt.Errorf("handles: %w", e)
	}
	fields := [...]uint64{f.Sequence, uint64(f.UnixMS), uint64(f.Elapsed), uint64(f.Interval), uint64(f.CaptureUS), uint64(f.Quality), uint64(f.Skipped), uint64(f.Processes), uint64(f.Compared), uint64(f.New), uint64(f.Invalid), uint64(f.Threads), uint64(f.Count), f.Total, f.Busy, f.Accounted, cpu, m.cycles, uint64(m.mem.PrivateWorkingSet), uint64(m.mem.PrivateUsage), uint64(m.mem.WorkingSet), uint64(m.mem.PeakWorkingSet), uint64(m.handles), s.AffinityMask()}
	b := m.line[:0]
	for i, n := range fields {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendUint(b, n, 10)
	}
	b = strconv.AppendUint(append(b, ','), uint64(k.HighDateTime)<<32|uint64(k.LowDateTime), 10)
	b = strconv.AppendUint(append(b, ','), uint64(u.HighDateTime)<<32|uint64(u.LowDateTime), 10)
	b = append(append(b, ','), f.Source.String()...)
	sysUS, procUS := s.LastQueryUS()
	b = strconv.AppendUint(append(b, ','), uint64(sysUS), 10)
	b = strconv.AppendUint(append(b, ','), uint64(procUS), 10)
	m.line = append(b, '\n')
	if _, err := m.log.Write(m.line); err != nil {
		return err
	}
	if f.Sequence%10 == 0 {
		return m.log.Flush()
	}
	return nil
}
