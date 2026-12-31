package main

import (
	"image"
	"runtime"
	"testing"
	"time"

	"wizoracle/internal/combatlog"
)

func TestBattleHoverLine(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer enablePerMonitorDPI()()
	s := reportSnapshot()
	s.Duel.PhaseName = "Planning"
	cast := combatlog.Event{Kind: combatlog.EventCast, DuelID: 99, Round: 3, CasterGID: 2, SpellName: "Minotaur - T03 - B", Source: combatlog.SourceClientLog}
	hit := cast
	hit.Kind, hit.TargetGID, hit.ObservedAmount = combatlog.EventDamage, 1, 152
	second := hit
	second.ObservedAmount = 729
	var j battleJournal
	now := time.Now()
	j.observe(s, []combatlog.Event{cast, hit, cast, hit, second}, now)
	pass := cast
	pass.Kind, pass.SpellName, pass.Round = combatlog.EventPass, "", cast.Round+1
	j.record([]combatlog.Event{pass}, now)
	var controls combatControls
	empty := controls.hover(7, nil, s, nil)
	if empty == nil || len(empty.cards) != 0 {
		t.Fatal("empty hand disabled planning hover")
	}
	empty.setBounds(1440, 900, nil)
	h := withReport(7, empty, j.report(s, nil, nil))
	h.frames = map[uint64]image.Rectangle{2: image.Rect(100, 0, 233, 75)}
	p := hoverPosition{width: 1440, height: 900, slot: -1, visible: image.Rectangle{Max: h.size}, cursor: point{120, 30}}
	var o battleOverlay
	defer o.close()
	if !o.show(p, h, now) || len(o.layers) != 1 || !hoverTopmost(o.layers[0].window) || o.previous[0].text != "Minotaur  ·  881 to you" {
		t.Fatal(o.previous)
	}
	if got := h.battleLabels(p, seatRings{}, now, true); len(got) != 1 || got[0].text != "1,033 to you this fight" {
		t.Fatal(got)
	}
	p.cursor = point{600, 200}
	if !o.show(p, h, now) || len(o.layers) != 1 || o.previous[0].text != "881 to you" {
		t.Fatal("missing compact result", o.previous)
	}
	tab := o.previous[0].area
	if tab.Dy() > 24 || tab.Dx() > 80 || tab.Min.X < h.frames[2].Max.X-3 {
		t.Fatal("oversized or misplaced", tab)
	}
	p.cursor = point{int32(tab.Min.X + 3), int32(tab.Min.Y + 3)}
	if !o.show(p, h, now) || len(o.layers) != 1 || o.previous[0].text != "Minotaur  ·  881 to you" {
		t.Fatal("tab hover", o.previous)
	}
}
