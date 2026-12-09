package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"

	monitor "github.com/Rendegou/Mimo"
	"github.com/Rendegou/Mimo/backend"
)

func TestDeckReadingsAndGaps(t *testing.T) {
	if cards := makeCards(nil); len(cards) != 7 || cards[0].primary != "—" {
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
	dashboardUnits.current = rateUnits{Disk: "MB/s", Network: "Mbps", Memory: "GB", Temp: "°F", Power: "mW"}
	v := 1e6
	temp, power := 50.0, 12.5
	used, total := uint64(4e9), uint64(16e9)
	cards := makeCards([]backend.ResourceFrame{{Resources: &monitor.ResourceSample{
		ReadBPS: &v, ReceiveBPS: &v, SendBPS: &v,
		MemoryUsed: &used, MemoryTotal: &total,
		GPUName: "GPU", TemperatureC: &temp, PowerW: &power,
	}}})
	if cards[4].primary != "1.00 MB/s" || cards[5].primary != "8.00 Mbps" || cards[5].details[2][1] != "8.00 Mbps" || cards[5].values[0] != 2e6 {
		t.Fatal(cards[4], cards[5])
	}
	if cards[2].secondary != "4.0 / 16.0 GB" || cards[3].details[1][1] != "122.0 °F" || cards[3].details[2][1] != "12500 mW" {
		t.Fatal(cards[2], cards[3])
	}
}

func TestTrayPowerAndTemperatureCard(t *testing.T) {
	old := dashboardUnits.current
	defer func() { dashboardUnits.current = old }()
	dashboardUnits.current = rateUnits{Temp: "°F", Power: "mW"}
	cpuPower, zoneTemp, gpuPower, gpuTemp := 18.0, 40.0, 5.0, 50.0
	readings := &monitor.ResourceSample{PackagePowerW: &cpuPower, ThermalZoneC: &zoneTemp, PowerW: &gpuPower, TemperatureC: &gpuTemp}
	frames := []backend.ResourceFrame{{Resources: readings}, {}, {Resources: readings}}
	card := cardsForGPU(frames, "")[6]
	if card.primary != "18000 mW" || card.summary != card.primary ||
		card.details[0][1] != "104.0 °F" || card.details[1][1] != "122.0 °F" || card.details[2][1] != "5000 mW" ||
		len(card.values) != 3 || card.values[0] != 18 || card.values[1] != -1 || card.values[2] != 18 {
		t.Fatal(card)
	}
	unavailable := cardsForGPU(frames[:2], "")[6]
	if unavailable.primary != "—" || unavailable.details[0][1] != "—" {
		t.Fatal(unavailable)
	}
}

func TestTrayAntiAliasedAlphaSurface(t *testing.T) {
	rx, tx := 42000.0, 5000.0
	rd := 130000.0
	frames := make([]backend.ResourceFrame, 40)
	for i := range frames {
		spike := rx
		if i == 10 || i == 18 || i == 29 {
			spike = 1800000
		} else if i == 12 || i == 20 || i == 31 {
			spike = 900000
		}
		v := spike
		r := rd
		txv := tx
		frames[i] = backend.ResourceFrame{
			Sample: backend.Sample{Host: backend.Percent{Value: 4.3, Valid: true}},
			Resources: &monitor.ResourceSample{
				ReadBPS: &r, ReceiveBPS: &v, SendBPS: &txv,
			},
		}
	}
	p := &trayPanel{
		shown:    true,
		scale:    1.5,
		position: 5, // Network card in center, Disk above, sensors below
		cards:    makeCards(frames),
		hot:      -1,
	}
	s := p.drawFrame()
	if s == nil || len(s.pix) != s.w*s.h*4 {
		t.Fatalf("drawFrame failed: s=%v", s)
	}
	defer p.surface.release()
	w, h, pix := s.w, s.h, s.pix

	// Outer transparent corner must be fully transparent.
	if a := pix[3]; a != 0 {
		t.Fatalf("expected corner alpha=0, got %d", a)
	}
	// Rounded borders must contain smooth semi-transparent anti-aliased pixels.
	semi := 0
	for i := 3; i < len(pix); i += 4 {
		if pix[i] > 0 && pix[i] < 255 {
			semi++
		}
	}
	if semi < 100 {
		t.Fatalf("expected smooth anti-aliased edge pixels, got only %d", semi)
	}
	// Text regions inside top & center cards must stay fully opaque (alpha=255).
	for _, pt := range [][2]int{{p.px(45), p.px(22)}, {p.px(45), p.px(75)}, {p.px(80), p.px(120)}} {
		off := (pt[1]*w + pt[0]) * 4
		if pix[off+3] != 255 {
			t.Fatalf("expected opaque card pixel at %v, got alpha=%d", pt, pix[off+3])
		}
	}

	if outPath := os.Getenv("MIMO_DUMP_TRAY_PNG"); outPath != "" {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				off := (y*w + x) * 4
				b, g, r, a := float64(pix[off]), float64(pix[off+1]), float64(pix[off+2]), float64(pix[off+3])/255
				// Composite pre-multiplied BGRA over a pure white background (worst case for fringe/aliasing).
				inv := 1 - a
				img.SetNRGBA(x, y, color.NRGBA{
					R: uint8(min(255, r+255*inv)),
					G: uint8(min(255, g+255*inv)),
					B: uint8(min(255, b+255*inv)),
					A: 255,
				})
			}
		}
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
}

func BenchmarkTrayDrawFrame(b *testing.B) {
	rx, tx, rd := 42000.0, 5000.0, 130000.0
	frames := make([]backend.ResourceFrame, 60)
	for i := range frames {
		v := rx + float64(i%7)*150000
		r, tv := rd, tx
		frames[i] = backend.ResourceFrame{
			Sample:    backend.Sample{Host: backend.Percent{Value: 10.7, Valid: true}, Processes: 454, Threads: 7677},
			Resources: &monitor.ResourceSample{ReadBPS: &r, ReceiveBPS: &v, SendBPS: &tv},
		}
	}
	p := &trayPanel{shown: true, scale: 1.5, position: 5.3, cards: makeCards(frames), hot: -1}
	defer p.surface.release()
	p.drawFrame() // warm persistent surface
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.drawFrame()
	}
}

func TestTraySpringAnimation(t *testing.T) {
	p := &trayPanel{position: 0, target: 1}
	p.animating.Store(true)
	now := time.Now()
	p.lastTick = now
	// Simulate 120Hz VSync frames for 500ms.
	for i := 0; i < 60 && p.animating.Load(); i++ {
		now = now.Add(8333 * time.Microsecond)
		p.stepAnimation(now)
		if p.position < 0 || p.position > 1.001 {
			t.Fatalf("unexpected overshoot at frame %d: pos=%v", i, p.position)
		}
	}
	if p.animating.Load() || p.position != 1 || p.velocity != 0 {
		t.Fatalf("spring did not settle cleanly: animating=%v pos=%v vel=%v", p.animating.Load(), p.position, p.velocity)
	}
}
