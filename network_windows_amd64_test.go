package monitor

import (
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestTraceLayout(t *testing.T) {
	var e traceEvent
	var n networkTrace
	if unsafe.Offsetof(e.Length) != 86 || unsafe.Offsetof(e.Data) != 96 || unsafe.Offsetof(e.Context) != 104 || unsafe.Offsetof(n.log.Callback) != 432 || unsafe.Offsetof(n.props.Name) != 120 {
		t.Fatal("Incorrect ETW layout")
	}
}
func TestNetworkTrace(t *testing.T) {
	if testing.Short() {
		t.Skip("native ETW")
	}
	var n networkTrace
	if err := n.start(); err != nil {
		if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	defer n.stop()
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
	c, e := net.ListenUDP("udp4", addr)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	buf := make([]byte, 1024)
	c.SetDeadline(time.Now().Add(2 * time.Second))
	for i := 0; i < 8; i++ {
		if _, e = c.WriteToUDP(buf, c.LocalAddr().(*net.UDPAddr)); e != nil {
			t.Fatal(e)
		}
		if _, _, e = c.ReadFromUDP(buf); e != nil {
			t.Fatal(e)
		}
	}
	var totals traffic
	data := make(map[uint32]traffic)
	for i := 0; i < 16; i++ {
		time.Sleep(200 * time.Millisecond)
		if n.drain(data) {
			v := data[uint32(os.Getpid())]
			totals.tx += v.tx
			totals.rx += v.rx
		}
		if totals.tx >= 8192 && totals.rx >= 8192 {
			return
		}
	}
	t.Fatalf("no matching traffic %+v, pids=%d", totals, len(data))
}
