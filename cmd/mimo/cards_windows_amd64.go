package main

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/Rendegou/Mimo/backend"
)

type statusCard struct {
	title, summary, primary, secondary string
	color                              uintptr
	values                             []float64
	details                            [3][2]string
}

func number(v *float64, unit string) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%s", *v, unit)
}
func makeCards(frames []backend.ResourceFrame) []statusCard {
	gpuID, _ := dashboardGPU.resolve(latestCards(frames))
	return cardsForGPU(frames, gpuID)
}
func cardsForGPU(frames []backend.ResourceFrame, gpuID string) []statusCard {
	cards := []statusCard{
		{title: tr("系统总览"), color: 0x77baff},
		{title: "CPU", color: 0x77baff},
		{title: tr("内存"), color: 0xffb677},
		{title: "GPU", color: 0xb0a6ff},
		{title: tr("磁盘"), color: 0xea94ba},
		{title: tr("网络"), color: 0x69d2ba},
	}
	for i := range cards {
		cards[i].summary = "—"
		cards[i].primary = "—"
	}
	if len(frames) == 0 {
		return cards
	}
	var peaks [4]*float64
	for _, s := range frames {
		data := [6]float64{-1, -1, -1, -1, -1, -1}
		if s.Host.Valid {
			data[0] = s.Host.Value
			data[1] = s.Host.Value
		}
		if r := s.Resources; r != nil {
			for i, v := range []*float64{r.ReadBPS, r.WriteBPS, r.ReceiveBPS, r.SendBPS} {
				if v != nil && (peaks[i] == nil || *v > *peaks[i]) {
					peaks[i] = v
				}
			}
			if r.MemoryUsed != nil && r.MemoryTotal != nil && *r.MemoryTotal > 0 {
				data[2] = 100 * float64(*r.MemoryUsed) / float64(*r.MemoryTotal)
			}
			if gpuID != "" {
				for _, a := range r.GPUs {
					if a.ID == gpuID {
						data[3] = a.Percent
						break
					}
				}
			} else if r.GPUPercent != nil {
				data[3] = *r.GPUPercent
			}
			if r.ReadBPS != nil && r.WriteBPS != nil {
				data[4] = *r.ReadBPS + *r.WriteBPS
			}
			if r.ReceiveBPS != nil && r.SendBPS != nil {
				data[5] = *r.ReceiveBPS + *r.SendBPS
			}
		}
		for i, v := range data {
			cards[i].values = append(cards[i].values, v)
		}
	}
	s := frames[len(frames)-1]
	r := s.Resources
	if s.Host.Valid {
		cards[1].primary = fmt.Sprintf("%.1f%%", s.Host.Value)
	}
	if !s.ProcessesUnavailable {
		cards[1].secondary = fmt.Sprintf(tr("%d 进程  ·  %d 线程"), s.Processes, s.Threads)
	}
	for i, p := range s.Top {
		if i >= 3 {
			break
		}
		if p.CPU.Valid {
			cards[1].details[i] = [2]string{p.Name, fmt.Sprintf("%.2f%%", p.CPU.Value)}
		}
	}
	if r != nil {
		units := dashboardUnits.get()
		disk, _ := findUnit(diskUnits, units.Disk)
		network, _ := findUnit(networkUnits, units.Network)
		mem, _ := findUnit(memoryUnits, units.Memory)
		tempUnit, _ := findUnit(tempUnits, units.Temp)
		powerUnit, _ := findUnit(powerUnits, units.Power)
		if r.MemoryTotal != nil && r.MemoryUsed != nil {
			cards[2].primary = fmt.Sprintf("%.1f%%", cards[2].values[len(frames)-1])
			cards[2].secondary = mem.formatMemoryPair(*r.MemoryUsed, *r.MemoryTotal)
		}
		for i, p := range r.MemoryTop {
			if i >= 3 {
				break
			}
			cards[2].details[i] = [2]string{p.Name, mem.formatMemory(p.Bytes)}
		}
		name, temp, power := r.GPUName, r.TemperatureC, r.PowerW
		if gpuID != "" {
			name = ""
			for i, a := range r.GPUs {
				if a.ID != gpuID {
					continue
				}
				name = a.Name
				for _, other := range r.GPUs {
					if other.ID != gpuID && other.Name == name {
						name = fmt.Sprintf("%s · %d", name, i+1)
						break
					}
				}
				break
			}
			if name == "" || name != r.GPUName {
				temp, power = nil, nil
			}
		}
		if value := cards[3].values[len(frames)-1]; value >= 0 {
			cards[3].primary = number(&value, "%")
		}
		cards[3].secondary = tr("GPU 使用率")
		cards[3].details = [3][2]string{{name, ""}, {tr("温度"), tempUnit.formatTemp(temp)}, {tr("功耗"), powerUnit.formatPower(power)}}
		cards[4].primary = disk.formatRate(r.ReadBPS)
		cards[4].secondary = tr("读取")
		cards[4].details = [3][2]string{{tr("写入"), disk.formatRate(r.WriteBPS)}, {tr("读取峰值"), disk.formatRate(peaks[0])}, {tr("写入峰值"), disk.formatRate(peaks[1])}}
		cards[5].primary = network.formatRate(r.ReceiveBPS)
		cards[5].secondary = tr("下载")
		cards[5].details = [3][2]string{{tr("上传"), network.formatRate(r.SendBPS)}, {tr("下载峰值"), network.formatRate(peaks[2])}, {tr("上传峰值"), network.formatRate(peaks[3])}}
	}
	for i := 1; i < len(cards); i++ {
		cards[i].summary = cards[i].primary
	}
	cards[0].primary = cards[1].primary
	cards[0].summary = "CPU  " + cards[1].primary + tr("   ·   内存  ") + cards[2].primary
	cards[0].secondary = "CPU  ·  " + cards[1].secondary
	cards[0].details = [3][2]string{{tr("内存"), cards[2].primary}, {"GPU", cards[3].primary}, {tr("下载"), cards[5].primary}}
	return cards
}

var (
	beginPaint   = user.NewProc("BeginPaint")
	endPaint     = user.NewProc("EndPaint")
	drawText     = user.NewProc("DrawTextW")
	createDC     = gdi.NewProc("CreateCompatibleDC")
	deleteDC     = gdi.NewProc("DeleteDC")
	selectObject = gdi.NewProc("SelectObject")
	deleteObject = gdi.NewProc("DeleteObject")
	createDIB    = gdi.NewProc("CreateDIBSection")
	gdiFlush     = gdi.NewProc("GdiFlush")
	setBkMode    = gdi.NewProc("SetBkMode")
	setText      = gdi.NewProc("SetTextColor")
	createFont   = gdi.NewProc("CreateFontW")
)

func rgb(v uintptr) uintptr       { return v>>16 | v&0xff00 | (v&255)<<16 }
func (t *trayPanel) px(n int) int { return int(math.Round(float64(n) * t.scale)) }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func unpackRGB(v uintptr) (r, g, b byte) {
	return byte(v >> 16), byte(v >> 8), byte(v)
}

func sdRoundedBox(px, py, hw, hh, r float64) float64 {
	qx := math.Abs(px) - (hw - r)
	qy := math.Abs(py) - (hh - r)
	return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
}

func distToSegment(px, py, ax, ay, bx, by float64) float64 {
	vx, vy := bx-ax, by-ay
	wx, wy := px-ax, py-ay
	lenSq := vx*vx + vy*vy
	if lenSq <= 1e-6 {
		return math.Hypot(wx, wy)
	}
	t := clamp01((wx*vx + wy*vy) / lenSq)
	return math.Hypot(px-(ax+t*vx), py-(ay+t*vy))
}

type canvas struct {
	*trayPanel
	dc    uintptr
	w, h  int
	pix   []byte
	fonts map[int]uintptr
}

func (c canvas) u(n int) uintptr { return uintptr(c.px(n)) }

func (c canvas) blend(x, y int, r, g, b byte, alpha float64) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h || alpha <= 0 {
		return
	}
	off := (y*c.w + x) * 4
	if alpha >= 1 {
		c.pix[off] = b
		c.pix[off+1] = g
		c.pix[off+2] = r
		c.pix[off+3] = 255
		return
	}
	sa := alpha
	inv := 1 - sa
	da := float64(c.pix[off+3]) / 255
	outA := sa + da*inv
	if outA <= 0 {
		return
	}
	// Pre-multiplied BGRA compositing (source-over).
	c.pix[off] = byte(min(255, math.Round(float64(b)*sa+float64(c.pix[off])*inv)))
	c.pix[off+1] = byte(min(255, math.Round(float64(g)*sa+float64(c.pix[off+1])*inv)))
	c.pix[off+2] = byte(min(255, math.Round(float64(r)*sa+float64(c.pix[off+2])*inv)))
	c.pix[off+3] = byte(min(255, math.Round(outA*255)))
}

func (c canvas) box(x, y, w, h, r int, bg, edge uintptr) {
	fx, fy := float64(c.px(x)), float64(c.px(y))
	right, bottom := fx+float64(c.px(w)), fy+float64(c.px(h))
	fx, fy = max(0.5, fx), max(0.5, fy)
	right, bottom = min(float64(c.w)-0.5, right), min(float64(c.h)-0.5, bottom)
	fw, fh := right-fx, bottom-fy
	if fw <= 0 || fh <= 0 {
		return
	}
	fr := min(float64(c.px(r)), fw/2, fh/2)
	bw := max(1.0, math.Round(c.scale*0.85))
	cx, cy := fx+fw/2, fy+fh/2
	hw, hh := fw/2, fh/2
	br, bgg, bb := unpackRGB(bg)
	er, eg, eb := unpackRGB(edge)
	x0, y0 := max(0, int(math.Floor(fx))-1), max(0, int(math.Floor(fy))-1)
	x1, y1 := min(c.w, int(math.Ceil(fx+fw))+1), min(c.h, int(math.Ceil(fy+fh))+1)
	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		for px := x0; px < x1; px++ {
			d := sdRoundedBox(float64(px)+0.5-cx, dy, hw, hh, fr)
			outer := clamp01(0.5 - d)
			if outer <= 0 {
				continue
			}
			inner := clamp01(0.5 - (d + bw))
			if inner >= 1 && outer >= 1 {
				off := (py*c.w + px) * 4
				c.pix[off], c.pix[off+1], c.pix[off+2], c.pix[off+3] = bb, bgg, br, 255
				continue
			}
			if bg == edge {
				c.blend(px, py, br, bgg, bb, outer)
				continue
			}
			t := inner / outer
			rr := byte(math.Round(float64(er)*(1-t) + float64(br)*t))
			gg := byte(math.Round(float64(eg)*(1-t) + float64(bgg)*t))
			bl := byte(math.Round(float64(eb)*(1-t) + float64(bb)*t))
			c.blend(px, py, rr, gg, bl, outer)
		}
	}
}

func (c canvas) dot(x, y, d int, color uintptr) {
	radius := float64(c.px(d)) / 2
	cx := float64(c.px(x)) + radius
	cy := float64(c.px(y)) + radius
	r, g, b := unpackRGB(color)
	x0, y0 := max(0, int(math.Floor(cx-radius))-1), max(0, int(math.Floor(cy-radius))-1)
	x1, y1 := min(c.w, int(math.Ceil(cx+radius))+1), min(c.h, int(math.Ceil(cy+radius))+1)
	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		for px := x0; px < x1; px++ {
			cov := clamp01(radius + 0.5 - math.Hypot(float64(px)+0.5-cx, dy))
			if cov > 0 {
				c.blend(px, py, r, g, b, cov)
			}
		}
	}
}

func (c canvas) text(x, y, w, h, size int, color uintptr, s string, right bool) {
	if s == "" || w < 1 {
		return
	}
	font := c.fonts[size]
	if font == 0 {
		weight := uintptr(400)
		family := "Microsoft YaHei UI"
		if size >= 22 {
			family = "Segoe UI"
		}
		// ANTIALIASED_QUALITY (4) avoids ClearType color fringing on dark layered surfaces.
		font, _, _ = createFont.Call(c.u(-size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(wide(family))))
		c.fonts[size] = font
	}
	bounds := rect{int32(c.px(x)), int32(c.px(y)), int32(c.px(x + w)), int32(c.px(y + h))}
	x0, y0 := max(0, int(bounds.Left)), max(0, int(bounds.Top))
	x1, y1 := min(c.w, int(bounds.Right)), min(c.h, int(bounds.Bottom))
	if x0 >= x1 || y0 >= y1 {
		return
	}
	// GDI DrawTextW zeroes the alpha byte of pixels it touches; preserve card alpha.
	saved := make([]byte, (x1-x0)*(y1-y0))
	idx := 0
	for py := y0; py < y1; py++ {
		row := py * c.w * 4
		for px := x0; px < x1; px++ {
			saved[idx] = c.pix[row+px*4+3]
			idx++
		}
	}
	old, _, _ := selectObject.Call(c.dc, font)
	setText.Call(c.dc, rgb(color))
	flags := uintptr(0x8824)
	if right {
		flags |= 2
	}
	drawText.Call(c.dc, uintptr(unsafe.Pointer(wide(s))), ^uintptr(0), uintptr(unsafe.Pointer(&bounds)), flags)
	gdiFlush.Call()
	selectObject.Call(c.dc, old)
	idx = 0
	for py := y0; py < y1; py++ {
		row := py * c.w * 4
		for px := x0; px < x1; px++ {
			c.pix[row+px*4+3] = saved[idx]
			idx++
		}
	}
}

func (c canvas) chart(x, y, w, h int, card statusCard) {
	vals := card.values
	if len(vals) < 2 {
		return
	}
	high := 1.0
	for _, v := range vals {
		high = max(high, v)
	}
	fx, fy := float64(c.px(x)), float64(c.px(y))
	fw, fh := float64(c.px(w)), float64(c.px(h))
	if fw <= 1 || fh <= 1 {
		return
	}
	r, g, b := unpackRGB(card.color)
	halfW := max(0.85, 0.9*c.scale)
	step := fw / float64(len(vals)-1)
	pts := make([]struct {
		x, y  float64
		valid bool
	}, len(vals))
	for i, v := range vals {
		if v < 0 {
			continue
		}
		pts[i].x = fx + step*float64(i)
		pts[i].y = fy + fh - (v/high)*fh
		pts[i].valid = true
	}
	// Soft translucent area fill under each contiguous segment.
	bottom := fy + fh
	for i := 0; i < len(pts)-1; i++ {
		if !pts[i].valid || !pts[i+1].valid {
			continue
		}
		ax, ay, bx, by := pts[i].x, pts[i].y, pts[i+1].x, pts[i+1].y
		sx0 := max(0, int(math.Floor(ax)))
		sx1 := min(c.w, int(math.Floor(bx)))
		if i == len(pts)-2 || !pts[i+2].valid {
			sx1 = min(c.w, int(math.Ceil(bx)))
		}
		for px := sx0; px < sx1; px++ {
			t := clamp01((float64(px) + 0.5 - ax) / max(1e-6, bx-ax))
			topY := ay + (by-ay)*t
			py0 := max(0, int(math.Floor(topY)))
			py1 := min(c.h, int(math.Ceil(bottom)))
			for py := py0; py < py1; py++ {
				cov := clamp01(float64(py) + 1 - topY)
				if cov > 0 {
					c.blend(px, py, r, g, b, 0.13*cov)
				}
			}
		}
	}
	// Anti-aliased round-capped line stroke.
	pad := int(math.Ceil(halfW)) + 1
	for i := 0; i < len(pts)-1; i++ {
		if !pts[i].valid || !pts[i+1].valid {
			continue
		}
		ax, ay, bx, by := pts[i].x, pts[i].y, pts[i+1].x, pts[i+1].y
		x0 := max(0, int(math.Floor(min(ax, bx)))-pad)
		x1 := min(c.w, int(math.Ceil(max(ax, bx)))+pad)
		y0 := max(0, int(math.Floor(min(ay, by)))-pad)
		y1 := min(c.h, int(math.Ceil(max(ay, by)))+pad)
		for py := y0; py < y1; py++ {
			cy := float64(py) + 0.5
			for px := x0; px < x1; px++ {
				cov := clamp01(halfW + 0.5 - distToSegment(float64(px)+0.5, cy, ax, ay, bx, by))
				if cov > 0 {
					c.blend(px, py, r, g, b, cov)
				}
			}
		}
	}
}

func (c canvas) card(card statusCard, x, y, w, h, slot int) {
	if h < 3 {
		return
	}
	bg := uintptr(0x202329)
	if c.hot == slot {
		bg = 0x292e36
	}
	if h > 100 {
		bg = 0x191c22
	}
	c.box(x, y, w, h, min(18, h/3), bg, 0x3b404a)
	if h < 30 {
		return
	}
	const ink = 0xf1f4fa
	const muted = 0xaeb7c5
	c.dot(x+17, y+18, 8, card.color)
	c.text(x+34, y+2, 105, 40, 15, ink, card.title, false)
	if h < 95 {
		c.text(x+114, y+2, w-132, 40, 12, muted, card.summary, true)
		return
	}
	c.text(x+w-148, y+2, 129, 40, 12, muted, tr("打开主窗口  ↗"), true)
	size := 34
	if len(card.primary) > 8 {
		size = 23
	}
	c.text(x+18, y+44, w/2, 44, size, ink, card.primary, false)
	c.chart(x+w/2+8, y+49, w/2-30, 32, card)
	if h < 120 {
		return
	}
	c.text(x+20, y+89, w-40, 22, 12, muted, card.secondary, false)
	if h < 147 {
		return
	}
	c.box(x+18, y+122, w-36, 1, 0, 0x31353e, 0x31353e)
	for i, row := range card.details {
		if h < 155+i*30 {
			break
		}
		width := w - 152
		if row[1] == "" {
			width = w - 40
		}
		c.text(x+20, y+129+i*30, width, 28, 13, muted, row[0], false)
		c.text(x+w-151, y+129+i*30, 131, 28, 13, ink, row[1], true)
	}
}

func (t *trayPanel) drawDIB() (dc, bitmap, old uintptr, w, height int, pix []byte) {
	w, height = t.px(cardW), t.px(cardH)
	if w < 1 || height < 1 {
		return
	}
	dc, _, _ = createDC.Call(0)
	if dc == 0 {
		return
	}
	// Top-down 32-bit BGRA DIB for pre-multiplied alpha layered rendering.
	info := [10]int32{40, int32(w), -int32(height), 32<<16 | 1}
	var pixels *byte
	bitmap, _, _ = createDIB.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 || pixels == nil {
		deleteDC.Call(dc)
		return 0, 0, 0, 0, 0, nil
	}
	old, _, _ = selectObject.Call(dc, bitmap)
	pix = unsafe.Slice(pixels, w*height*4)
	clear(pix)
	setBkMode.Call(dc, 1)
	c := canvas{trayPanel: t, dc: dc, w: w, h: height, pix: pix, fonts: make(map[int]uintptr)}
	// Interpolate shared edges so the expanded card hands its space to its neighbor.
	base := int(math.Floor(t.position))
	f := t.position - float64(base)
	sizes := []int{0, 44, 236, 44, 0}
	offsets := []int{-10, 0, 54, 300, 354}
	margins := []int{32, 16, 0, 16, 32}
	lerp := func(a, b int) int { return int(math.Round(float64(a) + (float64(b-a) * f))) }
	for i := 1; i <= 4; i++ {
		idx := (base + i - 2) % len(t.cards)
		if idx < 0 {
			idx += len(t.cards)
		}
		x := lerp(margins[i], margins[i-1])
		c.card(t.cards[idx], x, lerp(offsets[i], offsets[i-1]), cardW-2*x, lerp(sizes[i], sizes[i-1]), i-1)
	}
	for _, font := range c.fonts {
		deleteObject.Call(font)
	}
	return dc, bitmap, old, w, height, pix
}

func (t *trayPanel) render() {
	if !t.shown || len(t.cards) == 0 || t.icon.Window == 0 {
		return
	}
	dc, bitmap, old, w, height, _ := t.drawDIB()
	if dc == 0 {
		return
	}
	dst := point{int32(t.x), int32(t.y)}
	winSize := size{int32(w), int32(height)}
	src := point{0, 0}
	blend := blendFunction{0, 0, 255, 1}
	updateLayer.Call(t.icon.Window, 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&winSize)), dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	selectObject.Call(dc, old)
	deleteObject.Call(bitmap)
	deleteDC.Call(dc)
}
