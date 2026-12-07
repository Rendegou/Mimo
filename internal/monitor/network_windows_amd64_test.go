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
	go func() { defer close(done); defer worker.Close(); serveTraffic(worker, &n, trafficLease) }()
	defer func() { relay.Close(); <-done }()
	data := make(map[uint32]traffic)
	if _, state, err := relay.drain(data); err != nil || state != "warming" {
		t.Fatalf("expected initial baseline: state=%q err=%v", state, err)
	}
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
	for i := 0; i < 16; i++ {
		time.Sleep(200 * time.Millisecond)
		valid, _, err := relay.drain(data)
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
	relay.Close()
	<-done
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("no matching traffic %+v, pids=%d, IDs=%v, lost=%d", totals, len(data), counts, n.lost)
}

type testRelayTrace struct {
	active                     bool
	stopped, starting, started chan struct{}
	startGate                  <-chan struct{}
}

func (n *testRelayTrace) running() bool { return n.active }
func (n *testRelayTrace) start() error {
	if n.startGate != nil {
		close(n.starting)
		<-n.startGate
	}
	n.active = true
	n.started <- struct{}{}
	return nil
}
func (n *testRelayTrace) stop() {
	if n.active {
		n.active = false
		n.stopped <- struct{}{}
	}
}
func (n *testRelayTrace) drain(dst map[uint32]traffic) bool {
	dst[23] = traffic{55, 11, 123456789012345678}
	return true
}

func awaitRelayEvent(t *testing.T, event <-chan struct{}, label string) {
	t.Helper()
	select {
	case <-event:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %s", label)
	}
}

func testTrafficConnection(t *testing.T, trace *testRelayTrace, lease time.Duration) (*NetworkRelay, <-chan struct{}) {
	t.Helper()
	a, b := net.Pipe()
	relay := &NetworkRelay{conn: a, decoder: json.NewDecoder(a)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer b.Close()
		serveTraffic(b, trace, lease)
	}()
	t.Cleanup(func() {
		relay.Close()
		awaitRelayEvent(t, done, "helper cleanup")
	})
	return relay, done
}

func TestNetworkRelayLifecycle(t *testing.T) {
	trace := &testRelayTrace{active: true, stopped: make(chan struct{}, 2), started: make(chan struct{}, 1)}
	relay, done := testTrafficConnection(t, trace, trafficLease)
	r := ResourceSampler{}
	if r.CanAuthorizeNetwork() {
		t.Fatal("unexpected authorization before demand")
	}
	r.RequestDetail("Upload")
	r.detail.netFailure = "denied"
	if !r.CanAuthorizeNetwork() {
		t.Fatal("expected explicit authorization to be available")
	}
	// Authorization can complete after the user has already hidden the page.
	r.prepareDetail(time.Now().Add(detailTTL + time.Second))
	if r.CanAuthorizeNetwork() || !r.AttachRelay(relay) || r.AttachRelay(relay) {
		t.Fatal("expected one relay attached after demand expired")
	}
	idle := time.Now().Add(detailTTL + time.Second)
	r.prepareDetail(idle)
	awaitRelayEvent(t, trace.stopped, "ETW pause")
	r.prepareDetail(idle.Add(time.Second))
	if r.detail.relay != relay || !relay.paused || !r.detail.lastNet.IsZero() || r.detail.traffic != nil {
		t.Fatal("idle relay or baseline was not retained and reset correctly")
	}
	r.RequestDetail("Download")
	now := time.Now()
	s := ResourceSample{}
	r.collectDetail(&s, now)
	if s.NetworkState != "warming" || r.CanAuthorizeNetwork() {
		t.Fatalf("resume state %q", s.NetworkState)
	}
	awaitRelayEvent(t, trace.started, "ETW restart on the same connection")
	s = ResourceSample{}
	r.collectDetail(&s, now.Add(time.Second))
	if s.NetworkState != "warming" || len(r.detail.traffic) != 0 {
		t.Fatal("resume published a partial traffic interval")
	}
	r.threadTotal = 1
	r.processes = map[uint32]processReading{23: {name: "example", created: 123456789012345678}}
	s = ResourceSample{}
	r.collectDetail(&s, now.Add(2*time.Second))
	if s.NetworkState != "ready" || len(s.DownloadTop) != 1 || s.DownloadTop[0].Value != 55 {
		t.Fatalf("next full interval: %+v", s)
	}
	r.Close()
	awaitRelayEvent(t, done, "EOF after application close")
	awaitRelayEvent(t, trace.stopped, "ETW stop after application close")
}

func TestRelayLeaseExpirationKeepsConnection(t *testing.T) {
	const lease = 150 * time.Millisecond
	trace := &testRelayTrace{active: true, stopped: make(chan struct{}, 2), started: make(chan struct{}, 1)}
	relay, done := testTrafficConnection(t, trace, lease)
	awaitRelayEvent(t, trace.stopped, "ETW stop after missing polls")
	select {
	case <-done:
		t.Fatal("helper exited while idle")
	case <-time.After(2 * lease):
	}
	if _, state, err := relay.drain(make(map[uint32]traffic)); err != nil || state != "warming" {
		t.Fatalf("idle helper did not resume: state=%q err=%v", state, err)
	}
	awaitRelayEvent(t, trace.started, "ETW restart after idle lease")
}

func TestRelayRespondsWhileETWStarts(t *testing.T) {
	gate := make(chan struct{})
	trace := &testRelayTrace{
		active: true, stopped: make(chan struct{}, 2), started: make(chan struct{}, 1),
		starting: make(chan struct{}), startGate: gate,
	}
	relay, _ := testTrafficConnection(t, trace, trafficLease)
	defer close(gate)
	if err := relay.pause(); err != nil {
		t.Fatal(err)
	}
	awaitRelayEvent(t, trace.stopped, "ETW pause")
	dst := make(map[uint32]traffic)
	for i := range 2 {
		if valid, state, err := relay.drain(dst); err != nil || valid || state != "warming" {
			t.Fatalf("ETW startup blocked collection request: valid=%t state=%q err=%v", valid, state, err)
		}
		if i == 0 {
			awaitRelayEvent(t, trace.starting, "blocked ETW startup")
		}
	}
}

func TestRelayDisconnectAllowsExplicitReauthorization(t *testing.T) {
	client, helper := net.Pipe()
	relay := &NetworkRelay{conn: client, decoder: json.NewDecoder(client)}
	defer relay.Close()
	r := ResourceSampler{}
	r.RequestDetail("Download")
	if !r.AttachRelay(relay) || r.CanAuthorizeNetwork() {
		t.Fatal("unexpected authorization state with an attached helper")
	}
	helper.Close()
	sample := ResourceSample{}
	r.collectDetail(&sample, time.Now())
	if r.detail.relay != nil || sample.NetworkState != "denied" || !r.CanAuthorizeNetwork() {
		t.Fatalf("disconnect did not restore the authorization prompt: %+v", sample)
	}
}
