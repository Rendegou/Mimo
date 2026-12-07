package monitor

import (
	"testing"
	"time"
	"unsafe"
)

func TestNetworkDirections(t *testing.T) {
	n := &networkTrace{byPID: map[uint32]traffic{}}
	id := uintptr(nextConsumer.Add(1))
	sessionsETW.Store(id, n)
	defer sessionsETW.Delete(id)
	data := [2]uint32{42, 1024}
	for _, event := range []uint16{10, 11, 26, 27, 42, 43, 58, 59, 12} {
		networkEvent(&traceEvent{ID: event, Provider: networkGUID, Time: 100, Context: id, Data: (*byte)(unsafe.Pointer(&data)), Length: 8})
	}
	if got := n.byPID[42]; got.rx != 4096 || got.tx != 4096 {
		t.Fatal(got)
	}
	d := processDetail{netValid: true, gpuValid: true, elapsed: 2, engines: map[uint32]float64{42: 34, 43: 22}, traffic: n.byPID}
	var v WatchValue
	d.watch(&v, 42, processReading{created: 90})
	d.watch(&v, 43, processReading{created: 90})
	if *v.GPUProcess != 34 || *v.Download != 2048 || *v.Upload != 2048 {
		t.Fatal(v)
	}
	var reused WatchValue
	d.watch(&reused, 42, processReading{created: 101})
	if reused.Download != nil {
		t.Fatal("attributed stale PID")
	}
}
func TestDetailLease(t *testing.T) {
	r := NewResourceSampler()
	defer r.Close()
	if r.detail.trace.session != 0 || r.detail.gpu.query != 0 {
		t.Fatal("detail collectors active at launch")
	}
	r.RequestDetail("GPUProcess")
	r.prepareDetail(time.Now())
	r.prepareDetail(time.Now().Add(detailTTL + time.Second))
	if r.detail.gpu.query != 0 || r.pdh.byPID != nil || r.detail.engines != nil {
		t.Fatal("GPU collector retained")
	}
}
