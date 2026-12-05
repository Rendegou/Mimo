// Command verifycoverage checks process membership independently of the sampler.
// Its stdin is "sequence unix_milliseconds pid,pid,..." and its stdout contains
// aggregate CSV rows only. It never writes PID lists or process names.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const header = "seq,unix_ms,status,before_gap_ms,after_gap_ms,before_count,after_count,sampled,stable,matched,missing,extra,outside_both"

var enumProcesses = syscall.NewLazyDLL("kernel32.dll").NewProc("K32EnumProcesses")

type pidSet map[uint32]bool

type snapshot struct {
	start, end int64
	pids       pidSet
}

type enumerator struct {
	buf  []uint32
	used uint32
}

func (e *enumerator) read(s *snapshot) error {
	for {
		capacity := uint32(len(e.buf) * 4)
		s.start = time.Now().UnixMilli()
		ok, _, err := enumProcesses.Call(uintptr(unsafe.Pointer(&e.buf[0])), uintptr(capacity), uintptr(unsafe.Pointer(&e.used)))
		s.end = time.Now().UnixMilli()
		if ok == 0 {
			return fmt.Errorf("K32EnumProcesses: %w", err)
		}
		if e.used == 0 || e.used%4 != 0 || e.used > capacity {
			return fmt.Errorf("invalid K32EnumProcesses result size %d", e.used)
		}
		// A completely filled buffer can indicate a truncated list.
		if e.used < capacity {
			break
		}
		if len(e.buf) >= 1<<20 {
			return fmt.Errorf("K32EnumProcesses capacity exceeded")
		}
		e.buf = make([]uint32, len(e.buf)*2)
	}
	if s.pids == nil {
		s.pids = make(pidSet, e.used/4)
	}
	clear(s.pids)
	for _, pid := range e.buf[:e.used/4] {
		if pid != 0 {
			s.pids[pid] = true
		}
	}
	return nil
}

func report(w io.Writer, line string, history []snapshot, after snapshot) error {
	fields := strings.Fields(line)
	if len(fields) < 2 || len(fields) > 3 {
		return fmt.Errorf("invalid coverage message")
	}
	seq, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid sequence")
	}
	at, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || at <= 0 {
		return fmt.Errorf("invalid timestamp")
	}
	sampled := make(pidSet)
	if len(fields) == 3 {
		for part := range strings.SplitSeq(fields[2], ",") {
			pid, err := strconv.ParseUint(part, 10, 32)
			if err != nil {
				return fmt.Errorf("invalid PID list for sequence %d", seq)
			}
			if pid != 0 {
				sampled[uint32(pid)] = true
			}
		}
	}
	var before snapshot
	for _, s := range history {
		if s.end < at && s.end > before.end {
			before = s
		}
	}
	lead, lag := at-before.end, after.start-at
	status := "ok"
	switch {
	case before.end == 0:
		status, lead = "no_before", -1
	case lag < 0 || before.start > before.end || after.start > after.end:
		status = "clock_jump"
	case lead > 2000 || lag > 1000:
		status = "stale"
	}
	var stable, matched, outside int
	for pid := range before.pids {
		if after.pids[pid] {
			stable++
			if sampled[pid] {
				matched++
			}
		}
	}
	for pid := range sampled {
		if !before.pids[pid] && !after.pids[pid] {
			outside++
		}
	}
	_, err = fmt.Fprintf(w, "%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
		seq, at, status, lead, lag, len(before.pids), len(after.pids), len(sampled),
		stable, matched, stable-matched, len(sampled)-matched, outside)
	return err
}

func run(r io.Reader, w io.Writer) error {
	reader := bufio.NewScanner(r)
	reader.Buffer(make([]byte, 65536), 16<<20)
	lines := make(chan string)
	go func() {
		defer close(lines)
		for reader.Scan() {
			lines <- reader.Text()
		}
	}()
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	proc := enumerator{buf: make([]uint32, 1024)}
	var history [5]snapshot
	if err := proc.read(&history[0]); err != nil {
		return err
	}
	next := 1
	if _, err := fmt.Fprintln(w, header); err != nil {
		return err
	}
	for {
		select {
		case <-timer.C:
			if err := proc.read(&history[next]); err != nil {
				return err
			}
			next = (next + 1) % len(history)
		case line, ok := <-lines:
			if !ok {
				return reader.Err()
			}
			var after snapshot
			if err := proc.read(&after); err != nil {
				return err
			}
			if err := report(w, line, history[:], after); err != nil {
				return err
			}
			history[next] = after
			next = (next + 1) % len(history)
		}
	}
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
