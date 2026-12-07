package main

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The picker sends only a PID. Never accept a client-supplied file path.
func registerIcons(mux *http.ServeMux) {
	var mu sync.Mutex
	cache := map[string][]byte{}
	mux.HandleFunc("GET /api/icon/{pid}", func(w http.ResponseWriter, r *http.Request) {
		pid, err := strconv.ParseUint(r.PathValue("pid"), 10, 32)
		if err != nil || pid == 0 {
			w.WriteHeader(404)
			return
		}
		path := imagePath(uint32(pid))
		if len(path) < 4 || path[1] != ':' || !strings.EqualFold(path[len(path)-4:], ".exe") {
			w.WriteHeader(204)
			return
		}
		mu.Lock()
		data, ok := cache[path]
		if !ok {
			data = iconPNG(path)
			if len(cache) >= 128 {
				clear(cache)
			}
			cache[path] = data
		}
		mu.Unlock()
		if len(data) == 0 {
			w.WriteHeader(204)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(data)
	})
}

func imagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	return processImagePath(h)
}

func processImagePath(h windows.Handle) string {
	path := make([]uint16, 1024)
	for {
		size := uint32(len(path))
		switch windows.QueryFullProcessImageName(h, 0, &path[0], &size) {
		case nil:
			return windows.UTF16ToString(path[:size])
		case windows.ERROR_INSUFFICIENT_BUFFER:
			if len(path) == 32768 {
				return ""
			}
			path = make([]uint16, len(path)*2)
		default:
			return ""
		}
	}
}

func iconPNG(path string) []byte {
	var icon uintptr
	shell.NewProc("ExtractIconExW").Call(uintptr(unsafe.Pointer(wide(path))), 0, uintptr(unsafe.Pointer(&icon)), 0, 1)
	if icon == 0 {
		return nil
	}
	defer user.NewProc("DestroyIcon").Call(icon)
	dc, _, _ := createDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	const side = 32
	// Top-down BGRA DIB, with premultiplied alpha from DrawIconEx.
	info := [10]int32{40, side, -side, 32<<16 | 1}
	var pixels *byte
	bmp, _, _ := gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bmp == 0 {
		return nil
	}
	defer deleteObject.Call(bmp)
	old, _, _ := selectObject.Call(dc, bmp)
	defer selectObject.Call(dc, old)
	buf := unsafe.Slice(pixels, side*side*4)
	clear(buf)
	ok, _, _ := user.NewProc("DrawIconEx").Call(dc, 0, 0, icon, side, side, 0, 0, 3)
	if ok == 0 {
		return nil
	}
	gdi.NewProc("GdiFlush").Call()
	visible := false
	for i := 0; i < len(buf); i += 4 {
		buf[i], buf[i+2] = buf[i+2], buf[i]
		visible = visible || buf[i+3] != 0
	}
	if !visible {
		return nil
	}
	var out bytes.Buffer
	if png.Encode(&out, &image.RGBA{Pix: buf, Stride: side * 4, Rect: image.Rect(0, 0, side, side)}) != nil {
		return nil
	}
	return out.Bytes()
}
