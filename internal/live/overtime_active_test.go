package live

import (
	"testing"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
)

func TestActiveTickResistPrefersDecodedDefense(t *testing.T) {
	estimate := infer.Candidate{Informative: true, Ranges: []infer.Range{{Min: 40, Max: 40}}}
	belief := &infer.TargetBelief{Schools: map[combat.School]infer.SchoolBelief{
		combat.SchoolFire: {Resist: estimate},
	}}
	for _, tc := range []struct {
		stats     duel.Stats
		fire, ice float64
	}{
		{duel.Stats{StatResist: 20}, 80, 80},
		{duel.Stats{UnitScale: "decimal_fraction", ResistPct: .2, ResistAllPct: .2}, 80, 80},
		{duel.Stats{ResistByIndex: duel.FloatVector{Valid: true, Values: []float64{15, 25}}}, 85, 75},
		{duel.Stats{}, 60, 100},
	} {
		target := activeTickTarget(duel.Participant{Stats: tc.stats}, belief)
		for school, want := range map[combat.School]float64{combat.SchoolFire: tc.fire, combat.SchoolIce: tc.ice} {
			got, _, _ := combat.ResolveDamageTick(school, 100, 0, target, combat.DefaultRules())
			if got != want {
				t.Errorf("%s tick = %v, want %v", school, got, want)
			}
		}
	}
}

func TestEvaluateActiveOverTimes_FeintAndStackedTraps(t *testing.T) {
	d := &duel.Duel{
		Round: 3,
		Participants: []duel.Participant{
			{
				GID:      0x2001,
				TeamID:   1,
				HP:       1050,
				MaxHP:    3000,
				SchoolID: 2,
				Effects: []duel.Effect{
					// Active 3-round Fire DoT (300/tick)
					{Kind: "overtime", Name: "Fire Elf", DamageType: 1, ParamPerRound: 300, RoundsLeft: 3},
					// Older +30% Fire Trap #1
					{Kind: "ward", Name: "Fire Trap", DamageType: 1, AmountPct: 30},
					// Duplicate +30% Fire Trap #2 (should stay for tick 2!)
					{Kind: "ward", Name: "Fire Trap", DamageType: 1, AmountPct: 30},
					// Newest +70% Feint (distinct variant -> triggers alongside Trap #2 on tick 1!)
					{Kind: "ward", Name: "Feint", DamageType: 0, AmountPct: 70},
				},
			},
		},
	}

	EvaluateActiveOverTimes(d, nil)

	dots := d.Participants[0].ActiveDOTs
	if len(dots) != 1 {
		t.Fatalf("expected 1 active DoT, got %d", len(dots))
	}
	dot := dots[0]
	if dot.RoundsLeft != 3 || len(dot.Ticks) != 3 {
		t.Fatalf("expected 3 ticks, got rounds=%d len=%d", dot.RoundsLeft, len(dot.Ticks))
	}
	// Tick 1: 300 * 1.70 = 510 -> * 1.30 = 663 (consumes Feint + 1 Fire Trap)
	if dot.Ticks[0].Damage != 663 {
		t.Errorf("tick 1 damage = %.0f, want 663", dot.Ticks[0].Damage)
	}
	// Tick 2: 300 * 1.30 = 390 (consumes remaining duplicate Fire Trap)
	if dot.Ticks[1].Damage != 390 {
		t.Errorf("tick 2 damage = %.0f, want 390", dot.Ticks[1].Damage)
	}
	// Tick 3: 300 (no wards left)
	if dot.Ticks[2].Damage != 300 {
		t.Errorf("tick 3 damage = %.0f, want 300", dot.Ticks[2].Damage)
	}
	// Total = 663 + 390 + 300 = 1353 >= 1050 HP -> KillsTarget = true
	if dot.TotalRemaining != 1353 {
		t.Errorf("total = %.0f, want 1353", dot.TotalRemaining)
	}
	if !dot.KillsTarget || dot.RemainingHP != 0 {
		t.Errorf("expected lethal KO (remHP=0), got kills=%v remHP=%d", dot.KillsTarget, dot.RemainingHP)
	}
}

func TestActiveDotUsesStoredIntegerForEveryTick(t *testing.T) {
	d := &duel.Duel{Participants: []duel.Participant{{HP: 3000, Effects: []duel.Effect{
		{Kind: "overtime", EffectType: 76, AmountPct: 1814, RoundsLeft: 3},
	}}}}
	EvaluateActiveOverTimes(d, nil)
	dot := d.Participants[0].ActiveDOTs[0]
	if dot.NextTickDamage != 604 || dot.Ticks[2].Damage != 604 || dot.TotalRemaining != 1812 {
		t.Fatalf("unexpected schedule: %+v", dot)
	}
}

func TestActiveDeerKnightWithTwoWizards(t *testing.T) {
	engine := NewEngine(nil, nil, nil)
	d := &duel.Duel{DuelID: 1, Round: 2, Participants: []duel.Participant{
		{GID: 1, TeamID: 1, Stats: duel.Stats{PierceAllPct: .26, UnitScale: "decimal_fraction"}},
		{GID: 2, TeamID: 1},
		{GID: 3, HP: 2924, Stats: duel.Stats{ResistAllPct: .35, UnitScale: "decimal_fraction"}},
		{GID: 4, HP: 12330, Stats: duel.Stats{ResistAllPct: .45, UnitScale: "decimal_fraction"}},
	}}
	var events []combatlog.Event
	for i, amount := range []int32{1123, 1080} {
		p := &d.Participants[i+2]
		p.Effects = []duel.Effect{{Name: "Deer Knight", Kind: "overtime", DamageType: 6,
			EffectType: 76, RoundsLeft: 3, AmountPct: float64(amount)}}
		events = append(events, combatlog.Event{Kind: combatlog.EventEffectAdded, DuelID: 1, Round: 2,
			CasterGID: 1, TargetGID: p.GID, SpellName: "Deer Knight",
			Modifier: &combatlog.Modifier{Type: "kDamageOverTime", Param: amount}})
	}
	engine.identifyDOTCasters(d, events)
	check := func(rounds int) {
		t.Helper()
		EvaluateActiveOverTimes(d, nil)
		for i, want := range []float64{340, 291} {
			dot := d.Participants[i+2].ActiveDOTs[0]
			if dot.UnknownPierce || dot.NextTickDamage != want || dot.TotalRemaining != want*float64(rounds) {
				t.Fatalf("enemy %d, expected %d x %.0f, got %+v", i, rounds, want, dot)
			}
		}
	}
	check(3)
	for _, ev := range events {
		engine.log.AppendEvent(ev)
	}
	d.Round = 4
	for i, tick := range []int{374, 360} {
		ef := &d.Participants[i+2].Effects[0]
		ef.CasterGID, ef.AmountPct, ef.ParamPerRound = 0, 2, tick
	}
	engine.identifyDOTCasters(d, nil)
	check(2)
	duplicate := events[0]
	duplicate.CasterGID = 2
	engine.identifyDOTCasters(d, []combatlog.Event{duplicate})
	EvaluateActiveOverTimes(d, nil)
	if !d.Participants[2].ActiveDOTs[0].UnknownPierce {
		t.Fatal("assigned a caster to an ambiguous tick")
	}
}

func TestConcurrentTicksShareWardsInRoundOrder(t *testing.T) {
	d := &duel.Duel{Participants: []duel.Participant{{HP: 1000, Effects: []duel.Effect{
		{Kind: "overtime", ParamPerRound: 100, RoundsLeft: 2},
		{Kind: "overtime", ParamPerRound: 200, RoundsLeft: 1},
		{Kind: "ward", Name: "Trap", AmountPct: 50},
		{Kind: "ward", Name: "Trap", AmountPct: 50},
	}}}}
	EvaluateActiveOverTimes(d, nil)
	dots := d.Participants[0].ActiveDOTs
	if len(dots) != 2 || dots[0].TotalRemaining != 250 || dots[1].NextTickDamage != 300 {
		t.Fatalf("ward order: %+v", dots)
	}
}

func TestLiveTickCountdownPierceAndFlatResist(t *testing.T) {
	d := &duel.Duel{Participants: []duel.Participant{
		{TeamID: 1, Stats: duel.Stats{PierceAllPct: .18, UnitScale: "decimal_fraction"}},
		{HP: 8208, Stats: duel.Stats{ResistAllPct: .34, ResistFlatAll: 26, UnitScale: "decimal_fraction"},
			Effects: []duel.Effect{
				{Kind: "overtime", EffectType: 76, Name: "Poison", DamageType: 6, AmountPct: 2, ParamPerRound: 388, RoundsLeft: 3},
				{Kind: "overtime", EffectType: 76, Name: "Rain of Fire", DamageType: 1, AmountPct: 1814, RoundsLeft: 3},
			}},
	}}
	EvaluateActiveOverTimes(d, nil)
	dots := d.Participants[1].ActiveDOTs
	if len(dots) != 2 || dots[0].RoundsLeft != 2 || dots[1].RoundsLeft != 3 || dots[0].NextTickDamage+dots[1].NextTickDamage != 789 {
		t.Fatalf("unexpected active ticks: %+v", dots)
	}
}

func TestEvaluateActiveOverTimes_ShieldAndResist(t *testing.T) {
	d := &duel.Duel{
		Round: 2,
		Participants: []duel.Participant{
			{
				GID:      0x2002,
				TeamID:   1,
				HP:       2000,
				MaxHP:    2000,
				SchoolID: 1,
				Stats: duel.Stats{
					UnitScale:    "decimal_fraction",
					ResistAllPct: 0.20, // 20% universal resist
				},
				Effects: []duel.Effect{
					{Kind: "overtime", Name: "Poison", DamageType: 6, ParamPerRound: 200, RoundsLeft: 3},
					{Kind: "ward", Name: "Tower Shield", DamageType: 0, AmountPct: -50},
				},
			},
		},
	}

	EvaluateActiveOverTimes(d, nil)

	dot := d.Participants[0].ActiveDOTs[0]
	// Tick 1: 200 * 0.50 = 100 -> * 0.80 (20% resist) = 80
	// Tick 2: 200 * 0.80 = 160
	// Tick 3: 200 * 0.80 = 160
	// Total: 400
	if dot.Ticks[0].Damage != 80 || dot.Ticks[1].Damage != 160 || dot.Ticks[2].Damage != 160 {
		t.Errorf("unexpected tick schedule: %+v", dot.Ticks)
	}
	if dot.TotalRemaining != 400 || dot.KillsTarget || dot.RemainingHP != 1600 {
		t.Errorf("unexpected summary: total=%.0f kills=%v remHP=%d", dot.TotalRemaining, dot.KillsTarget, dot.RemainingHP)
	}
}
