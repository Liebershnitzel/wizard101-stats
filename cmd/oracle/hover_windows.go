package main

import (
	"image"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"wizoracle/internal/debuglog"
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
	setPosition     = user32.NewProc("SetWindowPos")
	setDPIContext   = user32.NewProc("SetThreadDpiAwarenessContext")
	windowDPI       = user32.NewProc("GetDpiForWindow")
	monitorFromRect = user32.NewProc("MonitorFromRect")
	getMonitorInfo  = user32.NewProc("GetMonitorInfoW")
	textExtent      = gdi32.NewProc("GetTextExtentExPointW")
)

type hoverPosition struct {
	window              uintptr
	origin, cursor      point
	width, height, slot int
	card                image.Rectangle
	visible             image.Rectangle
}

// Measure dwell on the card, even when the pointer moves within it or
// Wizard101 animates its bounds. A display change starts a new hover.
func (p hoverPosition) sameTarget(other hoverPosition) bool {
	return p.window == other.window && p.slot == other.slot && p.origin == other.origin &&
		p.width == other.width && p.height == other.height && p.visible == other.visible
}

// Keep cursor, game client and HUD in the same coordinate space. Limit
// awareness to the locked HUD thread and support older Windows versions.
func enablePerMonitorDPI() func() {
	if setDPIContext.Find() == nil {
		for _, context := range []uintptr{^uintptr(3), ^uintptr(2)} { // per-monitor v2, v1
			if old, _, _ := setDPIContext.Call(context); old != 0 {
				return func() { setDPIContext.Call(old) }
			}
		}
	}
	return func() {}
}

func (p hoverPosition) visibleClient() image.Rectangle {
	client := image.Rect(0, 0, p.width, p.height)
	cursor := rect{p.cursor.x, p.cursor.y, p.cursor.x + 1, p.cursor.y + 1}
	monitor, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&cursor)), 0)
	var info struct {
		size         uint32
		screen, work rect
		flags        uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return client
	}
	r := info.screen
	screen := image.Rect(int(r.left), int(r.top), int(r.right), int(r.bottom))
	return client.Intersect(screen.Sub(image.Pt(int(p.origin.x), int(p.origin.y))))
}

func hoverDPI(window uintptr) int {
	if windowDPI.Find() == nil {
		if dpi, _, _ := windowDPI.Call(window); dpi != 0 {
			return int(dpi)
		}
	}
	return 96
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
	gotRect, _, _ := clientRect.Call(w, uintptr(unsafe.Pointer(&r)))
	gotOrigin, _, _ := toScreen.Call(w, uintptr(unsafe.Pointer(&p.origin)))
	gotCursor, _, _ := cursorPos.Call(uintptr(unsafe.Pointer(&p.cursor)))
	if gotRect == 0 || gotOrigin == 0 || gotCursor == 0 {
		return hoverPosition{}, false
	}
	p.width, p.height = int(r.right), int(r.bottom)
	p.slot, p.card = h.match(p.width, p.height, int(p.cursor.x-p.origin.x), int(p.cursor.y-p.origin.y))
	if p.slot < 0 || h.cards[p.slot] == "" {
		return p, false
	}
	p.visible = p.visibleClient()
	return p, !p.visible.Empty()
}

func hoverFont(pitch int) uintptr {
	fontName, _ := syscall.UTF16PtrFromString("Segoe UI")
	font, _, _ := gdi32.NewProc("CreateFontW").Call(uintptr(pitch*5/6), 0, 0, 0, 550, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontName)))
	return font
}

// Measure with the actual selected font. Line length in characters alone
// cannot account for proportional glyphs, accents or Windows font fallback.
func wrapHover(window uintptr, panel hoverPanel, text string) []string {
	dc, _, _ := user32.NewProc("GetDC").Call(window)
	defer user32.NewProc("ReleaseDC").Call(window, dc)
	font := hoverFont(panel.pitch)
	defer gdi32.NewProc("DeleteObject").Call(font)
	selectObject := gdi32.NewProc("SelectObject")
	old, _, _ := selectObject.Call(dc, font)
	defer selectObject.Call(dc, old)
	width := panel.area.Dx() - panel.pitch - 2
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		units := utf16.Encode([]rune(line))
		for len(units) > 0 {
			var fit int32
			var size point
			ok, _, _ := textExtent.Call(dc, uintptr(unsafe.Pointer(&units[0])), uintptr(len(units)), uintptr(width),
				uintptr(unsafe.Pointer(&fit)), 0, uintptr(unsafe.Pointer(&size)))
			if ok == 0 || fit <= 0 || int(fit) >= len(units) {
				lines = append(lines, string(utf16.Decode(units)))
				break
			}
			n := int(fit)
			for n > 0 && units[n] != ' ' {
				n--
			}
			if n == 0 {
				n = int(fit)
				if n > 1 && units[n-1] >= 0xd800 && units[n-1] <= 0xdbff {
					n--
				}
			}
			lines = append(lines, string(utf16.Decode(units[:n])))
			units = units[n:]
			for len(units) > 0 && units[0] == ' ' {
				units = units[1:]
			}
		}
	}
	return lines
}

// Draw into a private bitmap so the HUD can be a standard, click-through
// STATIC popup. No hooks, input handling or game rendering changes.
func paintHover(window uintptr, text string, width, height, pitch int) {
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
	font := hoverFont(pitch)
	oldFont, _, _ := selectObject.Call(mem, font)
	for i, line := range strings.Split(text, "\n") {
		color := uintptr(0xe7d2be)
		switch {
		case i == 0:
			color = 0x77ccf4
		case strings.HasPrefix(line, "Normal "):
			color = 0xb8ef91
		case strings.HasPrefix(line, "Crit "), strings.HasPrefix(line, "All crit "):
			color = 0xffce98
		case strings.Contains(line, " HP  •"), strings.HasPrefix(line, "Known effects"):
			color = 0xfff4ed
		}
		gdi32.NewProc("SetTextColor").Call(mem, color)
		r.left, r.top, r.right = int32(pitch/2), int32(pitch/2+i*pitch), int32(width-pitch/2)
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
	restoreDPI := enablePerMonitorDPI()
	defer restoreDPI()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	const noActivateLayeredTransparentTool = 0x08000000 | 0x80000 | 0x20 | 0x80
	const popupBitmap = 0x80000000 | 0x0e
	window, _, err := user32.NewProc("CreateWindowExW").Call(noActivateLayeredTransparentTool, uintptr(unsafe.Pointer(class)), 0, popupBitmap, 0, 0, 0, 0, 0, 0, 0, 0)
	if window == 0 {
		debuglog.Warn("hover", "Could not create forecast window: %v", err)
		return
	}
	defer user32.NewProc("DestroyWindow").Call(window)
	if ok, _, err := user32.NewProc("SetLayeredWindowAttributes").Call(window, 0, 247, 2); ok == 0 {
		debuglog.Warn("hover", "Could not configure forecast window: %v", err)
		return
	}
	var anchor hoverPosition
	var since time.Time
	var shown, forecast string
	var panel hoverPanel
	var dpi int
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
		if !ok || !p.sameTarget(anchor) {
			if shown != "" {
				showWindow.Call(window, 0)
				shown = ""
			}
			forecast = ""
			anchor, since = p, now
			continue
		}
		elapsed := now.Sub(since) - 250*time.Millisecond
		if elapsed < 0 {
			continue
		}
		text := h.cards[p.slot]
		if forecast == "" {
			// Query our own per-monitor-aware popup on the cursor's display,
			// independent of the game's DPI-awareness mode.
			const noActivateNoZOrder = 0x10 | 0x04
			setPosition.Call(window, 0, uintptr(p.cursor.x), uintptr(p.cursor.y), 1, 1, noActivateNoZOrder)
		}
		currentDPI := hoverDPI(window)
		if forecast != text || dpi != currentDPI || p.card != anchor.card {
			anchor = p
			dpi = currentDPI
			panel = panelLayout(p.visible, p.card, dpi, 1+strings.Count(text, "\n"))
			if panel.area.Empty() {
				showWindow.Call(window, 0)
				shown, forecast = "", ""
				continue
			}
			panel.setLines(wrapHover(window, panel, text))
			forecast = text
			shown = ""
		}
		page := panel.page(int(elapsed / (5 * time.Second)))
		if shown == page {
			continue
		}
		width, height := panel.area.Dx(), panel.area.Dy()
		x, y := int(p.origin.x)+panel.area.Min.X, int(p.origin.y)+panel.area.Min.Y
		paintHover(window, page, width, height, panel.pitch)
		const noActivateShow = 0x10 | 0x40
		if ok, _, err := setPosition.Call(window, ^uintptr(0), uintptr(x), uintptr(y), uintptr(width), uintptr(height), noActivateShow); ok == 0 {
			debuglog.Warn("hover", "Could not show forecast window: %v", err)
			since = now
			continue
		}
		shown = page
	}
}
