package main

import (
	"image"
	"runtime"
	"strings"
	"testing"
)

func TestWindowsHoverWrapping(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	restore := enablePerMonitorDPI()
	defer restore()
	// A negative window origin is common on secondary monitors and when
	// dragging a game window partly off the screen.
	p := hoverPosition{origin: point{-200, -150}, cursor: point{2, 2}, width: 640, height: 480}
	if got := p.visibleClient(); got.Min != image.Pt(200, 150) || !image.Pt(202, 152).In(got) {
		t.Fatalf("incorrect visible portion of client: %v", got)
	}
	text := strings.Repeat("Critical 7,100–8,000 → 1,200 HP ×1.45 ", 6) + strings.Repeat("W", 95)
	for _, dpi := range []int{96, 144, 192, 288, 384} {
		panel := panelLayout(image.Rect(0, 0, 3840, 2160), image.Rect(1800, 940, 2050, 1220), dpi, 6)
		lines := wrapHover(0, panel, text)
		if len(lines) < 2 || strings.ReplaceAll(strings.Join(lines, ""), " ", "") != strings.ReplaceAll(text, " ", "") {
			t.Fatalf("lost text or failed to measure at %d DPI: %v", dpi, lines)
		}
		for _, line := range lines {
			if len(wrapHover(0, panel, line)) != 1 {
				t.Fatalf("line overflow at %d DPI: %s", dpi, line)
			}
		}
	}
}
