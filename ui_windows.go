//go:build windows

package main

import (
	"runtime"
	"time"
	"unsafe"
)

func alert(s string) {
	messageBox.Call(0, uintptr(unsafe.Pointer(utf(s))), uintptr(unsafe.Pointer(utf("S3 Drive"))), 0x10|0x10000)
}

// A lightweight, noninteractive status window. Its own OS thread pumps messages.
type winMsg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}

func progressWindow() (func(string), func()) {
	updates := make(chan string, 8)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		create := user32.NewProc("CreateWindowExW")
		destroy := user32.NewProc("DestroyWindow")
		setText := user32.NewProc("SetWindowTextW")
		peek := user32.NewProc("PeekMessageW")
		translate := user32.NewProc("TranslateMessage")
		dispatch := user32.NewProc("DispatchMessageW")
		metrics := user32.NewProc("GetSystemMetrics")
		show := user32.NewProc("ShowWindow")
		update := user32.NewProc("UpdateWindow")
		sx, _, _ := metrics.Call(0)
		sy, _, _ := metrics.Call(1)
		x, y := (int(sx)-450)/2, (int(sy)-110)/2
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
		w, _, _ := create.Call(0x80, uintptr(unsafe.Pointer(utf("STATIC"))), uintptr(unsafe.Pointer(utf("S3 Drive"))), 0x80c00000, uintptr(x), uintptr(y), 450, 110, 0, 0, 0, 0)
		if w == 0 {
			return
		}
		defer destroy.Call(w)
		child, _, _ := create.Call(0, uintptr(unsafe.Pointer(utf("STATIC"))), uintptr(unsafe.Pointer(utf("Connecting to S3 storage..."))), 0x50000000, 20, 20, 410, 40, w, 0, 0, 0)
		show.Call(w, 5)
		update.Call(w)
		t := time.NewTicker(30 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case v := <-updates:
				if child != 0 {
					setText.Call(child, uintptr(unsafe.Pointer(utf(v))))
				}
			case <-t.C:
				var m winMsg
				for {
					r, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1)
					if r == 0 {
						break
					}
					if m.Message == 0x12 {
						return
					}
					translate.Call(uintptr(unsafe.Pointer(&m)))
					dispatch.Call(uintptr(unsafe.Pointer(&m)))
				}
			}
		}
	}()
	var stopped bool
	return func(s string) {
			select {
			case updates <- s:
			default:
			}
		}, func() {
			if !stopped {
				stopped = true
				close(stop)
				<-done
			}
		}
}
