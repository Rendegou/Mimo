package monitor

import core "threadsmonitor/internal/monitor"

type Sampler = core.Sampler
type ResourceSampler = core.ResourceSampler
type NetworkRelay = core.NetworkRelay

func NewResourceSampler() *ResourceSampler        { return core.NewResourceSampler() }
func RequestNetworkRelay() (*NetworkRelay, error) { return core.RequestNetworkRelay() }
func RunNetworkHelper(arg string)                 { core.RunNetworkHelper(arg) }
