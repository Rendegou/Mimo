package main

import (
	"fmt"
	"math"
	"unsafe"

	"threadsmonitor/backend"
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
func rate(v *float64) string {
	if v == nil {
		return "—"
	}
	n := *v
	for _, unit := range []string{"B/s", "KiB/s", "MiB/s", "GiB/s"} {
		if n < 1024 || unit == "GiB/s" {
			return fmt.Sprintf("%.1f %s", n, unit)
		}
		n /= 1024
	}
	return "—"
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
		if r.MemoryTotal != nil && r.MemoryUsed != nil {
			cards[2].primary = fmt.Sprintf("%.1f%%", cards[2].values[len(frames)-1])
			cards[2].secondary = fmt.Sprintf("%.1f / %.1f GiB", float64(*r.MemoryUsed)/(1<<30), float64(*r.MemoryTotal)/(1<<30))
		}
		for i, p := range r.MemoryTop {
			if i >= 3 {
				break
			}
			cards[2].details[i] = [2]string{p.Name, fmt.Sprintf("%.0f MiB", float64(p.Bytes)/(1<<20))}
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
		cards[3].details = [3][2]string{{name, ""}, {tr("温度"), number(temp, " °C")}, {tr("功耗"), number(power, " W")}}
		cards[4].primary = rate(r.ReadBPS)
		cards[4].secondary = tr("读取")
		cards[4].details = [3][2]string{{tr("写入"), rate(r.WriteBPS)}, {tr("读取峰值"), rate(peaks[0])}, {tr("写入峰值"), rate(peaks[1])}}
		cards[5].primary = rate(r.ReceiveBPS)
		cards[5].secondary = tr("下载")
		cards[5].details = [3][2]string{{tr("上传"), rate(r.SendBPS)}, {tr("下载峰值"), rate(peaks[2])}, {tr("上传峰值"), rate(peaks[3])}}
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
	fillRect     = user.NewProc("FillRect")
	createDC     = gdi.NewProc("CreateCompatibleDC")
	createBitmap = gdi.NewProc("CreateCompatibleBitmap")
	deleteDC     = gdi.NewProc("DeleteDC")
	selectObject = gdi.NewProc("SelectObject")
	deleteObject = gdi.NewProc("DeleteObject")
	solid        = gdi.NewProc("CreateSolidBrush")
	pen          = gdi.NewProc("CreatePen")
	roundRect    = gdi.NewProc("RoundRect")
	setText      = gdi.NewProc("SetTextColor")
	createFont   = gdi.NewProc("CreateFontW")
	bitBlt       = gdi.NewProc("BitBlt")
	line         = gdi.NewProc("LineTo")
	move         = gdi.NewProc("MoveToEx")
)

func rgb(v uintptr) uintptr       { return v>>16 | v&0xff00 | (v&255)<<16 }
func (t *trayPanel) px(n int) int { return int(math.Round(float64(n) * t.scale)) }

type canvas struct {
	*trayPanel
	dc    uintptr
	fonts map[int]uintptr
}

func (c canvas) u(n int) uintptr { return uintptr(c.px(n)) }
func (c canvas) box(x, y, w, h, r int, bg, edge uintptr) {
	brush, _, _ := solid.Call(rgb(bg))
	stroke, _, _ := pen.Call(0, 1, rgb(edge))
	b, _, _ := selectObject.Call(c.dc, brush)
	p, _, _ := selectObject.Call(c.dc, stroke)
	roundRect.Call(c.dc, c.u(x), c.u(y), c.u(x+w), c.u(y+h), c.u(2*r), c.u(2*r))
	selectObject.Call(c.dc, p)
	selectObject.Call(c.dc, b)
	deleteObject.Call(brush)
	deleteObject.Call(stroke)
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
			weight = 500
		}
		if size == 15 {
			weight = 600
		}
		font, _, _ = createFont.Call(c.u(-size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(family))))
		c.fonts[size] = font
	}
	old, _, _ := selectObject.Call(c.dc, font)
	setText.Call(c.dc, rgb(color))
	bounds := rect{int32(c.px(x)), int32(c.px(y)), int32(c.px(x + w)), int32(c.px(y + h))}
	flags := uintptr(0x8824)
	if right {
		flags |= 2
	}
	drawText.Call(c.dc, uintptr(unsafe.Pointer(wide(s))), ^uintptr(0), uintptr(unsafe.Pointer(&bounds)), flags)
	selectObject.Call(c.dc, old)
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
	stroke, _, _ := pen.Call(0, c.u(2), rgb(card.color))
	old, _, _ := selectObject.Call(c.dc, stroke)
	drawing := false
	for i, v := range vals {
		if v < 0 {
			drawing = false
			continue
		}
		xx, yy := c.u(x+i*w/(len(vals)-1)), c.u(y+h-int(v/high*float64(h)))
		if !drawing {
			move.Call(c.dc, xx, yy, 0)
			drawing = true
		} else {
			line.Call(c.dc, xx, yy)
		}
	}
	selectObject.Call(c.dc, old)
	deleteObject.Call(stroke)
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
	c.box(x+17, y+18, 8, 8, 4, card.color, card.color)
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
func (t *trayPanel) paint(h uintptr) {
	var ps struct {
		DC              uintptr
		Erase           int32
		Bounds          rect
		Restore, Update int32
		Reserved        [32]byte
	}
	out, _, _ := beginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer endPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	if !t.shown || len(t.cards) == 0 {
		return
	}
	dc, _, _ := createDC.Call(out)
	defer deleteDC.Call(dc)
	c := canvas{t, dc, make(map[int]uintptr)}
	w, height := c.u(cardW), c.u(cardH)
	bitmap, _, _ := createBitmap.Call(out, w, height)
	old, _, _ := selectObject.Call(dc, bitmap)
	bounds := rect{0, 0, int32(w), int32(height)}
	bg, _, _ := solid.Call(transparentKey)
	fillRect.Call(dc, uintptr(unsafe.Pointer(&bounds)), bg)
	deleteObject.Call(bg)
	gdi.NewProc("SetBkMode").Call(dc, 1)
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
	bitBlt.Call(out, 0, 0, w, height, dc, 0, 0, 0xcc0020)
	selectObject.Call(dc, old)
	deleteObject.Call(bitmap)
	for _, font := range c.fonts {
		deleteObject.Call(font)
	}
}
