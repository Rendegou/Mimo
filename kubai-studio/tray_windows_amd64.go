package main

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"threadsmonitor/backend"
)

var (
	user        = syscall.NewLazyDLL("user32.dll")
	shell       = syscall.NewLazyDLL("shell32.dll")
	gdi         = syscall.NewLazyDLL("gdi32.dll")
	kernel      = syscall.NewLazyDLL("kernel32.dll")
	notifyIcon  = shell.NewProc("Shell_NotifyIconW")
	setTimer    = user.NewProc("SetTimer")
	killTimer   = user.NewProc("KillTimer")
	invalidate  = user.NewProc("InvalidateRect")
	showWindow  = user.NewProc("ShowWindow")
	foreground  = user.NewProc("SetForegroundWindow")
	postMessage = user.NewProc("PostMessageW")
)

const (
	trayEvent      = 0x8001
	trayStop       = 0x8002
	cardW          = 352
	cardH          = 344
	transparentKey = 0x010201
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type windowClass struct {
	Style                              uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
}
type notification struct {
	Size               uint32
	Window             uintptr
	ID, Flags, Message uint32
	Icon               uintptr
	Tip                [128]uint16
	State, Mask        uint32
	Info               [256]uint16
	Version            uint32
	Title              [64]uint16
	InfoFlags          uint32
	GUID               [16]byte
	Balloon            uintptr
}
type trayPanel struct {
	dashboard              *backend.Dashboard
	open                   func()
	icon                   notification
	taskbarCreated         uintptr
	shown                  bool
	scale                  float64
	position, from, target float64
	start                  time.Time
	wheel                  int
	cards                  []statusCard
	hot                    int
}

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func runTray(ctx context.Context, d *backend.Dashboard, open func()) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user.NewProc("SetThreadDpiAwarenessContext").Call(^uintptr(3))
	t := &trayPanel{dashboard: d, open: open, hot: -1}
	t.taskbarCreated, _, _ = user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	cls := windowClass{Name: wide("ThreadsMonitor.StatusDeck"), Proc: syscall.NewCallback(t.windowProc)}
	cls.Instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	cls.Cursor, _, _ = user.NewProc("LoadCursorW").Call(0, 32649)
	if atom, _, err := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&cls))); atom == 0 {
		return fmt.Errorf("register tray: %v", err)
	}
	// A hidden top-level window also receives Explorer's TaskbarCreated broadcast.
	hwnd, _, err := user.NewProc("CreateWindowExW").Call(0x80088, uintptr(unsafe.Pointer(cls.Name)), uintptr(unsafe.Pointer(wide("ThreadsMonitor · 状态"))), 0x80000000, 0, 0, cardW, cardH, 0, 0, cls.Instance, 0)
	if hwnd == 0 {
		return fmt.Errorf("tray window: %v", err)
	}
	user.NewProc("SetLayeredWindowAttributes").Call(hwnd, transparentKey, 255, 1)
	t.icon = notification{Window: hwnd, ID: 1, Flags: 7, Message: trayEvent, Icon: makeTrayIcon()}
	t.icon.Size = uint32(unsafe.Sizeof(t.icon))
	copy(t.icon.Tip[:], syscall.StringToUTF16("ThreadsMonitor"))
	defer user.NewProc("DestroyIcon").Call(t.icon.Icon)
	if !t.install() {
		user.NewProc("DestroyWindow").Call(hwnd)
		return fmt.Errorf("cannot add notification icon")
	}
	defer notifyIcon.Call(2, uintptr(unsafe.Pointer(&t.icon)))
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			postMessage.Call(hwnd, trayStop, 0, 0)
		case <-done:
		}
	}()
	var msg struct {
		Window  uintptr
		Message uint32
		W, L    uintptr
		Time    uint32
		Point   point
		Private uint32
	}
	get := user.NewProc("GetMessageW")
	dispatch := user.NewProc("DispatchMessageW")
	for {
		result, _, err := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) == -1 {
			return err
		}
		if result == 0 {
			return nil
		}
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (t *trayPanel) install() bool {
	ok, _, _ := notifyIcon.Call(0, uintptr(unsafe.Pointer(&t.icon)))
	return ok != 0
}

func makeTrayIcon() uintptr {
	var pixels [32 * 32]uint32
	var mask [128]byte
	for x := 0; x < 32; x++ {
		for y := 0; y < 32; y++ {
			for i, h := range []int{6, 11, 14, 8} {
				dx := float64(x-6-i*7) + float64(y-16)*.14
				if math.Abs(dx) < 2.4 && abs(y-16) < h {
					pixels[y*32+x] = 0xff79baff
				}
			}
		}
	}
	icon, _, _ := user.NewProc("CreateIcon").Call(0, 32, 32, 1, 32, uintptr(unsafe.Pointer(&mask)), uintptr(unsafe.Pointer(&pixels)))
	return icon
}
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (t *trayPanel) windowProc(h, msg, w, l uintptr) uintptr {
	switch msg {
	case trayEvent:
		switch l {
		case 0x202, 0x400, 0x401:
			if t.shown {
				t.hide()
			} else {
				t.show()
			}
		case 0x205, 0x7b:
			t.menu()
		}
	case 0x14:
		return 1
	case 0xf:
		t.paint(h)
	case 0x10:
		t.hide()
	case 0x1c:
		if w == 0 {
			t.hide()
		}
	case 0x100:
		switch w {
		case 27:
			t.hide()
		case 38, 37:
			t.move(-1)
		case 40, 39:
			t.move(1)
		case 13:
			t.openClient()
		}
	case 0x20a:
		t.wheel += int(int16(w >> 16))
		if n := t.wheel / 120; n != 0 {
			t.wheel %= 120
			t.move(-max(-1, min(1, n)))
		}
	case 0x200:
		y := int(float64(int16(l>>16)) / t.scale)
		hot := 1
		if y < 50 {
			hot = 0
		} else if y >= cardH-50 {
			hot = 2
		}
		if hot != t.hot {
			t.hot = hot
			invalidate.Call(h, 0, 0)
		}
	case 0x202:
		y := int(float64(int16(l>>16)) / t.scale)
		switch {
		case y < 50:
			t.move(-1)
		case y >= cardH-50:
			t.move(1)
		default:
			t.openClient()
		}
	case 0x113:
		if !t.shown {
			return 0
		}
		if w == 1 {
			t.refresh()
		} else {
			f := min(1, float64(time.Since(t.start))/float64(280*time.Millisecond))
			t.position = t.from + (t.target-t.from)*(1-math.Pow(1-f, 3))
			if f >= 1 {
				killTimer.Call(h, 2)
				t.position = t.target
			}
		}
		invalidate.Call(h, 0, 0)
	case trayStop:
		t.hide()
		notifyIcon.Call(2, uintptr(unsafe.Pointer(&t.icon)))
		user.NewProc("DestroyWindow").Call(h)
	case 2:
		user.NewProc("PostQuitMessage").Call(0)
	default:
		if msg == t.taskbarCreated && msg != 0 {
			t.install()
			return 0
		}
		result, _, _ := user.NewProc("DefWindowProcW").Call(h, msg, w, l)
		return result
	}
	return 0
}
func (t *trayPanel) refresh() {
	t.cards = makeCards(t.dashboard.Recent(60))
}
func (t *trayPanel) show() {
	h := t.icon.Window
	var p point
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
	monitor, _, _ := user.NewProc("MonitorFromPoint").Call(uintptr(uint32(p.X))|uintptr(uint32(p.Y))<<32, 2)
	var info struct {
		Size         uint32
		Bounds, Work rect
		Flags        uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := user.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return
	}
	var dx, dy uint32
	syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor").Call(monitor, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	r := info.Work
	t.scale = min(max(1, float64(dx)/96), float64(r.Right-r.Left-16)/cardW, float64(r.Bottom-r.Top-16)/cardH)
	width, height := t.px(cardW), t.px(cardH)
	t.refresh()
	t.position = t.target
	t.hot = -1
	t.shown = true
	gap := t.px(12)
	user.NewProc("SetWindowPos").Call(h, ^uintptr(0), uintptr(int(r.Right)-width-gap), uintptr(int(r.Bottom)-height-gap), uintptr(width), uintptr(height), 0x40)
	showWindow.Call(h, 5)
	foreground.Call(h)
	invalidate.Call(h, 0, 0)
	setTimer.Call(h, 1, 1000, 0)
}
func (t *trayPanel) hide() {
	if !t.shown {
		return
	}
	t.shown = false
	h := t.icon.Window
	killTimer.Call(h, 1)
	killTimer.Call(h, 2)
	showWindow.Call(h, 0)
	t.cards = nil
	t.wheel = 0
}
func (t *trayPanel) move(delta int) {
	if !t.shown || len(t.cards) == 0 {
		return
	}
	t.from = t.position
	t.target += float64(delta)
	t.start = time.Now()
	setTimer.Call(t.icon.Window, 2, 15, 0)
}
func (t *trayPanel) openClient() {
	t.hide()
	t.open()
}
func (t *trayPanel) menu() {
	t.hide()
	h := t.icon.Window
	m, _, _ := user.NewProc("CreatePopupMenu").Call()
	defer user.NewProc("DestroyMenu").Call(m)
	add := user.NewProc("AppendMenuW")
	for i, text := range []string{"打开主窗口", "状态卡片", "退出监控"} {
		add.Call(m, 0, uintptr(i+1), uintptr(unsafe.Pointer(wide(tr(text)))))
	}
	var p point
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
	foreground.Call(h)
	id, _, _ := user.NewProc("TrackPopupMenu").Call(m, 0x102, uintptr(p.X), uintptr(p.Y), 0, h, 0)
	postMessage.Call(h, 0, 0, 0)
	switch id {
	case 1:
		t.openClient()
	case 2:
		t.show()
	case 3:
		postMessage.Call(h, trayStop, 0, 0)
	}
}
