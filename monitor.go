// Package monitor exposes Mimo's bounded history and monitoring data types.
// Platform collectors are kept in internal/monitor so existing callers can
// continue to import "threadsmonitor".
package monitor

import core "threadsmonitor/internal/monitor"

const (
	HistorySize          = core.HistorySize
	TopCount             = core.TopCount
	DashboardLimit       = core.DashboardLimit
	Baseline             = core.Baseline
	Gap                  = core.Gap
	SystemUnavailable    = core.SystemUnavailable
	ProcessesUnavailable = core.ProcessesUnavailable
	MissingName          = core.MissingName
	TruncatedName        = core.TruncatedName
	SourceNT             = core.SourceNT
	SourcePerf           = core.SourcePerf
	SourcePCW            = core.SourcePCW
)

type (
	Quality        = core.Quality
	Frame          = core.Frame
	Process        = core.Process
	Source         = core.Source
	ResourceSample = core.ResourceSample
	ProcessMetric  = core.ProcessMetric
	GPUReading     = core.GPUReading
	WorkingSet     = core.WorkingSet
	ThreadUsage    = core.ThreadUsage
	ThreadSnapshot = core.ThreadSnapshot
	ThreadDetail   = core.ThreadDetail
	WatchTarget    = core.WatchTarget
	WatchValue     = core.WatchValue
)
