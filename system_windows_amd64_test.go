package monitor

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestProcessorTotals(t *testing.T) {
	if unsafe.Sizeof(processorTimes{}) != 48 {
		t.Fatal("bad x64 per-processor layout")
	}
	var src systemSource
	for i := 0; i < 32; i++ {
		a, k, u, e := systemTimes()
		if e != nil {
			t.Fatal(e)
		}
		val, err := src.read()
		if err != nil {
			t.Fatal(err)
		}
		b, l, v, e := systemTimes()
		if e != nil {
			t.Fatal(e)
		}
		if val.idle < a || val.idle > b || val.kernel < k || val.kernel > l || val.user < u || val.user > v {
			t.Fatalf("totals outside GetSystemTimes range at iteration %d: %v <= %v <= %v", i, counters{a, k, u}, val, counters{b, l, v})
		}
	}
	t.Logf("validated %d processors", src.count)
	if src.count < 1 {
		t.Skip("fast total query unavailable")
	}
	src.count = 1
	if n, _, _ := timeKernel32.NewProc("GetActiveProcessorCount").Call(0); n > 1 {
		cur, err := src.read()
		if err != nil || cur.idle == 0 || src.count != -1 {
			t.Fatalf("partial CPU sample was not rejected: %v count=%d, err=%v", cur, src.count, err)
		}
	}
}

func TestSteadyCaptureAllocations(t *testing.T) {
	if os.Getenv("TM_ALLOCS") == "" {
		t.Skip("opt-in live allocation check")
	}
	var s Sampler
	if err := s.source.selectBest(); err != nil {
		t.Log(err)
	}
	defer s.source.close()
	if _, err := s.initialize(); err != nil {
		t.Fatal(err)
	}
	var seq uint64
	alloc := testing.AllocsPerRun(100, func() {
		seq++
		_, err := s.collect(seq, 0)
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("source %v, heap allocs/collection %.2f", s.source.kind, alloc)
}

func TestSystemOrder(t *testing.T) {
	arg := os.Getenv("TM_ORDER")
	if arg == "" {
		t.Skip("set TM_ORDER to the number of 4-second blocks")
	}
	rounds, err := strconv.Atoi(arg)
	if err != nil || rounds < 1 || rounds > 120 {
		t.Fatal("invalid TM_ORDER")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mask, restore, err := preferPerformanceCores()
	if err != nil {
		t.Fatal(err)
	}
	defer restore()
	if mask != 0 {
		defer preferHighQoS()()
	}
	var p pcwSource
	if err := p.open(); err != nil {
		t.Fatal(err)
	}
	defer p.close()
	var src systemSource
	sys := func(native bool) {
		if native {
			if _, e := src.read(); e != nil {
				t.Fatal(e)
			}
		} else {
			if _, _, _, e := systemTimes(); e != nil {
				t.Fatal(e)
			}
		}
	}
	var freq, tick, cyc uint64
	qpf.Call(uintptr(unsafe.Pointer(&freq)))
	cp := timeKernel32.NewProc("QueryProcessCycleTime")
	cycles := func() uint64 {
		if ok, _, e := syscall.SyscallN(cp.Addr(), affinityProcess, uintptr(unsafe.Pointer(&cyc))); ok == 0 {
			t.Fatal(e)
		}
		return cyc
	}
	now := func() uint64 { syscall.SyscallN(qpc.Addr(), uintptr(unsafe.Pointer(&tick))); return tick }
	type spans struct {
		sys, query, parse, total, cycles uint64
		n                                int
	}
	var sums [4]spans
	for _, native := range []bool{true, false} {
		sys(native)
	}
	if _, e := p.capture(); e != nil {
		t.Fatal(e)
	}
	prev := cycles()
	origin := time.Now()
	for i := 0; i < 4*rounds; i++ {
		// Rotate the four paths across seconds and within each block.
		method := (i%4 + i/4) % 4
		native, first := method&1 != 0, method < 2
		time.Sleep(time.Until(deadline(origin, uint64(i+1))))
		a := now()
		if first {
			sys(native)
		}
		b := now()
		data, e := p.capture()
		if e != nil {
			t.Fatal(e)
		}
		c := now()
		if !first {
			sys(native)
		}
		d := now()
		var seen int
		_, e = walkPCW(data, func(uint32, uint64, uint64, []byte) { seen++ })
		if e != nil || seen == 0 {
			t.Fatal("invalid process sample")
		}
		end := now()
		cur := cycles()
		r := &sums[method]
		r.n++
		r.sys += b - a + d - c
		r.query += c - b
		r.parse += end - d
		r.total += end - a
		r.cycles += cur - prev
		prev = cur
	}
	fmt.Println("order,n,system_us,pcw_us,parse_us,combined_us,process_mcycles")
	for j, label := range []string{"GetSystemTimes-first", "NT8-first", "GetSystemTimes-last", "NT8-last"} {
		r := sums[j]
		us := func(x uint64) float64 { return 1e6 * float64(x) / float64(freq) / float64(r.n) }
		fmt.Printf("%s,%d,%.3f,%.3f,%.3f,%.3f,%.4f\n", label, r.n, us(r.sys), us(r.query), us(r.parse), us(r.total), float64(r.cycles)/float64(r.n)/1e6)
	}
}
