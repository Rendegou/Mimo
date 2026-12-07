package main

import (
	monitor "github.com/Rendegou/Mimo"
	"github.com/Rendegou/Mimo/backend"
	"testing"
)

func TestDeckReadingsAndGaps(t *testing.T) {
	if cards := makeCards(nil); len(cards) != 6 || cards[0].primary != "—" {
		t.Fatal("missing startup placeholders")
	}
	read, write, zero := 2048.0, 1024.0, 0.0
	frames := []backend.ResourceFrame{
		{Resources: &monitor.ResourceSample{ReadBPS: &read, WriteBPS: &write}},
		{},
		{Sample: backend.Sample{Host: backend.Percent{Value: 21.5, Valid: true}},
			Resources: &monitor.ResourceSample{ReadBPS: &zero, WriteBPS: &write, GPUPercent: &zero}},
	}
	cards := makeCards(frames)
	if cards[0].primary != "21.5%" || cards[3].primary != "0.0%" || cards[2].primary != "—" {
		t.Fatal("invalid or missing readings")
	}
	if cards[4].details[1][1] != "2.0 KiB/s" || cards[4].values[1] != -1 || cards[4].values[2] != 1024 {
		t.Fatal("disk peak or sampling gap lost")
	}
}
func TestDeckUsesSelectedAdapter(t *testing.T) {
	temp, power, nv := 50., 1.9, 0.
	sample := func(i, n float64) *monitor.ResourceSample {
		return &monitor.ResourceSample{
			GPUName: "NVIDIA", GPUPercent: &nv, TemperatureC: &temp, PowerW: &power,
			GPUs: []monitor.GPUReading{{ID: "n", Name: "NVIDIA", Percent: n}, {ID: "i", Name: "Intel", Percent: i}},
		}
	}
	frames := []backend.ResourceFrame{{Resources: sample(32, 7)}, {Resources: &monitor.ResourceSample{GPUPercent: &nv}}, {Resources: sample(18, 3)}}
	var prefs gpuSelection
	id, _ := prefs.resolve(latestCards(frames))
	if id != "i" {
		t.Fatal(id)
	}
	cards := cardsForGPU(frames, id)
	g := cards[3]
	if g.primary != "18.0%" || cards[0].details[1][1] != g.primary || g.summary != g.primary || g.values[0] != 32 || g.values[1] != -1 || g.details[0][0] != "Intel" || g.details[1][1] != "—" || g.details[2][1] != "—" {
		t.Fatal(g)
	}
	if prefs.choose(latestCards(frames), "n") != nil {
		t.Fatal("selection rejected")
	}
	id, pinned := prefs.resolve(latestCards(frames))
	g = cardsForGPU(frames, id)[3]
	if !pinned || g.primary != "3.0%" || g.details[0][0] != "NVIDIA" || g.details[1][1] != "50.0 °C" || g.details[2][1] != "1.9 W" || g.values[0] != 7 {
		t.Fatal(g)
	}
	if prefs.choose(latestCards(frames), "unknown") == nil {
		t.Fatal("accepted unknown ID")
	}
	sample2 := sample(60, 2)
	sample2.GPUs[0].ID = "new"
	if id, _ := prefs.resolve(sample2.GPUs); id != "new" {
		t.Fatal("did not restore unique model", id)
	}
	sample2.GPUs[1].Name = "NVIDIA"
	if g := cardsForGPU([]backend.ResourceFrame{{Resources: sample2}}, "i")[3]; g.details[0][0] != "NVIDIA · 2" || g.details[1][1] != "—" {
		t.Fatal(g)
	}
}
func TestTrayRateUnits(t *testing.T) {
	old := dashboardUnits.current
	defer func() { dashboardUnits.current = old }()
	dashboardUnits.current = rateUnits{"MB/s", "Mbps"}
	v := 1e6
	cards := makeCards([]backend.ResourceFrame{{Resources: &monitor.ResourceSample{ReadBPS: &v, ReceiveBPS: &v, SendBPS: &v}}})
	if cards[4].primary != "1.00 MB/s" || cards[5].primary != "8.00 Mbps" || cards[5].details[2][1] != "8.00 Mbps" || cards[5].values[0] != 2e6 {
		t.Fatal(cards[4], cards[5])
	}
}
