package main

import (
	"image"
	"runtime"
	"strings"
	"testing"
)

func TestWindowsHoverFollowsCard(t *testing.T) {
	anchor := hoverPosition{
		window: 1, slot: 3, width: 1920, height: 1080, visible: image.Rect(0, 0, 1920, 1080),
		card: image.Rect(915, 470, 1005, 610), cursor: point{930, 520},
	}
	moved := anchor
	moved.cursor = point{975, 560}
	moved.card = anchor.card.Inset(-25)
	if !moved.sameTarget(anchor) {
		t.Fatal("movement on the same expanding card restarted the hover")
	}
	next := moved
	next.slot++
	if next.sameTarget(anchor) {
		t.Fatal("hover carried over to another slot")
	}
	next = moved
	next.window++
	if next.sameTarget(anchor) {
		t.Fatal("hover carried over to another window")
	}
	next = moved
	next.visible.Max.X = 1600
	if next.sameTarget(anchor) {
		t.Fatal("hover carried over to another display area")
	}
}

func TestWindowsHoverWindowLifecycle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer enablePerMonitorDPI()()

	// Exercise consecutive hovers without displaying a panel on the desktop.
	for i := 0; i < 2; i++ {
		window := newHoverWindow(point{100, 100})
		if window == 0 {
			t.Fatal("failed to create hover window")
		}
		if !hoverTopmost(window) {
			t.Error("forecast started below the topmost window group")
		}
		p := hoverPosition{visible: image.Rect(0, 0, 1440, 900), card: image.Rect(630, 400, 750, 540)}
		hand := &hoverHand{previews: []hoverPreview{{title: "Deer Knight", school: "Death", effects: "Forecast unavailable"}}}
		hand.cards = []string{"Slot 1\nDeath\nForecast unavailable"}
		paintHover(window, detailView(window, p, hand))
		const noMoveSizeActivate = 0x02 | 0x01 | 0x10
		const notTopmost = ^uintptr(1) // HWND_NOTOPMOST
		if ok, _, err := setPosition.Call(window, notTopmost, 0, 0, 0, 0, noMoveSizeActivate); ok == 0 {
			t.Errorf("demote hover window: %v", err)
		}
		if hoverTopmost(window) {
			t.Error("missed loss of topmost status on an unchanged forecast")
		}
		closeHoverWindow(window)
		if exists, _, _ := user32.NewProc("IsWindow").Call(window); exists != 0 {
			t.Error("forecast window survived the end of the hover")
		}
	}
}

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
