package main

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
)

func reportSnapshot() *duel.Snapshot {
	return &duel.Snapshot{LocalPlayerGID: 1, Duel: &duel.Duel{DuelID: 99, Round: 3, PhaseName: "Execution", Participants: []duel.Participant{
		{GID: 1, IsPlayer: true, SubCircle: 4, HP: 9095, MaxHP: 9484},
		{GID: 2, TeamID: 1, Name: "Goanna", HP: 4625},
		{GID: 3, TeamID: 1, Name: "Goanna", HP: 4625, SubCircle: 1},
	}}}
}

func TestBattleKOsAfterTargetsLeave(t *testing.T) {
	s := reportSnapshot()
	client := combatlog.ClientLog{Path: filepath.Join(t.TempDir(), "combat.log")}
	now := time.Now()
	var j battleJournal
	j.observe(s, client.Read(s.Duel), now)
	data := `[STAT] CombatDetails CombatResolver::ResolveCombatRound. Duel ID:99 Round:3 Caster:4 Spell:Scarecrow
[DBGM] CORE_SEER {IsSim:0} Participant (sc 4) cast spell Scarecrow
[DBGM] CORE_SEER ProcessStealHealth modifying health, spell Scarecrow
[DBGM] CORE_SEER ModifyHealth called OwnerID:2, m_playerHealth:4625, a_deltaHealth:-5210
[DBGM] CORE_SEER ProcessStealHealth modifying health, spell Scarecrow
[DBGM] CORE_SEER ModifyHealth called OwnerID:1, m_playerHealth:9095, a_deltaHealth:2605
[DBGM] CORE_SEER ProcessStealHealth modifying health, spell Scarecrow
[DBGM] CORE_SEER ModifyHealth called OwnerID:3, m_playerHealth:4625, a_deltaHealth:-8167
`
	if err := os.WriteFile(client.Path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	s.Duel.Round++
	s.Duel.Participants = s.Duel.Participants[:1]
	j.ended = now.Add(10 * time.Second)
	j.record(client.Read(s.Duel), now)
	now = j.ended
	h := withReport(7, nil, j.report(s, nil, nil))
	p := hoverPosition{width: 2560, height: 1600, visible: image.Rect(0, 0, 2560, 1600)}
	rings := seatRings{image.Rect(1320, 280, 1600, 388), image.Rect(1696, 376, 2004, 500)}
	labels := h.battleLabels(p, rings, now, false)
	if len(labels) != 2 || labels[0].text != "5,210" || labels[1].text != "8,167" {
		t.Fatal(labels)
	}
	for i, l := range labels {
		if !l.ko || l.area.Max.Y >= rings[i].Min.Y || l.area.Min.X+l.area.Max.X != rings[i].Min.X+rings[i].Max.X {
			t.Fatal(l)
		}
	}
	p.cursor = point{int32(labels[0].area.Min.X), int32(labels[0].area.Min.Y)}
	labels = h.battleLabels(p, rings, now, false)
	if len(labels) != 3 || !strings.Contains(labels[2].text, "4,625 → 0 HP") {
		t.Fatal(labels)
	}
	if got := h.battleLabels(p, rings, now.Add(resultDuration), false); len(got) != 0 {
		t.Fatal("expired", got)
	}
	s.Duel.DuelID++
	j.observe(s, nil, now)
	if j.report(s, nil, nil) != nil {
		t.Fatal("results carried into next duel")
	}
}

func TestTickAfterPlanningDoesNotReplayOldKO(t *testing.T) {
	s := reportSnapshot()
	now := time.Now()
	var j battleJournal
	j.observe(s, nil, now)
	j.cast = 1
	j.enemies[2].hit = targetHit{cast: 1, round: s.Duel.Round, before: 100, damage: 120, knownHP: true, until: now.Add(resultDuration)}
	s.Duel.Round++
	s.Duel.PhaseName = "Planning"
	j.observe(s, nil, now.Add(time.Second))
	s.Duel.PhaseName = "Execution"
	j.observe(s, []combatlog.Event{{Kind: combatlog.EventDoTTick, DuelID: 99, Round: s.Duel.Round,
		TargetGID: 3, ObservedAmount: 500, Source: combatlog.SourceClientLog}}, now.Add(20*time.Second))
	j.ended = now.Add(21 * time.Second)
	if hit := j.report(s, nil, nil).enemies[0].hit; hit.until.After(j.ended) {
		t.Fatal("previous round KO reappeared", hit)
	}
}

func TestFinalKOAfterLongAnimation(t *testing.T) {
	s := reportSnapshot()
	now := time.Now()
	var j battleJournal
	j.observe(s, nil, now)
	hit := targetHit{damage: 5210, before: 4625, knownHP: true, round: s.Duel.Round, until: now.Add(resultDuration)}
	j.enemies[2].hit = hit
	j.enemies[3].hit = hit
	j.enemies[3].hit.round--
	j.ended = now.Add(10 * time.Second)
	h := withReport(7, nil, j.report(s, nil, nil))
	p := hoverPosition{width: 800, height: 600, visible: image.Rect(0, 0, 800, 600)}
	if labels := h.battleLabels(p, seatRings{}, j.ended, false); len(labels) != 1 || !labels[0].ko {
		t.Fatal(labels)
	}
	if labels := h.battleLabels(p, seatRings{}, j.ended.Add(resultDuration), false); len(labels) != 0 {
		t.Fatal("end window restarted", labels)
	}
}

func TestBattleCastAttribution(t *testing.T) {
	s := reportSnapshot()
	now := time.Now()
	var j battleJournal
	cast := combatlog.Event{DuelID: 99, Round: 3, CasterGID: 1, Source: combatlog.SourceClientLog, Kind: combatlog.EventCast, SpellName: "Minotaur - T03 - B"}
	hit := cast
	hit.Kind, hit.TargetGID, hit.ObservedAmount = combatlog.EventDamage, 2, 152
	hit.Hit = &combatlog.HitDetails{BeforeHP: 4625, AfterHP: 4473}
	j.observe(s, []combatlog.Event{cast, hit}, now)
	prev := j.report(s, nil, nil)
	hit.ObservedAmount = 729
	hit.Hit = &combatlog.HitDetails{BeforeHP: 4473, AfterHP: 3744}
	other := hit
	other.CasterGID = 8
	diff := hit
	diff.Source = combatlog.SourceSnapshotDiff
	tick := hit
	tick.Kind = combatlog.EventDoTTick
	j.record([]combatlog.Event{hit, other, diff, tick}, now)
	result := j.enemies[2].hit
	if result.damage != 881 || result.before != 4625 || result.after != 3744 || result.lethal() || prev.enemies[0].hit.damage != 152 {
		t.Fatal(result)
	}
	j.record([]combatlog.Event{cast, hit}, now)
	if j.enemies[2].hit.damage != 729 {
		t.Fatal("merged two occurrences")
	}
}

func TestBattleLabelSpacing(t *testing.T) {
	b := &battleReport{id: 99}
	now := time.Now()
	for i := range b.enemies {
		b.enemies[i] = enemyResult{gid: uint64(i + 2), hit: targetHit{damage: 17048, before: 3000, knownHP: true, until: now.Add(resultDuration)}}
	}
	h := withReport(1, nil, b)
	for _, size := range []image.Point{{800, 600}, {1440, 900}, {2560, 1600}, {3440, 1440}, {3840, 2160}} {
		p := hoverPosition{width: size.X, height: size.Y, visible: image.Rectangle{Max: size}}
		labels := h.battleLabels(p, seatRings{}, now, false)
		if len(labels) != 4 {
			t.Fatal(size, labels)
		}
		for i, l := range labels {
			if !l.ko || !strings.Contains(l.text, "17,048") || !l.area.In(p.visible) || l.area.Max.Y > p.height/3 || i > 0 && labels[i-1].area.Overlaps(l.area) {
				t.Fatal(size, labels)
			}
		}
	}
}

func TestCompactIncomingTabs(t *testing.T) {
	for _, size := range []image.Point{{800, 600}, {1440, 900}, {2560, 1600}, {3440, 1440}, {3840, 2160}} {
		b := &battleReport{planning: true}
		h := withReport(7, nil, b)
		h.size = image.Pt(1405, 1405*size.Y/size.X)
		h.frames = make(map[uint64]image.Rectangle)
		for i := range b.enemies {
			gid := uint64(i + 2)
			b.enemies[i] = enemyResult{gid: gid, toPlayer: 881, spell: "Minotaur"}
			x := 100 + i*312
			h.frames[gid] = image.Rect(x, 0, x+133, 75)
		}
		p := hoverPosition{width: size.X, height: size.Y, visible: image.Rectangle{Max: size}}
		labels := h.battleLabels(p, seatRings{}, time.Now(), false)
		if len(labels) != 4 {
			t.Fatal(size, labels)
		}
		for i, label := range labels {
			if label.text != "881 to you" || label.area.Dy() > 48 || label.area.Dx() > 168 || !label.area.In(p.visible) {
				t.Fatal(size, label)
			}
			for gid := range h.frames {
				if label.area.Overlaps(h.plate(p, gid)) {
					t.Fatal("covered health", size, label)
				}
			}
			for _, other := range labels[:i] {
				if label.area.Overlaps(other.area) {
					t.Fatal("overlap", size, label, other)
				}
			}
		}
	}
}

func TestColoredRingDetection(t *testing.T) {
	const w, h = 640, 400
	pixels := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			d := math.Hypot(float64(x-310), float64(y-100)*2)
			if d > 30 && d < 34 || x < 60 && y < 45 {
				i := (y*w + x) * 4
				pixels[i], pixels[i+1], pixels[i+2] = 55, 65, 246
			}
		}
	}
	rings := findRings(pixels, w, h)
	if !image.Pt(310, 100).In(rings[1]) || !rings[0].Empty() {
		t.Fatal(rings)
	}
}
