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

type rect struct{ left, top, right, bottom int32 }

var (
	foreground      = user32.NewProc("GetForegroundWindow")
	shiftKey        = user32.NewProc("GetAsyncKeyState")
	windowPID       = user32.NewProc("GetWindowThreadProcessId")
	clientRect      = user32.NewProc("GetClientRect")
	toScreen        = user32.NewProc("ClientToScreen")
	cursorPos       = user32.NewProc("GetCursorPos")
	peekMessage     = user32.NewProc("PeekMessageW")
	dispatchMessage = user32.NewProc("DispatchMessageW")
	windowStyle     = user32.NewProc("GetWindowLongW")
	setPosition     = user32.NewProc("SetWindowPos")
	setDPIContext   = user32.NewProc("SetThreadDpiAwarenessContext")
	windowDPI       = user32.NewProc("GetDpiForWindow")
	monitorFromRect = user32.NewProc("MonitorFromRect")
	getMonitorInfo  = user32.NewProc("GetMonitorInfoW")
	textExtent      = gdi32.NewProc("GetTextExtentExPointW")
)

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
	p.visible = p.visibleClient()
	p.slot, p.card = h.match(p.width, p.height, int(p.cursor.x-p.origin.x), int(p.cursor.y-p.origin.y))
	if p.slot < 0 || h.cards[p.slot] == "" {
		return p, false
	}
	return p, !p.visible.Empty()
}

func hoverFont(size int, serif bool) uintptr {
	name := "Trebuchet MS"
	if serif {
		name = "Georgia"
	}
	fontName, _ := syscall.UTF16PtrFromString(name)
	font, _, _ := gdi32.NewProc("CreateFontW").Call(uintptr(-size), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(fontName)))
	return font
}

// Measure with the actual selected font. Line length in characters alone
// cannot account for proportional glyphs, accents or Windows font fallback.
func wrapHover(window uintptr, panel hoverPanel, text string) []string {
	dc, _, _ := user32.NewProc("GetDC").Call(window)
	defer user32.NewProc("ReleaseDC").Call(window, dc)
	font := hoverFont(panel.px(18), false)
	defer gdi32.NewProc("DeleteObject").Call(font)
	selectObject := gdi32.NewProc("SelectObject")
	old, _, _ := selectObject.Call(dc, font)
	defer selectObject.Call(dc, old)
	width := panel.px(414) - 2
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

// Create the popup on the cursor's monitor while the game is in front.
// A hidden window retained through a fullscreen switch can stay behind
// the game even after SetWindowPos reports success.
func newHoverWindow(cursor point) uintptr {
	class, _ := syscall.UTF16PtrFromString("STATIC")
	const noActivateLayeredTransparentTool = 0x08000000 | 0x80000 | 0x20 | 0x80
	const topmost = 0x08
	const popupBitmap = 0x80000000 | 0x0e
	window, _, err := user32.NewProc("CreateWindowExW").Call(noActivateLayeredTransparentTool|topmost,
		uintptr(unsafe.Pointer(class)), 0, popupBitmap, uintptr(cursor.x), uintptr(cursor.y), 1, 1, 0, 0, 0, 0)
	if window == 0 {
		debuglog.Warn("hover", "Could not create forecast window: %v", err)
		return 0
	}
	if ok, _, err := user32.NewProc("SetLayeredWindowAttributes").Call(window, 0, 255, 1); ok == 0 {
		debuglog.Warn("hover", "Could not configure forecast window: %v", err)
		user32.NewProc("DestroyWindow").Call(window)
		return 0
	}
	return window
}

func closeHoverWindow(window uintptr) {
	// A STATIC control leaves ownership of its last bitmap with the caller.
	const setImage = 0x172
	bitmap, _, _ := user32.NewProc("SendMessageW").Call(window, setImage, 0, 0)
	user32.NewProc("DestroyWindow").Call(window)
	if bitmap != 0 {
		gdi32.NewProc("DeleteObject").Call(bitmap)
	}
}

func hoverTopmost(window uintptr) bool {
	const exStyle = ^uintptr(19) // GWL_EXSTYLE
	style, _, _ := windowStyle.Call(window, exStyle)
	return style&0x08 != 0
}

func showHover(window uintptr, p hoverPosition, area image.Rectangle) error {
	const noActivateShow = 0x10 | 0x40
	const noZOrder = 0x04
	const topmost = ^uintptr(0) // HWND_TOPMOST
	flags := uintptr(noActivateShow)
	// Repositioning an already-topmost popup can demote it in borderless
	// mode. Change stacking order only if the game took it away.
	if hoverTopmost(window) {
		flags |= noZOrder
	}
	x, y := int(p.origin.x)+area.Min.X, int(p.origin.y)+area.Min.Y
	ok, _, err := setPosition.Call(window, topmost, uintptr(x), uintptr(y), uintptr(area.Dx()), uintptr(area.Dy()), flags)
	if ok == 0 {
		return err
	}
	return nil
}

type hoverLayer struct {
	window uintptr
	label  hoverLabel
}

type hoverOverlay struct {
	layers   []hoverLayer
	sheet    hoverView
	forecast string
	card     image.Rectangle
	started  time.Time
}

func (o *hoverOverlay) close() {
	for _, layer := range o.layers {
		closeHoverWindow(layer.window)
	}
	*o = hoverOverlay{}
}

func (o *hoverOverlay) resize(count int, cursor point) bool {
	for len(o.layers) > count {
		i := len(o.layers) - 1
		closeHoverWindow(o.layers[i].window)
		o.layers = o.layers[:i]
	}
	for len(o.layers) < count {
		w := newHoverWindow(cursor)
		if w == 0 {
			return false
		}
		o.layers = append(o.layers, hoverLayer{window: w})
	}
	return true
}

func (o *hoverOverlay) showLabels(p hoverPosition, h *hoverHand, elapsed time.Duration) bool {
	if o.forecast != "" {
		o.close()
	}
	labels := h.labels(p)
	if !o.resize(len(labels), p.cursor) {
		return false
	}
	for i, label := range labels {
		if s := label.target.schedule; s != nil {
			_, _, pages := s.page(label.area.Dy(), 0)
			label.pageIndex = int(elapsed/(3*time.Second)) % pages
		}
		layer := &o.layers[i]
		if layer.label == label && hoverTopmost(layer.window) {
			continue
		}
		if layer.label != label && !paintLabel(layer.window, label) {
			return false
		}
		if err := showHover(layer.window, p, label.area); err != nil {
			debuglog.Warn("hover", "Could not show combat text: %v", err)
			return false
		}
		if layer.label.area.Empty() {
			debuglog.Debug("hover", "slot=%d client=%dx%d label=%v topmost=%t", p.slot+1, p.width, p.height, label.area, hoverTopmost(layer.window))
		}
		layer.label = label
	}
	return true
}

func (o *hoverOverlay) showDetails(p hoverPosition, h *hoverHand, now time.Time) bool {
	if o.forecast == "" {
		o.close()
	}
	if !o.resize(1, p.cursor) {
		return false
	}
	w := o.layers[0].window
	changed := o.forecast != h.cards[p.slot]
	if changed {
		o.started = now
	}
	if changed || o.card != p.card {
		next := detailView(w, p, h)
		if next.area.Empty() {
			return false
		}
		changed = changed || next.area != o.sheet.area
		next.pageIndex = o.sheet.pageIndex
		o.sheet, o.card, o.forecast = next, p.card, h.cards[p.slot]
	}
	page := int(now.Sub(o.started)/(5*time.Second)) % o.sheet.pages
	if changed || o.sheet.pageIndex != page {
		o.sheet.pageIndex = page
		if !paintHover(w, o.sheet) {
			return false
		}
	} else if hoverTopmost(w) {
		return true
	}
	if err := showHover(w, p, o.sheet.area); err != nil {
		debuglog.Warn("hover", "Could not show forecast details: %v", err)
		return false
	}
	return true
}

func runHover(data *hoverData) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer enablePerMonitorDPI()()
	var overlay hoverOverlay
	var battle battleOverlay
	var anchor hoverPosition
	var since time.Time
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for now := range ticker.C {
		var msg [8]uintptr
		for {
			ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if ok == 0 {
				break
			}
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
		h := data.Load()
		p, ok := findHover(h)
		// A result can extend over a card on a small client. Keep the
		// open sheet usable until the pointer actually leaves it.
		if ok && h.report != nil && battle.duel == h.report.id && image.Pt(int(p.cursor.x-p.origin.x), int(p.cursor.y-p.origin.y)).In(battle.view.area) {
			p.slot, p.card, ok = -1, image.Rectangle{}, false
		}
		if !ok && !p.visible.Empty() && h.report != nil && p.width >= 320 && p.height >= 240 {
			overlay.close()
			anchor, since = p, now
			if !battle.show(p, h, now) {
				battle.close()
			}
			continue
		}
		battle.close()
		if !ok || !p.sameTarget(anchor) {
			overlay.close()
			anchor, since = p, now
			continue
		}
		if now.Sub(since) < 250*time.Millisecond {
			continue
		}
		key, _, _ := shiftKey.Call(0x10)
		if key&0x8000 != 0 {
			ok = overlay.showDetails(p, h, now)
		} else {
			ok = overlay.showLabels(p, h, now.Sub(since))
		}
		if !ok {
			overlay.close()
			since = now
		}
	}
}
