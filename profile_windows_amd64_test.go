package monitor

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"
	"unsafe"
)

// This diagnostic runs separately from acceptance. Every second just ONE
// source is measured cold. Later reads verify the two V2 providers against
// before/after NT counters. None of those reads are included in the timing.
type profilePoint struct{ qpc, cycles uint64 }
type profileSpan struct {
	ticks, cycles uint64
	times         []uint64
}

func (m *profileSpan) add(a, b profilePoint) {
	m.ticks += b.qpc - a.qpc
	m.cycles += b.cycles - a.cycles
	m.times = append(m.times, b.qpc-a.qpc)
}
func (m *profileSpan) print(label string, freq uint64) {
	slices.Sort(m.times)
	n := len(m.times)
	fmt.Printf("%s,%d,%.3f,%.3f,%.6f\n", label, n, 1e6*float64(m.ticks)/float64(freq)/float64(n), 1e6*float64(m.times[(95*n+99)/100-1])/float64(freq), float64(m.cycles)/1e6/float64(n))
}

func TestProfile(t *testing.T) {
	arg := os.Getenv("TM_PROFILE")
	if arg == "" {
		t.Skip("set TM_PROFILE to the desired seconds per source")
	}
	rounds, err := strconv.Atoi(arg)
	if err != nil || rounds < 1 || rounds > 600 {
		t.Fatal("TM_PROFILE must be in [1,600]")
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
	var freq uint64
	qpf.Call(uintptr(unsafe.Pointer(&freq)))
	threadCycles := timeKernel32.NewProc("QueryThreadCycleTime")
	var point profilePoint
	stamp := func() profilePoint {
		if ok, _, e := threadCycles.Call(affinityThread, uintptr(unsafe.Pointer(&point.cycles))); ok == 0 {
			t.Fatal(e)
		}
		qpc.Call(uintptr(unsafe.Pointer(&point.qpc)))
		return point
	}
	var nt processSource
	pcw := processSource{kind: SourcePCW}
	if err := pcw.pcw.open(); err != nil {
		t.Fatal(err)
	}
	defer pcw.close()
	perf := processSource{kind: SourcePerf}
	if err := perf.perf.open(); err != nil {
		t.Fatal(err)
	}
	defer perf.close()
	type probe struct {
		src                                                   *processSource
		capture                                               func() ([]byte, error)
		walk                                                  func([]byte, func(uint32, uint64, uint64, []byte)) (uint32, error)
		call, parse                                           profileSpan
		prev, current                                         map[uint32]baseline
		bytes, pids, threads                                  uint64
		stable, matched, within, nonzero, identities, changes uint64
	}
	probes := []probe{{src: &nt, capture: nt.native.capture, walk: walkProcesses}, {src: &pcw, capture: pcw.pcw.capture, walk: walkPCW}, {src: &perf, capture: perf.perf.capture, walk: walkPerf}}
	mustRows := func(s *processSource) map[uint32]baseline {
		rows, e := sourceRows(s)
		if e != nil {
			t.Fatal(e)
		}
		return rows
	}
	for i := range probes {
		p := &probes[i]
		p.prev = mustRows(p.src)
		p.current = make(map[uint32]baseline, 1024)
	}
	prevNT := mustRows(&nt)
	var empty, system profileSpan
	var h history
	_ = stamp()
	origin := time.Now()
	// All six permutations in each 18 s block. Rotate position in the
	// schedule so an API is not always the first or last of a triple.
	orders := [6][3]int{{0, 1, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}, {1, 0, 2}, {0, 2, 1}}
	for i := 0; i < rounds*3; i++ {
		selected := orders[(i/3)%6][i%3]
		p := &probes[selected]
		time.Sleep(time.Until(deadline(origin, uint64(i+1))))
		a := stamp()
		b := stamp()
		_, _, _, err := systemTimes()
		c := stamp()
		if err != nil {
			t.Fatal(err)
		}
		data, err := p.capture()
		d := stamp()
		if err != nil {
			t.Fatal(err)
		}
		clear(p.current)
		f := Frame{}
		f.Threads, err = p.walk(data, func(id uint32, birth, cpu uint64, name []byte) {
			f.Processes++
			p.current[id] = baseline{birth, cpu}
			f.compare(p.prev, id, birth, cpu, name)
		})
		if err != nil || int(f.Processes) != len(p.current) {
			t.Fatalf("parse failed: %v", err)
		}
		h.append(f)
		e := stamp()
		empty.add(a, b)
		system.add(b, c)
		p.call.add(c, d)
		p.parse.add(d, e)
		p.pids += uint64(f.Processes)
		p.threads += uint64(f.Threads)
		p.bytes += uint64(len(data))
		// Independent value validation after the cold measurements; same IDs
		// must be present with a monotone raw CPU value even for other users.
		before := mustRows(&nt)
		mid := [3]map[uint32]baseline{nil, mustRows(&pcw), mustRows(&perf)}
		after := mustRows(&nt)
		for j := 1; j <= 2; j++ {
			check := &probes[j]
			for pid, lo := range before {
				hi, ok := after[pid]
				if !ok || hi.created != lo.created {
					continue
				}
				check.stable++
				value, ok := mid[j][pid]
				if !ok {
					continue
				}
				check.matched++
				if value.cpu >= lo.cpu && value.cpu <= hi.cpu {
					check.within++
				}
				if value.cpu > 0 {
					check.nonzero++
				}
				// Only compare stamps if this was also the same NT process at
				// the previous endpoint and a prior V2 sample is available.
				if old, ok := prevNT[pid]; ok && old.created == lo.created {
					if prev, ok := check.prev[pid]; ok {
						check.identities++
						if prev.created != value.created {
							check.changes++
						}
					}
				}
			}
			check.prev = mid[j]
		}
		probes[0].prev = before
		prevNT = after
	}
	fmt.Println("phase,n,mean_us,p95_us,mean_million_cycles")
	empty.print("empty", freq)
	system.print("system", freq)
	for i := range probes {
		p := &probes[i]
		p.call.print(p.src.kind.String()+"-call", freq)
		p.parse.print(p.src.kind.String()+"-parse", freq)
		fmt.Printf("%s mean_bytes=%d mean_pids=%.2f mean_threads=%.2f\n", p.src.kind, p.bytes/uint64(rounds), float64(p.pids)/float64(rounds), float64(p.threads)/float64(rounds))
		if i > 0 {
			fmt.Printf("%s stable=%d matched=%d cpu_in_bounds=%d cpu_nonzero=%d identities=%d identity_changes=%d\n", p.src.kind, p.stable, p.matched, p.within, p.nonzero, p.identities, p.changes)
			if p.stable == 0 || p.stable != p.matched || p.matched != p.within || p.changes != 0 {
				t.Error("value verification failed")
			}
		}
	}
}
