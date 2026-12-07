package backend

import monitor "github.com/Rendegou/Mimo"

// Percent uses the whole machine as denominator. When Valid is false,
// render a gap or placeholder, even though Value has Go's zero value.
type Percent struct {
	Value float64
	Valid bool
}

type Process struct {
	PID                        uint32
	Created                    uint64 `json:",string"` // opaque token, compare within session and source
	Name                       string
	MissingName, TruncatedName bool
	CPUTimeNS                  int64
	CPU                        Percent
}

// Sample describes one interval ending at UnixMS. The host and ranking
// can recover on different ticks. An available ranking can have zero rows.
type Sample struct {
	Sequence                                               uint64
	UnixMS, ElapsedNS, IntervalNS                          int64
	Source                                                 string
	Host                                                   Percent
	RankingValid                                           bool
	Baseline, Gap, SystemUnavailable, ProcessesUnavailable bool
	Processes, Compared, New, Invalid, Threads, Skipped    uint32
	CaptureUS                                              uint32 // query and reduction wall time, not process CPU
	Top                                                    []Process
	TopTotal, Accounted, Unexplained                       Percent
}

// Status describes the sampler, independently of any selected historical sample.
type Status struct {
	Session        uint64
	Running        bool
	Source         string
	Sequence       uint64 // zero until the first interval
	StartupWarning string
	SampleWarning  string // applies only to Sequence and clears on recovery
	Failure        string // terminal failure, excluding cancellation
}

// ResourceFrame pairs an interval with the optional extended readings taken
// immediately after it. Coalesced ticks keep CPU history without backfilling.
type ResourceFrame struct {
	Sample
	Resources *monitor.ResourceSample
}
