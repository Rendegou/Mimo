package monitor

import (
	"bytes"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	pdh          = syscall.NewLazyDLL("pdh.dll")
	openQuery    = pdh.NewProc("PdhOpenQueryW")
	addCounter   = pdh.NewProc("PdhAddEnglishCounterW")
	collectQuery = pdh.NewProc("PdhCollectQueryData")
	getValues    = pdh.NewProc("PdhGetFormattedCounterArrayW")
	closeQuery   = pdh.NewProc("PdhCloseQuery")
)

type resourceCounters struct {
	byPID   map[uint32]float64
	query   uintptr
	handles [7]uintptr
	buffer  []byte
	ready   bool
}

func (c *resourceCounters) open(includeGPU bool) {
	if code, _, _ := openQuery.Call(0, 0, uintptr(unsafe.Pointer(&c.query))); code != 0 {
		return
	}
	paths := []string{
		`\PhysicalDisk(_Total)\Disk Read Bytes/sec`,
		`\PhysicalDisk(_Total)\Disk Write Bytes/sec`,
		`\Network Interface(*)\Bytes Received/sec`,
		`\Network Interface(*)\Bytes Sent/sec`,
		`\Energy Meter(RAPL_Package0_PKG)\Power`,
		`\Thermal Zone Information(*)\High Precision Temperature`,
	}
	if includeGPU {
		paths = append(paths, `\GPU Engine(*)\Utilization Percentage`)
	}
	for i, path := range paths {
		name, _ := syscall.UTF16PtrFromString(path)
		addCounter.Call(c.query, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&c.handles[i])))
	}
	c.buffer = make([]byte, 4096)
}

func (c *resourceCounters) openGPU() {
	if code, _, _ := openQuery.Call(0, 0, uintptr(unsafe.Pointer(&c.query))); code != 0 {
		return
	}
	path, _ := syscall.UTF16PtrFromString(`\GPU Engine(*)\Utilization Percentage`)
	addCounter.Call(c.query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&c.handles[6])))
	c.buffer = make([]byte, 64<<10)
}
func (c *resourceCounters) close() {
	if c.query != 0 {
		closeQuery.Call(c.query)
		*c = resourceCounters{}
	}
}

type counterValue struct {
	Name   uintptr
	Status uint32
	Value  float64
}

// GPU counters are per process and engine. Sum users of each engine, then
// select the busiest engine instead of adding independent hardware engines.
func (c *resourceCounters) value(index int) *float64 {
	handle := c.handles[index]
	gpu := index == 6
	if handle == 0 {
		return nil
	}
	var count uint32
	for attempt := 0; attempt < 3; attempt++ {
		size := uint32(len(c.buffer))
		code, _, _ := getValues.Call(handle, 0x200, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&c.buffer[0])))
		if uint32(code) == 0x800007d2 && size > uint32(len(c.buffer)) && size < 16<<20 {
			c.buffer = make([]byte, size)
			continue
		}
		if code != 0 || int(count) > len(c.buffer)/int(unsafe.Sizeof(counterValue{})) {
			return nil
		}
		items := unsafe.Slice((*counterValue)(unsafe.Pointer(&c.buffer[0])), int(count))
		var result float64
		valid := false
		var engines map[string]float64
		if gpu {
			engines = make(map[string]float64)
		}
		for _, item := range items {
			if item.Status > 1 || item.Value < 0 {
				continue
			}
			if gpu {
				// Idle engines dominate on multi-adapter systems. Avoid decoding them.
				if item.Value == 0 {
					valid = true
					continue
				}
				off := item.Name - uintptr(unsafe.Pointer(&c.buffer[0]))
				if off >= uintptr(len(c.buffer)) || off%2 != 0 {
					continue
				}
				name := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&c.buffer[off])), (len(c.buffer)-int(off))/2))
				prefix, engine, ok := strings.Cut(name, "_luid_")
				if !ok {
					continue
				}
				if c.byPID != nil && strings.HasPrefix(prefix, "pid_") {
					if id, err := strconv.ParseUint(prefix[4:], 10, 32); err == nil {
						pid := uint32(id)
						c.byPID[pid] = min(100, max(c.byPID[pid], item.Value))
					}
				}
				engines[engine] += item.Value
				result = min(100, max(result, engines[engine]))
			} else if index == 5 {
				// ACPI exposes multiple zones in tenths of a kelvin.
				if item.Value < 2000 || item.Value > 4500 {
					continue
				}
				result = max(result, item.Value)
			} else {
				result += item.Value
			}
			valid = true
		}
		if valid {
			return reading(result)
		}
		break
	}
	return nil
}

func (c *resourceCounters) read(s *ResourceSample) {
	if c.query == 0 {
		return
	}
	code, _, _ := collectQuery.Call(c.query)
	ready := c.ready
	c.ready = code == 0
	if !ready || !c.ready {
		return
	}
	s.ReadBPS = c.value(0)
	s.WriteBPS = c.value(1)
	s.ReceiveBPS = c.value(2)
	s.SendBPS = c.value(3)
	if mw := c.value(4); mw != nil {
		s.PackagePowerW = reading(*mw / 1000)
	}
	if zone := c.value(5); zone != nil {
		celsius := *zone/10 - 273.15
		s.ThermalZoneC = &celsius
	}
	if c.handles[6] != 0 {
		s.GPUName = "Windows GPU Engine"
		s.GPUPercent = c.value(6)
	}
}

type gpuSensor struct {
	lib    *syscall.DLL
	device uintptr
	name   string
}

//go:uintptrescapes
func (g *gpuSensor) call(name string, args ...uintptr) bool {
	fn, err := g.lib.FindProc(name)
	if err != nil {
		return false
	}
	code, _, _ := fn.Call(args...)
	return code == 0
}

func (g *gpuSensor) open() {
	var path [260]uint16
	n, _, _ := timeKernel32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	if n == 0 || n >= uintptr(len(path)) {
		return
	}
	lib, err := syscall.LoadDLL(syscall.UTF16ToString(path[:]) + `\nvml.dll`)
	if err != nil {
		return
	}
	g.lib = lib
	if !g.call("nvmlInit_v2") {
		lib.Release()
		g.lib = nil
		return
	}
	if !g.call("nvmlDeviceGetHandleByIndex_v2", 0, uintptr(unsafe.Pointer(&g.device))) {
		g.close()
		return
	}
	var name [128]byte
	g.name = "NVIDIA GPU"
	if g.call("nvmlDeviceGetName", g.device, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name))) {
		g.name = string(bytes.TrimRight(name[:], "\x00"))
	}
}

func (g *gpuSensor) close() {
	if g.lib != nil {
		g.call("nvmlShutdown")
		g.lib.Release()
		*g = gpuSensor{}
	}
}

func (g *gpuSensor) read(s *ResourceSample) {
	if g.device == 0 {
		return
	}
	s.GPUName = g.name
	var util [2]uint32
	var temp, power uint32
	if g.call("nvmlDeviceGetUtilizationRates", g.device, uintptr(unsafe.Pointer(&util[0]))) && util[0] <= 100 {
		s.GPUPercent = reading(float64(util[0]))
	}
	if g.call("nvmlDeviceGetTemperature", g.device, 0, uintptr(unsafe.Pointer(&temp))) {
		s.TemperatureC = reading(float64(temp))
	}
	if g.call("nvmlDeviceGetPowerUsage", g.device, uintptr(unsafe.Pointer(&power))) {
		s.PowerW = reading(float64(power) / 1000)
	}
	runtime.KeepAlive(g)
}
