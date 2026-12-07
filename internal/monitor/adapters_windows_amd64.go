package monitor

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IDXGIFactory1::EnumAdapters1 and IDXGIAdapter1::GetDesc1. The LUID is
// shared with PDH; display order and localized device names are not IDs.
type dxgiObject struct{ vt *[13]uintptr }

func (o *dxgiObject) release() { syscall.SyscallN(o.vt[2], uintptr(unsafe.Pointer(o))) }
func adapterNames() map[string]string {
	names := map[string]string{}
	iid := windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var factory *dxgiObject
	create := windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	if create.Find() != nil {
		return names
	}
	if hr, _, _ := create.Call(uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&factory))); hr != 0 {
		return names
	}
	defer factory.release()
	for i := uintptr(0); i < 64; i++ {
		var a *dxgiObject
		if hr, _, _ := syscall.SyscallN(factory.vt[12], uintptr(unsafe.Pointer(factory)), i, uintptr(unsafe.Pointer(&a))); hr != 0 {
			break
		}
		var desc struct {
			Description      [128]uint16
			IDs              [4]uint32
			Memory           [3]uintptr
			Low, High, Flags uint32
		}
		hr, _, _ := syscall.SyscallN(a.vt[10], uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(&desc)))
		a.release()
		if hr == 0 && desc.Flags&3 == 0 {
			names[fmt.Sprintf("0x%08x_0x%08x", desc.High, desc.Low)] = windows.UTF16ToString(desc.Description[:])
		}
	}
	return names
}

type adapterCounter struct {
	name      string
	usage     float64
	processes map[uint32]float64
}

func (c *resourceCounters) recordEngine(engine string, pid uint32, usage, total float64) {
	id, _, ok := strings.Cut(engine, "_phys_")
	if !ok {
		return
	}
	id = strings.ToLower(id)
	a := c.adapters[id]
	if a == nil {
		name := c.names[id]
		if name == "" && len(c.names) > 0 {
			return
		}
		if name == "" {
			name = "GPU " + id
		}
		a = &adapterCounter{name: name, processes: make(map[uint32]float64)}
		c.adapters[id] = a
	}
	a.usage = max(a.usage, min(100, total))
	if pid > 0 && usage > 0 {
		a.processes[pid] = max(a.processes[pid], min(100, usage))
	}
}
