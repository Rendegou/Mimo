package monitor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Opt in so routine unit tests never inject CPU load on a user's desktop.
func TestKnownPeak(t *testing.T) {
	if os.Getenv("TM_PEAK") != "1" {
		t.Skip("set TM_PEAK=1 for the three-second process test")
	}
	if os.Getenv("TM_PEAK_CHILD") == "1" {
		time.Sleep(1250 * time.Millisecond)
		stop := time.Now().Add(3 * time.Second)
		var wg sync.WaitGroup
		for i := 0; i < min(8, runtime.NumCPU()); i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var x uint64 = 1
				for time.Now().Before(stop) {
					for range 4096 {
						x = x*1664525 + 1013904223
					}
				}
				runtime.KeepAlive(x)
			}()
		}
		wg.Wait()
		time.Sleep(1250 * time.Millisecond)
		return
	}
	var s Sampler
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestKnownPeak$")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "TM_PEAK_CHILD=1")
	done := make(chan error, 1)
	err := s.Run(ctx, func(f Frame, e error) {
		if e != nil {
			t.Fatal(e)
		}
		if f.Sequence == 1 {
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			go func() { done <- cmd.Wait() }()
		}
		if f.Sequence >= 8 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("run: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("load process: %v", err)
	}
	var best float64
	var hits int
	frames := s.Snapshot(0)
	for _, f := range frames {
		if f.Quality != 0 || f.Total == 0 {
			t.Fatal("invalid interval")
		}
		for _, p := range f.Top[:f.Count] {
			if p.PID == uint32(cmd.Process.Pid) {
				best = max(best, 100*float64(p.CPU)/float64(f.Total))
				hits++
			}
		}
	}
	if hits < 2 || best <= 0 {
		t.Fatalf("recorded %d peak intervals", hits)
	}
	t.Logf("%v after child exit: %d ranked intervals, peak %.2f%% of total CPU", frames[0].Source, hits, best)
}
