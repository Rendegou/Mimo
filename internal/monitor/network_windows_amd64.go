package monitor

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ETW ABI from evntrace.h and evntcons.h, Windows x64 only. Unused output
// structures are opaque. No TDH lookup or allocation per packet.
type traceProperties struct {
	Size                                                    uint32
	_                                                       [36]byte
	Clock, Flags                                            uint32
	BufferKB, MinBuffers, MaxBuffers, FileSize, Mode, Flush uint32
	_                                                       [4]uint32
	EventsLost                                              uint32
	_                                                       [2]uint32
	BuffersLost                                             uint32
	_                                                       uintptr
	FileOffset, NameOffset                                  uint32
	Name                                                    [1024]uint16
}
type traceLog struct {
	File, Name     *uint16
	_              [12]byte
	Mode           uint32
	_              [88 + 280]byte // EVENT_TRACE and TRACE_LOGFILE_HEADER
	BufferCallback uintptr
	_              [16]byte
	Callback       uintptr
	_              uintptr
	Context        uintptr
}
type traceEvent struct {
	_        [16]byte
	Time     uint64
	Provider windows.GUID
	ID       uint16
	Version  byte
	_        [43]byte
	Length   uint16
	_        uintptr
	Data     *byte
	Context  uintptr
}

var (
	advTrace     = windows.NewLazySystemDLL("advapi32.dll")
	startTrace   = advTrace.NewProc("StartTraceW")
	enableTrace  = advTrace.NewProc("EnableTraceEx2")
	controlTrace = advTrace.NewProc("ControlTraceW")
	openTrace    = advTrace.NewProc("OpenTraceW")
	processTrace = advTrace.NewProc("ProcessTrace")
	closeTrace   = advTrace.NewProc("CloseTrace")
	networkGUID  = windows.GUID{Data1: 0x7dd42a49, Data2: 0x5329, Data3: 0x4832, Data4: [8]byte{0x8d, 0xfd, 0x43, 0xd9, 0x79, 0x15, 0x3a, 0x88}}
	sessionsETW  sync.Map
	nextConsumer atomic.Uint64
	netCallback  = syscall.NewCallback(networkEvent)
)

type traffic struct{ rx, tx, first uint64 }
type networkTrace struct {
	session, consumer, processCode uintptr
	log                            traceLog
	props                          traceProperties
	done                           chan struct{}
	mu                             sync.Mutex
	byPID                          map[uint32]traffic
	lost                           uint32
}

func networkEvent(e *traceEvent) uintptr {
	if e.Provider != networkGUID || e.Version != 0 || e.Length < 8 || e.Data == nil {
		return 0
	}
	var send bool
	switch e.ID {
	case 10, 26, 42, 58:
		send = true
	case 11, 27, 43, 59:
	default:
		return 0
	}
	// The TCP/UDP v4/v6 send and receive templates all start with PID, size.
	pair := (*[2]uint32)(unsafe.Pointer(e.Data))
	pid, size := pair[0], uint64(pair[1])
	if pid == 0 || size == 0 {
		return 0
	}
	if v, ok := sessionsETW.Load(e.Context); ok {
		n := v.(*networkTrace)
		n.mu.Lock()
		t := n.byPID[pid]
		if t.first == 0 || e.Time < t.first {
			t.first = e.Time
		}
		if send {
			t.tx += size
		} else {
			t.rx += size
		}
		n.byPID[pid] = t
		n.mu.Unlock()
	}
	return 0
}

func (n *networkTrace) start() error {
	name, _ := windows.UTF16PtrFromString("Mimo-Network-" + strconv.Itoa(os.Getpid()))
	n.props = traceProperties{Size: uint32(unsafe.Sizeof(n.props)), Clock: 1, Flags: 0x20000, BufferKB: 32, MinBuffers: 3, MaxBuffers: 16, Mode: 0x10000100, Flush: 1, NameOffset: uint32(unsafe.Offsetof(n.props.Name))}
	var handle uintptr
	code, _, _ := startTrace.Call(uintptr(unsafe.Pointer(&handle)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&n.props)))
	if code != 0 {
		return fmt.Errorf("StartTrace: %w", syscall.Errno(code))
	}
	n.session = handle
	n.log = traceLog{Name: name, Mode: 0x10000100, Callback: netCallback, Context: uintptr(nextConsumer.Add(1))}
	consumer, _, err := openTrace.Call(uintptr(unsafe.Pointer(&n.log)))
	if consumer == ^uintptr(0) {
		n.stop()
		return fmt.Errorf("OpenTrace: %w", err)
	}
	n.consumer = consumer
	// IPv4 | IPv6. Request only this provider, without payload decoding or disk files.
	code, _, _ = enableTrace.Call(handle, uintptr(unsafe.Pointer(&networkGUID)), 1, 5, 0x30, 0, 1000, 0)
	if code != 0 {
		n.stop()
		return fmt.Errorf("EnableTraceEx2: %w", syscall.Errno(code))
	}
	n.byPID = make(map[uint32]traffic)
	n.lost = 0
	sessionsETW.Store(n.log.Context, n)
	n.done = make(chan struct{})
	go func() {
		defer close(n.done)
		n.processCode, _, _ = processTrace.Call(uintptr(unsafe.Pointer(&consumer)), 1, 0, 0)
	}()
	return nil
}
func (n *networkTrace) stop() {
	if n.session == 0 {
		return
	}
	controlTrace.Call(n.session, 0, uintptr(unsafe.Pointer(&n.props)), 1)
	if n.consumer != 0 {
		closeTrace.Call(n.consumer)
	}
	if n.done != nil {
		<-n.done
	}
	sessionsETW.Delete(n.log.Context)
	n.done = nil
	n.session = 0
	n.consumer = 0
	n.byPID = nil
}

func (n *networkTrace) running() bool {
	if n.session == 0 {
		return false
	}
	select {
	case <-n.done:
		return false
	default:
		return true
	}
}
func (n *networkTrace) drain(dst map[uint32]traffic) bool {
	select {
	case <-n.done:
		return false
	default:
	}
	code, _, _ := controlTrace.Call(n.session, 0, uintptr(unsafe.Pointer(&n.props)), 0)
	lost := n.props.EventsLost + n.props.BuffersLost
	ok := code == 0 && lost == n.lost
	n.lost = lost
	n.mu.Lock()
	clear(dst)
	for pid, v := range n.byPID {
		dst[pid] = v
	}
	clear(n.byPID)
	n.mu.Unlock()
	return ok
}
