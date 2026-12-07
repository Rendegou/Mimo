package monitor

import core "github.com/Rendegou/Mimo/internal/monitor"

type Sampler = core.Sampler
type ResourceSampler = core.ResourceSampler
type NetworkRelay = core.NetworkRelay

func NewResourceSampler() *ResourceSampler        { return core.NewResourceSampler() }
func RequestNetworkRelay() (*NetworkRelay, error) { return core.RequestNetworkRelay() }
func RunNetworkHelper(arg string)                 { core.RunNetworkHelper(arg) }
