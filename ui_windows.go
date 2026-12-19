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
	stageSoftware = iota
	stageDriver
	stageAccess
	stageMount
	stageReady
)

var stageTitles = [...]string{"Checking required software", "Preparing Windows filesystem driver", "Checking bucket access", "Mounting your drive", "Drive connected"}
var stageDetails = [...]string{"Downloading verified dependencies if needed.", "Approve the Windows installation prompt if requested.", "Verifying your credentials and network connection.", "Preparing your files in File Explorer.", "Your files are available in File Explorer."}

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
type drawItem struct {
	Type, ID, Item, Action, State uint32
	Window, DC                    uintptr
	Rect                          uiRect
	Data                          uintptr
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
func (c uiCanvas) text(r uiRect, s string, size, weight int, hex uint32, center bool) {
	font, _, _ := gdi32.NewProc("CreateFontW").Call(uintptr(-c.px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf("Segoe UI"))))
	if font != 0 {
		old, _, _ := gdi32.NewProc("SelectObject").Call(c.dc, font)
		defer gdi32.NewProc("DeleteObject").Call(font)
		defer gdi32.NewProc("SelectObject").Call(c.dc, old)
	}
	gdi32.NewProc("SetBkMode").Call(c.dc, 1)
	gdi32.NewProc("SetTextColor").Call(c.dc, color(hex))
	flags := uintptr(0x20 | 0x04 | 0x800 | 0x8000) // single line, centered vertically, literal ampersands, ellipsis
	if center {
		flags |= 1
	}
	user32.NewProc("DrawTextW").Call(c.dc, uintptr(unsafe.Pointer(utf(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}

const (
	uiBackground uint32 = 0xf4f7fa
	uiInk        uint32 = 0x14283b
	uiMuted      uint32 = 0x536779
	uiAccent     uint32 = 0x087d82
	uiBorder     uint32 = 0xdce5eb
	uiWhite      uint32 = 0xffffff
)

func (c uiCanvas) render(cfg Config, stage int, icon uintptr) {
	c.fill(c.rect(0, 0, 520, 438), uiBackground)
	if icon != 0 {
		user32.NewProc("DrawIconEx").Call(c.dc, uintptr(c.px(24)), uintptr(c.px(22)), icon, uintptr(c.px(46)), uintptr(c.px(46)), 0, 0, 3)
	}
	c.text(c.rect(82, 20, 410, 30), "S3Drive", 26, 600, uiInk, false)
	c.text(c.rect(83, 51, 410, 22), "Cloud storage, right in File Explorer", 14, 400, uiMuted, false)
	c.rounded(c.rect(24, 92, 472, 91), 16, uiBorder)
	c.rounded(c.rect(25, 93, 470, 89), 15, uiWhite)
	c.rounded(c.rect(38, 109, 66, 56), 12, 0xe0f3f2)
	c.text(c.rect(38, 109, 66, 56), cfg.Drive, 26, 600, uiAccent, true)
	c.text(c.rect(119, 103, 360, 21), "S3 BUCKET", 11, 600, uiMuted, false)
	c.text(c.rect(119, 124, 360, 27), cfg.Bucket, 20, 600, uiInk, false)
	access := "Read-only access"
	if cfg.ReadOnly != nil && !*cfg.ReadOnly {
		access = "Read & write access"
	}
	c.text(c.rect(119, 151, 360, 22), access, 13, 400, uiMuted, false)
	c.text(c.rect(24, 198, 472, 28), stageTitles[stage], 20, 600, uiInk, false)
	c.text(c.rect(24, 227, 472, 24), stageDetails[stage], 13, 400, uiMuted, false)
	c.rounded(c.rect(24, 264, 472, 7), 7, uiBorder)
	width := 472 * stage / stageReady
	if width > 0 {
		c.rounded(c.rect(24, 264, width, 7), 7, uiAccent)
	}
	labels := []string{"Software", "Driver", "Bucket access", "Mount"}
	for i, label := range labels {
		x := 24 + i*118
		dot := uiBorder
		ink := uiMuted
		mark := string(rune('1' + i))
		if i < stage {
			dot = uiAccent
			ink = uiInk
			mark = "✓"
		} else if i == stage {
			dot = 0xb6e5e3
			ink = uiAccent
		}
		c.rounded(c.rect(x, 289, 24, 24), 24, dot)
		markColor := uiInk
		if i < stage {
			markColor = uiWhite
		}
		c.text(c.rect(x, 289, 24, 24), mark, 13, 600, markColor, true)
		c.text(c.rect(x, 319, 118, 20), label, 13, 500, ink, false)
	}
	c.fill(c.rect(24, 355, 472, 1), uiBorder)
	footer := "You can hide this window while connecting."
	if stage == stageReady {
		footer = "Hiding this window keeps the drive mounted."
	}
	c.text(c.rect(24, 368, 472, 20), footer, 13, 400, uiMuted, false)
}

func (c uiCanvas) button(d *drawItem, title string, primary bool) {
	bg, fg := uint32(uiWhite), uint32(uiInk)
	if primary {
		bg, fg = uiAccent, uiWhite
	}
	if d.State&1 != 0 {
		if primary {
			bg = 0x06666a
		} else {
			bg = 0xe3ebef
		}
	}
	c.fill(d.Rect, uiBackground)
	c.rounded(d.Rect, 9, uiBorder)
	inner := d.Rect
	inner.Left++
	inner.Top++
	inner.Right--
	inner.Bottom--
	c.rounded(inner, 8, bg)
	c.text(d.Rect, title, 14, 600, fg, true)
	if d.State&0x10 != 0 {
		r := d.Rect
		r.Left += 3
		r.Top += 3
		r.Right -= 3
		r.Bottom -= 3
		user32.NewProc("DrawFocusRect").Call(c.dc, uintptr(unsafe.Pointer(&r)))
	}
}

// Closing or hiding this window never terminates the mount process.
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
		var openButton uintptr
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
			case 0x2b: // WM_DRAWITEM: native keyboard-accessible owner-drawn buttons.
				if lParam != 0 {
					var item drawItem
					read, _, _ := kernel32.NewProc("ReadProcessMemory").Call(^uintptr(0), lParam, uintptr(unsafe.Pointer(&item)), unsafe.Sizeof(item), 0)
					if read == 0 {
						break
					}
					d := &item
					title := "Hide window"
					if d.ID == 101 {
						title = "Open drive"
					}
					uiCanvas{dc: d.DC, dpi: dpi}.button(d, title, d.ID == 101)
					return 1
				}
			case 0x111: // WM_COMMAND
				if wParam>>16 == 0 {
					switch wParam & 0xffff {
					case 101:
						if stage == stageReady {
							openDrive(cfg.Drive)
						}
						return 0
					case 102:
						hidden = true
						return 0
					}
				}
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
		const style = 0x02ca0000 // clip children, caption, system menu, minimize button; fixed size
		r := scale.rect(0, 0, 520, 438)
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
		makeButton := func(id, x int, title string) uintptr {
			b, _, _ := create.Call(0, uintptr(unsafe.Pointer(utf("BUTTON"))), uintptr(unsafe.Pointer(utf(title))), 0x4001000b, uintptr(scale.px(x)), uintptr(scale.px(394)), uintptr(scale.px(116)), uintptr(scale.px(32)), hwnd, uintptr(id), instance, 0)
			return b
		}
		openButton = makeButton(101, 380, "Open drive")
		hideButton := makeButton(102, 254, "Hide window")
		show.Call(hideButton, 5)
		show.Call(hwnd, 5)
		user32.NewProc("UpdateWindow").Call(hwnd)
		peek := user32.NewProc("PeekMessageW")
		dialog := user32.NewProc("IsDialogMessageW")
		translate := user32.NewProc("TranslateMessage")
		dispatch := user32.NewProc("DispatchMessageW")
		ticker := time.NewTicker(30 * time.Millisecond)
		defer ticker.Stop()
		for !hidden {
			select {
			case <-stop:
				return
			case v := <-updates:
				if v >= stageSoftware && v <= stageReady {
					stage = v
					if v == stageReady {
						show.Call(openButton, 5)
					}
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
					handled, _, _ := dialog.Call(hwnd, uintptr(unsafe.Pointer(&m)))
					if handled == 0 {
						translate.Call(uintptr(unsafe.Pointer(&m)))
						dispatch.Call(uintptr(unsafe.Pointer(&m)))
					}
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
