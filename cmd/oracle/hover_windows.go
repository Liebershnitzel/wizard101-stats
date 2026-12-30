package main

import (
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var gdi32 = syscall.NewLazyDLL("gdi32.dll")

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }

var (
	foreground      = user32.NewProc("GetForegroundWindow")
	windowPID       = user32.NewProc("GetWindowThreadProcessId")
	clientRect      = user32.NewProc("GetClientRect")
	toScreen        = user32.NewProc("ClientToScreen")
	cursorPos       = user32.NewProc("GetCursorPos")
	peekMessage     = user32.NewProc("PeekMessageW")
	dispatchMessage = user32.NewProc("DispatchMessageW")
	showWindow      = user32.NewProc("ShowWindow")
)

type hoverPosition struct {
	window              uintptr
	origin, cursor      point
	width, height, slot int
}

func findHover(h *hoverHand) (hoverPosition, bool) {
	if h == nil {
		return hoverPosition{}, false
	}
	w, _, _ := foreground.Call()
	var pid uint32
	windowPID.Call(w, uintptr(unsafe.Pointer(&pid)))
	if w == 0 || h.pid != pid {
		return hoverPosition{}, false
	}
	var r rect
	p := hoverPosition{window: w}
	clientRect.Call(w, uintptr(unsafe.Pointer(&r)))
	toScreen.Call(w, uintptr(unsafe.Pointer(&p.origin)))
	cursorPos.Call(uintptr(unsafe.Pointer(&p.cursor)))
	p.width, p.height = int(r.right), int(r.bottom)
	p.slot = handSlot(p.width, p.height, int(p.cursor.x-p.origin.x), int(p.cursor.y-p.origin.y), len(h.cards))
	return p, p.slot >= 0 && h.cards[p.slot] != ""
}

// Draw into a private bitmap so the HUD can be a standard, click-through
// STATIC popup. No hooks, input handling or game rendering changes.
func paintHover(window uintptr, text string, width, height int) {
	dc, _, _ := user32.NewProc("GetDC").Call(window)
	defer user32.NewProc("ReleaseDC").Call(window, dc)
	mem, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(dc)
	defer gdi32.NewProc("DeleteDC").Call(mem)
	bitmap, _, _ := gdi32.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(width), uintptr(height))
	selectObject := gdi32.NewProc("SelectObject")
	old, _, _ := selectObject.Call(mem, bitmap)
	background, _, _ := gdi32.NewProc("CreateSolidBrush").Call(0x331c15)
	r := rect{0, 0, int32(width), int32(height)}
	user32.NewProc("FillRect").Call(mem, uintptr(unsafe.Pointer(&r)), background)
	deleteObject := gdi32.NewProc("DeleteObject")
	deleteObject.Call(background)
	gdi32.NewProc("SetBkMode").Call(mem, 1)
	fontName, _ := syscall.UTF16PtrFromString("Segoe UI")
	font, _, _ := gdi32.NewProc("CreateFontW").Call(18, 0, 0, 0, 550, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontName)))
	oldFont, _, _ := selectObject.Call(mem, font)
	for i, line := range strings.Split(text, "\n") {
		color := uintptr(0xfff4ed)
		if i == 0 {
			color = 0x77ccf4
		} else if i%2 == 0 {
			color = 0xb8ef91
		}
		gdi32.NewProc("SetTextColor").Call(mem, color)
		r.left, r.top, r.right = 14, int32(10+i*23), int32(width-12)
		ptr, _ := syscall.UTF16PtrFromString(line)
		const singleLineNoPrefixEllipsis = 0x20 | 0x800 | 0x8000
		user32.NewProc("DrawTextW").Call(mem, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), singleLineNoPrefixEllipsis)
	}
	selectObject.Call(mem, oldFont)
	deleteObject.Call(font)
	selectObject.Call(mem, old)
	const setImage = 0x172
	previous, _, _ := user32.NewProc("SendMessageW").Call(window, setImage, 0, bitmap)
	if previous != 0 {
		deleteObject.Call(previous)
	}
}

func runHover(data *hoverData) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	const noActivateLayeredTransparentTool = 0x08000000 | 0x80000 | 0x20 | 0x80
	const popupBitmap = 0x80000000 | 0x0e
	window, _, _ := user32.NewProc("CreateWindowExW").Call(noActivateLayeredTransparentTool, uintptr(unsafe.Pointer(class)), 0, popupBitmap, 0, 0, 0, 0, 0, 0, 0, 0)
	if window == 0 {
		return
	}
	user32.NewProc("SetLayeredWindowAttributes").Call(window, 0, 247, 2)
	var anchor hoverPosition
	var since time.Time
	var shown string
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for now := range ticker.C {
		var msg [8]uintptr // MSG on Win64
		for {
			ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if ok == 0 {
				break
			}
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
		h := data.Load()
		p, ok := findHover(h)
		dx, dy := p.cursor.x-anchor.cursor.x, p.cursor.y-anchor.cursor.y
		if !ok || p.slot != anchor.slot || p.window != anchor.window || p.origin != anchor.origin ||
			p.width != anchor.width || p.height != anchor.height || dx*dx+dy*dy > 36 {
			if shown != "" {
				showWindow.Call(window, 0)
				shown = ""
			}
			anchor, since = p, now
			continue
		}
		if now.Sub(since) < 650*time.Millisecond || shown == h.cards[p.slot] {
			continue
		}
		shown = h.cards[p.slot]
		width := min(480, p.width-20)
		height := min(p.height-20, 20+23*(1+strings.Count(shown, "\n")))
		x, y := int(p.origin.x)+10, int(p.origin.y)+10
		if p.cursor.x-p.origin.x < int32(p.width/2) {
			x += p.width - width - 20
		}
		if int(p.cursor.y) < y+height && int(p.cursor.y)+height+10 < int(p.origin.y)+p.height {
			y = int(p.cursor.y) + 10
		}
		paintHover(window, shown, width, height)
		const noActivateShow = 0x10 | 0x40
		user32.NewProc("SetWindowPos").Call(window, ^uintptr(0), uintptr(x), uintptr(y), uintptr(width), uintptr(height), noActivateShow)
	}
}
