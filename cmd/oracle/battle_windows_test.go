package main

import (
	"image"
	"runtime"
	"testing"
	"time"
	"wizoracle/internal/combatlog"
)

func TestBattleHoverNavigation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer enablePerMonitorDPI()()
	s := reportSnapshot()
	ev := combatlog.Event{Kind: combatlog.EventCast, Source: combatlog.SourceClientLog, DuelID: 99, CasterGID: 2, Round: 3, SpellName: "Minotaur"}
	var j battleJournal
	j.observe(s, []combatlog.Event{ev}, nil)
	ev.SpellName = "Feint"
	j.observe(s, []combatlog.Event{ev}, nil)
	h := withReport(7, nil, j.report(s, builtInDemoSpellDB(), nil, nil))
	h.size = image.Pt(1440, 900)
	h.frames = map[uint64]image.Rectangle{2: image.Rect(100, 0, 233, 75)}
	p := hoverPosition{width: 1440, height: 900, slot: -1, visible: image.Rect(0, 0, 1440, 900)}
	var overlay battleOverlay
	defer overlay.close()
	now := time.Now()
	hover := func(pt image.Point) {
		p.cursor = point{int32(pt.X), int32(pt.Y)}
		for i := 0; i < 2; i++ {
			now = now.Add(350 * time.Millisecond)
			if !overlay.show(p, h, now) {
				t.Fatalf("hover failed at %v", pt)
			}
		}
	}
	hover(h.battleTabs(p)[0].area.Min.Add(image.Pt(10, 10)))
	if overlay.view.title != "Feint" || !hoverTopmost(overlay.detail.layers[0].window) {
		t.Fatal(overlay.view)
	}
	v := overlay.view
	hover(v.area.Min.Add(image.Pt(v.px(415), v.px(25))))
	if overlay.view.title != "Minotaur" {
		t.Fatal("failed to select older cast", overlay.view)
	}
	v = overlay.view
	hover(image.Pt(v.area.Min.X+v.px(135), v.area.Max.Y-v.px(20)))
	if overlay.view.section != mathSection || overlay.view.index != 1 {
		t.Fatal("lost cast during math navigation", overlay.view)
	}
	hover(image.Pt(1000, 600))
	if len(overlay.detail.layers) != 0 {
		t.Fatal("stale detail")
	}
	h.report.until = now
	if overlay.show(p, h, now) {
		t.Fatal("recap survived its expiry")
	}
}
