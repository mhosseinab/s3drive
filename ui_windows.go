//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

func alert(s string) {
	messageBox.Call(0, uintptr(unsafe.Pointer(utf(s))), uintptr(unsafe.Pointer(utf("S3 Drive"))), 0x10|0x10000)
}

const (
	stageUpdate = iota
	stageSoftware
	stageDriver
	stageAccess
	stageMount
)

var stageTitles = [...]string{"Checking for updates...", "Checking required software...", "Preparing Windows filesystem driver...", "Checking remote access...", "Mounting your drive..."}

type winMsg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}

type uiRect struct{ Left, Top, Right, Bottom int32 }
type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Rect               uiRect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}

var gdi32 = syscall.NewLazyDLL("gdi32.dll")

// uiCanvas draws in logical 96-DPI units; GDI handles native text rendering.
type uiCanvas struct {
	dc  uintptr
	dpi int
}

func (c uiCanvas) px(n int) int32 { return int32(n * c.dpi / 96) }
func (c uiCanvas) rect(x, y, w, h int) uiRect {
	return uiRect{c.px(x), c.px(y), c.px(x + w), c.px(y + h)}
}
func color(hex uint32) uintptr { return uintptr((hex&0xff)<<16 | hex&0xff00 | hex>>16) }
func (c uiCanvas) fill(r uiRect, hex uint32) {
	b, _, _ := gdi32.NewProc("CreateSolidBrush").Call(color(hex))
	if b == 0 {
		return
	}
	defer gdi32.NewProc("DeleteObject").Call(b)
	user32.NewProc("FillRect").Call(c.dc, uintptr(unsafe.Pointer(&r)), b)
}
func (c uiCanvas) rounded(r uiRect, radius int, hex uint32) {
	b, _, _ := gdi32.NewProc("CreateSolidBrush").Call(color(hex))
	if b == 0 {
		return
	}
	defer gdi32.NewProc("DeleteObject").Call(b)
	selectObject := gdi32.NewProc("SelectObject")
	old, _, _ := selectObject.Call(c.dc, b)
	pen, _, _ := gdi32.NewProc("GetStockObject").Call(8)
	oldPen, _, _ := selectObject.Call(c.dc, pen)
	gdi32.NewProc("RoundRect").Call(c.dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(c.px(radius)), uintptr(c.px(radius)))
	selectObject.Call(c.dc, oldPen)
	selectObject.Call(c.dc, old)
}
func (c uiCanvas) text(r uiRect, s string, size, weight int, hex uint32) {
	font, _, _ := gdi32.NewProc("CreateFontW").Call(uintptr(-c.px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf("Segoe UI"))))
	if font != 0 {
		old, _, _ := gdi32.NewProc("SelectObject").Call(c.dc, font)
		defer gdi32.NewProc("DeleteObject").Call(font)
		defer gdi32.NewProc("SelectObject").Call(c.dc, old)
	}
	gdi32.NewProc("SetBkMode").Call(c.dc, 1)
	gdi32.NewProc("SetTextColor").Call(c.dc, color(hex))
	flags := uintptr(0x20 | 0x04 | 0x800 | 0x8000) // single line, centered vertically, literal ampersands, ellipsis
	user32.NewProc("DrawTextW").Call(c.dc, uintptr(unsafe.Pointer(utf(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}

const (
	uiBackground uint32 = 0xf4f7fa
	uiInk        uint32 = 0x14283b
	uiMuted      uint32 = 0x536779
	uiAccent     uint32 = 0x087d82
	uiBorder     uint32 = 0xdce5eb
)

func (c uiCanvas) render(cfg Config, stage int, icon uintptr) {
	c.fill(c.rect(0, 0, 380, 150), uiBackground)
	if icon != 0 {
		user32.NewProc("DrawIconEx").Call(c.dc, uintptr(c.px(24)), uintptr(c.px(23)), icon, uintptr(c.px(40)), uintptr(c.px(40)), 0, 0, 3)
	}
	c.text(c.rect(78, 20, 278, 29), "S3Drive", 24, 600, uiInk)
	c.text(c.rect(79, 49, 277, 20), "Connecting drive "+cfg.Drive, 14, 400, uiMuted)
	c.text(c.rect(24, 82, 332, 24), stageTitles[stage], 14, 400, uiInk)
	c.rounded(c.rect(24, 118, 332, 6), 6, uiBorder)
	c.rounded(c.rect(24, 118, 332*(stage+1)/(stageMount+2), 6), 6, uiAccent)
}

// The status window closes automatically when the drive is ready.
func progressWindow(cfg Config) (func(int), func()) {
	updates := make(chan int, 8)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		// System-DPI awareness provides sharp text and correctly scaled controls.
		dpi := 96
		setDPI := user32.NewProc("SetThreadDpiAwarenessContext")
		if setDPI.Find() == nil {
			old, _, _ := setDPI.Call(^uintptr(1)) // DPI_AWARENESS_CONTEXT_SYSTEM_AWARE
			if old != 0 {
				defer setDPI.Call(old)
			}
		}
		getDPI := user32.NewProc("GetDpiForSystem")
		if getDPI.Find() == nil {
			if v, _, _ := getDPI.Call(); v != 0 {
				dpi = int(v)
			}
		}
		scale := uiCanvas{dpi: dpi}
		stage, hidden := stageSoftware, false
		instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
		icon, _, _ := user32.NewProc("LoadIconW").Call(instance, 1)
		cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
		def := user32.NewProc("DefWindowProcW")
		show := user32.NewProc("ShowWindow")
		callback := syscall.NewCallback(func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
			switch msg {
			case 0x14: // WM_ERASEBKGND: paint the whole client area ourselves.
				return 1
			case 0x0f: // WM_PAINT
				var ps paintStruct
				dc, _, _ := user32.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
				if dc != 0 {
					uiCanvas{dc: dc, dpi: dpi}.render(cfg, stage, icon)
				}
				user32.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
				return 0
			case 0x10: // WM_CLOSE
				hidden = true
				return 0
			}
			v, _, _ := def.Call(hwnd, uintptr(msg), wParam, lParam)
			return v
		})
		name := utf("S3DriveStatusWindow")
		wc := windowClass{Proc: callback, Instance: instance, Icon: icon, SmallIcon: icon, Cursor: cursor, Name: name}
		wc.Size = uint32(unsafe.Sizeof(wc))
		atom, _, _ := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			return
		}
		defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(name)), instance)
		const style = 0x00c00000 // caption only; no interactive window controls
		r := scale.rect(0, 0, 380, 150)
		user32.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
		w, h := r.Right-r.Left, r.Bottom-r.Top
		var work uiRect
		ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
		if ok == 0 {
			work.Right = 1280
			work.Bottom = 720
		}
		x, y := work.Left+(work.Right-work.Left-w)/2, work.Top+(work.Bottom-work.Top-h)/2
		create := user32.NewProc("CreateWindowExW")
		hwnd, _, _ := create.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf("S3Drive"))), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instance, 0)
		if hwnd == 0 {
			return
		}
		defer user32.NewProc("DestroyWindow").Call(hwnd)
		show.Call(hwnd, 5)
		user32.NewProc("UpdateWindow").Call(hwnd)
		peek := user32.NewProc("PeekMessageW")
		translate := user32.NewProc("TranslateMessage")
		dispatch := user32.NewProc("DispatchMessageW")
		ticker := time.NewTicker(30 * time.Millisecond)
		defer ticker.Stop()
		for !hidden {
			select {
			case <-stop:
				return
			case v := <-updates:
				if v >= stageUpdate && v <= stageMount {
					stage = v
					user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
				}
			case <-ticker.C:
				var m winMsg
				for !hidden {
					n, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 1)
					if n == 0 {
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
	var once sync.Once
	return func(stage int) {
		select {
		case updates <- stage:
		case <-done:
		default:
		}
	}, func() { once.Do(func() { close(stop); <-done }) }
}
