package monitor

import (
	"golang.org/x/sys/windows"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestLocalCost(t *testing.T) {
	if os.Getenv("MIMO_COST") == "" {
		t.Skip()
	}
	r := NewResourceSampler()
	defer r.Close()
	var m runtime.MemStats
	cpu := func() int64 {
		var a, b, k, u windows.Filetime
		windows.GetProcessTimes(windows.CurrentProcess(), &a, &b, &k, &u)
		return k.Nanoseconds() + u.Nanoseconds()
	}
	for _, key := range []string{"baseline", "continuous GPU", "Download"} {
		if key == "baseline" {
			r.pdh.close()
			r.pdh.open(false)
		} else if key == "continuous GPU" {
			r.pdh.close()
			r.pdh.open(true)
			r.detail.adapters = r.pdh.adapters
		}
		for i := -2; i < 0; i++ {
			r.RequestDetail(key)
			r.Capture()
			time.Sleep(time.Second)
		}
		runtime.ReadMemStats(&m)
		alloc := m.TotalAlloc
		start := cpu()
		var us int64
		for i := 0; i < 10; i++ {
			r.RequestDetail(key)
			s := r.Capture()
			us += s.CaptureUS
			if i == 9 {
				t.Logf("mode=%s %s %s cards=%d", key, s.GPUState, s.NetworkState, len(s.GPUs))
			}
			time.Sleep(time.Second)
		}
		runtime.ReadMemStats(&m)
		t.Logf("average wall %.2f ms CPU %.2f ms alloc %d B", float64(us)/10000, float64(cpu()-start)/1e7, (m.TotalAlloc-alloc)/10)
	}
}
