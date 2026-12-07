package monitor

// ResourceSample is independent of the CPU sampler. Nil readings indicate a
// missing counter, a failed query or an interval without a usable baseline.
const DashboardLimit = 15

// ProcessMetric is a bounded ranking of per-process counters.
type ProcessMetric struct {
	PID     uint32
	Created uint64 `json:",string"`
	Name    string
	Value   float64
}

type GPUReading struct {
	ID, Name string
	Percent  float64
	Top      []ProcessMetric
}
type ResourceSample struct {
	GPUs                                   []GPUReading    `json:",omitempty"`
	GPUBusiest                             *float64        `json:",omitempty"`
	GPUProcessTop, DownloadTop, UploadTop  []ProcessMetric `json:",omitempty"`
	GPUState, NetworkState                 string          `json:",omitempty"`
	ThreadCountTop, IOReadTop, IOWriteTop  []ProcessMetric
	ProcessTop                             []ThreadUsage
	CapturedMS                             int64
	CaptureUS                              int64
	MemoryTotal, MemoryUsed                *uint64
	MemoryTop                              []WorkingSet
	ThreadTop                              []ThreadUsage
	ReadBPS, WriteBPS, ReceiveBPS, SendBPS *float64
	GPUName                                string
	GPUPercent, TemperatureC, PowerW       *float64
	PackagePowerW, ThermalZoneC            *float64
}

type WorkingSet struct {
	PID     uint32
	Created uint64 `json:",string"`
	Name    string
	Bytes   uint64
}

type ThreadUsage struct {
	PID     uint32
	TID     uint64
	Created uint64 `json:",string"`
	Name    string
	CPU     float64
}

// ThreadSnapshot uses one process-name entry per PID. CPU time is the
// interval delta in Windows 100 ns units. A negative delta has no baseline.
type ThreadSnapshot struct {
	ProcessIO      map[uint32][2]float64 `json:"-"`
	CapturedMS     int64
	Total          uint64
	Names          map[uint32]string
	ProcessIDs     map[uint32]string
	ProcessDelta   map[uint32]int64
	ProcessThreads map[uint32]uint32 `json:"-"`
	ProcessBytes   map[uint32]uint64 `json:"-"`
	Rows           []ThreadDetail
}

type ThreadDetail struct {
	Created uint64 `json:",string"`
	PID     uint32
	TID     uint64
	Delta   int64
}

// WatchTarget pins process and thread instances by creation time. A name alone
// follows the application across restarts and includes newly spawned processes.
type WatchTarget struct {
	Name    string
	PID     uint32
	TID     uint64
	Created uint64 `json:",string"`
}
type WatchValue struct {
	GPUs                         map[string]float64 `json:",omitempty"`
	GPUProcess, Download, Upload *float64           `json:",omitempty"`
	ThreadCount                  *uint32
	IORead, IOWrite              *float64
	Bytes                        *uint64
	Count                        int
	CPU                          *float64
}

// A creation stamp is meaningful only within one source. A source change
// starts a new baseline even if an old PID still exists.
type Source uint8

const (
	SourceNT Source = iota
	SourcePerf
	SourcePCW
)

func (id Source) String() string {
	switch id {
	case SourcePerf:
		return "perflib-v2"
	case SourcePCW:
		return "pcw-v2"
	default:
		return "nt5"
	}
}
