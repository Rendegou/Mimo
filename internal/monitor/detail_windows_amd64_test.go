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
	d := processDetail{netValid: true, gpuValid: true, elapsed: 2, adapters: map[string]*adapterCounter{"A": {processes: map[uint32]float64{42: 34, 43: 22}}}, traffic: n.byPID}
	var v WatchValue
	d.watch(&v, 42, processReading{created: 90})
	d.watch(&v, 43, processReading{created: 90})
	if v.GPUs["A"] != 34 || *v.Download != 2048 || *v.Upload != 2048 {
		t.Fatal(v)
	}
	var reused WatchValue
	d.watch(&reused, 42, processReading{created: 101})
	if reused.Download != nil {
		t.Fatal("attributed stale PID")
	}
}
func TestContinuousGPUAndIdleNetwork(t *testing.T) {
	r := NewResourceSampler()
	defer r.Close()
	if r.detail.trace.session != 0 {
		t.Fatal("network active at startup")
	}
	r.Capture()
	time.Sleep(time.Second)
	s := r.Capture()
	t.Logf("names=%v state=%s", r.pdh.names, s.GPUState)
	for _, a := range s.GPUs {
		t.Log(a.ID, a.Name, a.Percent, len(a.Top))
	}
	if s.GPUState == "ready" && len(s.GPUs) == 0 {
		t.Fatal("missing cards")
	}
}
func TestAdapterSeparation(t *testing.T) {
	c := resourceCounters{names: map[string]string{"a": "first", "b": "second"}, adapters: map[string]*adapterCounter{}}
	c.recordEngine("a_phys_0_eng_1", 23, 10, 40)
	c.recordEngine("a_phys_0_eng_2", 23, 20, 20)
	c.recordEngine("b_phys_0_eng_1", 23, 80, 80)
	c.recordEngine("software_phys_0_eng_1", 23, 99, 99)
	if len(c.adapters) != 2 {
		t.Fatal("unmatched software adapter")
	}
	if c.adapters["a"].usage != 40 || c.adapters["a"].processes[23] != 20 || c.adapters["b"].processes[23] != 80 {
		t.Fatal(c.adapters)
	}
}
