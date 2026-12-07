package monitor

import (
	"io"
	"net/http"
	"os"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestTraceLayout(t *testing.T) {
	var e traceEvent
	var n networkTrace
	if unsafe.Offsetof(e.Length) != 86 || unsafe.Offsetof(e.Data) != 96 || unsafe.Offsetof(e.Context) != 104 || unsafe.Offsetof(n.log.Callback) != 424 || unsafe.Offsetof(n.log.Context) != 440 || unsafe.Offsetof(n.props.Name) != 120 {
		t.Fatal("Incorrect ETW layout")
	}
}
func TestNetworkTrace(t *testing.T) {
	if testing.Short() || os.Getenv("MIMO_NETWORK_TEST") == "" {
		t.Skip("native ETW")
	}
	var n networkTrace
	original := netCallback
	var mu sync.Mutex
	counts := map[uint16]int{}
	netCallback = syscall.NewCallback(func(e *traceEvent) uintptr {
		mu.Lock()
		counts[e.ID]++
		mu.Unlock()
		return networkEvent(e)
	})
	defer func() { netCallback = original }()
	if err := n.start(); err != nil {
		t.Fatal(err)
	}
	defer n.stop()
	// A real external connection is required: Windows can short-circuit loopback.
	client := http.Client{Timeout: 12 * time.Second}
	time.Sleep(400 * time.Millisecond)
	resp, err := client.Get("https://github.com/robots.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	var totals traffic
	data := make(map[uint32]traffic)
	for i := 0; i < 16; i++ {
		time.Sleep(200 * time.Millisecond)
		select {
		case <-n.done:
			t.Fatalf("ProcessTrace stopped with code %d", n.processCode)
		default:
		}
		if n.drain(data) {
			v := data[uint32(os.Getpid())]
			totals.tx += v.tx
			totals.rx += v.rx
		}
		if totals.tx > 0 && totals.rx > 0 {
			t.Logf("matched PID %d: sent %d B, received %d B", os.Getpid(), totals.tx, totals.rx)
			return
		}
	}
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("no matching traffic %+v, pids=%d, IDs=%v, lost=%d", totals, len(data), counts, n.lost)
}
