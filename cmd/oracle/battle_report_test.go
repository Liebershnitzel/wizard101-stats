package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
)

func reportSnapshot() *duel.Snapshot {
	return &duel.Snapshot{LocalPlayerGID: 1, Duel: &duel.Duel{DuelID: 99, Round: 3, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 1, Name: "Wizard", IsPlayer: true, HP: 620, MaxHP: 1000, SubCircle: 4},
		{GID: 2, Name: "Hunter", TeamID: 1, HP: 100, MaxHP: 100},
		{GID: 3, Name: "Hunter", TeamID: 1, HP: 120, MaxHP: 120, SubCircle: 1},
	}}}
}

func TestBattleCastOccurrencesAndTotals(t *testing.T) {
	s := reportSnapshot()
	var j battleJournal
	ev := combatlog.Event{Kind: combatlog.EventCast, Source: combatlog.SourceClientLog, DuelID: 99, CasterGID: 2, Round: 3, SpellName: "Minotaur - T03 - B"}
	hit := ev
	hit.Kind, hit.TargetGID, hit.ObservedAmount = combatlog.EventDamage, 1, 120
	yes := true
	hit.Blocked = &yes
	hit.Hit = &combatlog.HitDetails{BeforeHP: 1000, AfterHP: 880, Stages: []combatlog.HitStage{{Name: "Ward", Amount: 120}}}
	tick := combatlog.Event{Kind: combatlog.EventDoTTick, Source: combatlog.SourceClientLog, DuelID: 99, TargetGID: 1, Round: 3, ObservedAmount: 60}
	j.observe(s, []combatlog.Event{ev, hit, tick, ev}, nil)
	first := j.report(s, nil, nil, nil)
	hit.Blocked, hit.Critical = nil, &yes
	hit.ObservedAmount = 100
	hit.Hit = &combatlog.HitDetails{BeforeHP: 820, AfterHP: 720}
	foreign := hit
	foreign.DuelID = 98
	diff := hit
	diff.Source = combatlog.SourceSnapshotDiff
	j.observe(s, []combatlog.Event{foreign, hit, hit, diff}, nil)
	b := j.report(s, nil, nil, []combatlog.Event{diff})
	caster := b.units[2]
	if first.units[1].taken != 180 || b.units[1].taken != 380 || caster.toPlayer != 320 || caster.dealt != 320 || len(caster.casts) != 2 || len(caster.casts[1].results) != 1 {
		t.Fatal("mixed casts, ticks, stale duel or snapshot totals", caster, b.units[1])
	}
	if b.castSummary(caster.latest()) != "200 to you" || b.tab(caster).title != "Minotaur" || b.tab(b.units[1]).summary != "380 taken" {
		t.Fatal("bad tab totals")
	}
	for _, tc := range []struct {
		unit    uint64
		section reportSection
		index   int
		want    string
	}{
		{2, castsSection, 1, "Blocked"}, {2, castsSection, 0, "Crit"}, {2, mathSection, 1, "Ward 120"},
		{1, takenSection, 0, "Inferred"}, {1, takenSection, 3, "Damage tick"},
	} {
		sheet := b.inspect(b.units[tc.unit], tc.section, tc.index)
		if !strings.Contains(strings.Join(sheet.lines, " "), tc.want) {
			t.Errorf("missing %s in %v", tc.want, sheet.lines)
		}
	}
	s.Duel.DuelID++
	j.observe(s, nil, nil)
	if j.report(s, nil, nil, nil).units[1].taken != 0 {
		t.Fatal("stale duel")
	}
}

func TestBattleFinishingDrainAndEffects(t *testing.T) {
	s := reportSnapshot()
	var j battleJournal
	ev := combatlog.Event{Kind: combatlog.EventCast, Source: combatlog.SourceClientLog, DuelID: 99, CasterGID: 1, Round: 3, SpellName: "Scarecrow"}
	hit := func(gid uint64, before, after, amount int) combatlog.Event {
		h := ev
		h.Kind = combatlog.EventDamage
		if gid == 1 {
			h.Kind = combatlog.EventHeal
		}
		h.TargetGID, h.ObservedAmount, h.Hit = gid, float64(amount), &combatlog.HitDetails{BeforeHP: before, AfterHP: after}
		return h
	}
	j.observe(s, []combatlog.Event{ev, hit(2, 100, 0, 1000), hit(1, 620, 1000, 500)}, nil)
	planning := j.report(s, nil, nil, nil)
	planning.units[1].taken = 321
	if got := planning.tab(planning.units[1]).summary; got != "1,000 dmg · 1 KO" {
		t.Fatalf("outgoing spell labeled with unrelated damage: %s", got)
	}
	s.Duel.Participants = s.Duel.Participants[:1]
	j.ended = time.Now()
	j.observe(s, []combatlog.Event{hit(3, 120, 0, 800), hit(1, 1000, 1000, 400)}, nil)
	b := j.report(s, nil, nil, nil)
	u := b.units[1]
	if b.planning || b.until.IsZero() || b.units[2].unit.HP != 0 || u.healed != 380 || b.castSummary(u.latest()) != "1,800 dmg · 2 KO" {
		t.Fatal(u, b)
	}
	lines := strings.Join(b.inspect(u, castsSection, 0).lines, " ")
	for _, want := range []string{"#1 Hunter", "#2 Hunter", "100 → 0", "KO", "+380 HP", "+0 HP"} {
		if !strings.Contains(lines, want) {
			t.Errorf("missing %s in %s", want, lines)
		}
	}
	if label := liveEffect(duel.Effect{Kind: "prism", DamageType: 6, ConvertTo: 5}); !strings.Contains(label, "Death → Life") {
		t.Fatal(label)
	}
	if label := resultText(combatlog.Event{Kind: combatlog.EventEffectRemoved, Modifier: &combatlog.Modifier{Kind: "ward", Type: "kModifyIncomingDamage", Param: 70}}); label != "Removed +70% trap" {
		t.Fatal(label)
	}
}

func TestStackedForecast(t *testing.T) {
	for _, name := range []string{"kDamageOverTime", "kHealOverTime"} {
		label := liveEffect(duel.Effect{Name: name, Kind: "overtime", AmountPct: 300, RoundsLeft: 3})
		if strings.Contains(label, "%") || !strings.Contains(label, "3r") {
			t.Fatalf("invalid periodic effect: %s", label)
		}
	}
	p := duel.Participant{HP: 950, MaxHP: 1000, ActiveDOTs: []duel.ActiveOverTime{
		{IsHeal: true, RoundsLeft: 1, Ticks: []duel.ActiveOverTimeTick{{Tick: 1, Damage: 200}}},
		{RoundsLeft: 3, Ticks: []duel.ActiveOverTimeTick{{Tick: 1, Damage: 0}, {Tick: 2, Damage: 700}, {Tick: 3, Damage: 700}}},
		{RoundsLeft: 2, Ticks: []duel.ActiveOverTimeTick{{Tick: 1, Damage: 100}, {Tick: 2, Damage: 200}}},
	}}
	lines := stackedForecast(p)
	if len(lines) != 3 || !strings.Contains(lines[1], "900 HP") || !strings.Contains(lines[2], "0 HP   •   KO") {
		t.Fatalf("expected capped healing, absorbed tick and a second-round KO: %v", lines)
	}
	p.ActiveDOTs[2].Ticks = nil
	if lines := stackedForecast(p); len(lines) != 2 || !strings.Contains(lines[1], "Incomplete") {
		t.Fatalf("missing tick counted as zero: %v", lines)
	}
}

func TestRecapRespectsNewerHP(t *testing.T) {
	s := reportSnapshot()
	var j battleJournal
	ev := combatlog.Event{Kind: combatlog.EventDamage, Source: combatlog.SourceClientLog, DuelID: 99, Round: 3, TargetGID: 1,
		Hit: &combatlog.HitDetails{BeforeHP: 620, AfterHP: 500}}
	j.observe(s, []combatlog.Event{ev}, nil)
	s.Duel.Participants[0].HP = 800
	j.observe(s, nil, nil)
	j.ended = time.Now()
	if got := j.report(s, nil, nil, nil).units[1].unit.HP; got != 800 {
		t.Fatalf("rolled back later snapshot to %d", got)
	}
	ev.Hit = &combatlog.HitDetails{BeforeHP: 800, AfterHP: 0}
	s.Duel.Round++
	j.record([]combatlog.Event{ev})
	j.record(nil)
	if got := j.report(s, nil, nil, nil).units[1].unit.HP; got != 0 {
		t.Fatalf("missed post-snapshot KO: %d", got)
	}
}

func TestInferredOnlyRecap(t *testing.T) {
	s := reportSnapshot()
	var j battleJournal
	j.observe(s, nil, nil)
	j.ended = time.Now()
	diff := combatlog.Event{Kind: combatlog.EventDamage, Source: combatlog.SourceSnapshotDiff, DuelID: 99, TargetGID: 1, ObservedAmount: 100}
	b := j.report(s, nil, nil, []combatlog.Event{diff})
	h := withReport(1, nil, b)
	tabs := h.battleTabs(hoverPosition{width: 800, height: 600, visible: image.Rect(0, 0, 800, 600)})
	if len(tabs) != 1 || !strings.Contains(tabs[0].title, "Inferred") || tabs[0].summary != "100 damage" || b.units[1].taken != 0 {
		t.Fatal(tabs)
	}
}

func TestPartialFramesRetainHistory(t *testing.T) {
	s := reportSnapshot()
	var j battleJournal
	j.observe(s, nil, nil)
	h := withReport(1, nil, j.report(s, nil, nil, nil))
	h.size = image.Pt(800, 600)
	h.frames = map[uint64]image.Rectangle{2: image.Rect(350, 0, 450, 55)}
	p := hoverPosition{width: 800, height: 600, visible: image.Rectangle{Max: h.size}}
	tabs := h.battleTabs(p)
	if len(tabs) != 3 || tabs[0].gid != 2 || tabs[1].gid != 3 || tabs[1].area.Overlaps(tabs[0].area) || !strings.Contains(tabs[1].title, "Hunter") {
		t.Fatalf("missing or overlapping fallback: %v", tabs)
	}
}

func TestBattleTabSpacing(t *testing.T) {
	s := reportSnapshot()
	s.Duel.Participants = append(s.Duel.Participants, duel.Participant{GID: 4, TeamID: 1, SubCircle: 2}, duel.Participant{GID: 5, TeamID: 1, SubCircle: 3})
	var j battleJournal
	j.observe(s, nil, nil)
	h := withReport(1, nil, j.report(s, nil, nil, nil))
	h.frames = make(map[uint64]image.Rectangle)
	for _, size := range []image.Point{{800, 600}, {1440, 900}, {2560, 1600}, {3440, 1440}, {3840, 2160}} {
		h.size = image.Pt(size.X*878/size.Y, 878)
		h.frames[1] = image.Rect(h.size.X-303, 793, h.size.X-175, 868)
		for n := 0; n < 4; n++ {
			x := 100 + (h.size.X-160)*n/4
			h.frames[uint64(n+2)] = image.Rect(x, 0, x+133, 75)
		}
		p := hoverPosition{width: size.X, height: size.Y, visible: image.Rectangle{Max: size}}
		tabs := h.battleTabs(p)
		if len(tabs) != 5 {
			t.Fatalf("missing tabs at %v: %v", size, tabs)
		}
		for i, tab := range tabs {
			sheet := reportPanel(p, tab.area)
			if sheet.area.Empty() || !sheet.area.In(p.visible) || sheet.area.Overlaps(tab.area) || !tab.area.In(p.visible) {
				t.Fatal(size, tab, sheet)
			}
			for _, other := range tabs[:i] {
				if tab.area.Overlaps(other.area) {
					t.Fatal(size, tab, other)
				}
			}
		}
	}
}
