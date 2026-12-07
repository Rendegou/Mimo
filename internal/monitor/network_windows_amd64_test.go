package monitor

import (
	"encoding/json"
	"io"
	"net"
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
	clientConn, worker := net.Pipe()
	relay := NetworkRelay{conn: clientConn, decoder: json.NewDecoder(clientConn)}
	done := make(chan struct{})
	go func() { defer close(done); defer worker.Close(); serveTraffic(worker, &n) }()
	defer func() { relay.Close(); <-done }()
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
		valid, err := relay.drain(data)
		if err != nil {
			t.Fatal(err)
		}
		if valid {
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
func TestNetworkRelayLifecycle(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	relay := &NetworkRelay{conn: a, decoder: json.NewDecoder(a)}
	defer relay.Close()
	r := ResourceSampler{}
	if r.AttachRelay(relay) {
		t.Fatal("unexpected attach")
	}
	r.RequestDetail("Upload")
	r.detail.netFailure = "denied"
	if !r.AttachRelay(relay) {
		t.Fatal("attach failed")
	}
	go func() {
		var tick [1]byte
		if _, err := io.ReadFull(b, tick[:]); err == nil && tick[0] == 1 {
			json.NewEncoder(b).Encode(trafficBatch{Valid: true, Rows: map[uint32][3]uint64{23: {55, 11, 123456789012345678}}})
		}
	}()
	dst := make(map[uint32]traffic)
	if ok, err := relay.drain(dst); !ok || err != nil || dst[23] != (traffic{55, 11, 123456789012345678}) {
		t.Fatal(dst, err)
	}
	r.prepareDetail(time.Now().Add(detailTTL + time.Second))
	if r.detail.relay != nil {
		t.Fatal("idle helper retained")
	}
	if _, err := relay.drain(dst); err == nil {
		t.Fatal("relay still connected")
	}
}
