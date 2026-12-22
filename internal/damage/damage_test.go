package damage

import (
	"testing"

	"wizoracle/internal/duel"
)

func mkDuel() *duel.Duel {
	return &duel.Duel{
		ScalarDamage: 1.0, ScalarPierce: 1.0,
		DamageLimit: 0, ResistLimit: 100,
	}
}

func mkPart(gid uint64, team int, hp int) *duel.Participant {
	return &duel.Participant{GID: gid, TeamID: team, HP: hp, MaxHP: hp}
}

// Classic scenario: 100-base card, caster +30% dmg, +45% blade, -20% weakness,
// target 40% resist, caster 15% pierce -> expected pipeline result.
func TestResolveOrdering(t *testing.T) {
	caster := mkPart(1, 0, 4000)
	caster.Stats.DamagePct = 30
	caster.Stats.Pierce = 15
	caster.Effects = []duel.Effect{
		{Kind: "charm", AmountPct: 45, DamageType: 0},  // blade +45%
		{Kind: "charm", AmountPct: -20, DamageType: 0}, // weakness -20%
	}
	target := mkPart(2, 1, 3000)
	target.Stats.ResistPct = 40

	card := &duel.Card{BaseMin: 100, BaseMax: 100}
	c := &Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card}
	r := Resolve(c)

	// 100 *1.30 *1.45 *0.80 = 150.8 ; resist eff = 40-15=25 -> *0.75 = 113.1
	want := 150.8 * 0.75
	if r.Max < want-0.2 || r.Max > want+0.2 {
		t.Fatalf("Max=%v want ~%v steps=%+v", r.Max, want, r.Steps)
	}
}

// Enchant adds to base BEFORE percentages.
func TestEnchantBeforePct(t *testing.T) {
	caster := mkPart(1, 0, 4000)
	caster.Stats.DamagePct = 100 // doubles
	target := mkPart(2, 1, 3000)
	card := &duel.Card{BaseMin: 100, BaseMax: 100}
	c := &Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card, Enchant: 300}
	r := Resolve(c)
	if r.Max != 800 { // (100+300)*2
		t.Fatalf("Max=%v want 800", r.Max)
	}
}

// Pierce fully shreds resist below zero -> no reduction.
func TestPierceFloor(t *testing.T) {
	caster := mkPart(1, 0, 4000)
	caster.Stats.Pierce = 50
	target := mkPart(2, 1, 3000)
	target.Stats.ResistPct = 30
	card := &duel.Card{BaseMin: 200, BaseMax: 200}
	r := Resolve(&Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card})
	if r.Max != 200 {
		t.Fatalf("Max=%v want 200", r.Max)
	}
}

// School-locked blade must not buff a different-school card.
func TestSchoolMatching(t *testing.T) {
	caster := mkPart(1, 0, 4000)
	caster.Effects = []duel.Effect{
		{Kind: "charm", AmountPct: 40, DamageType: 2}, // fire-only blade
	}
	target := mkPart(2, 1, 3000)
	card := &duel.Card{BaseMin: 100, BaseMax: 100, DamageType: 5} // storm card
	r := Resolve(&Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card})
	if r.Max != 100 {
		t.Fatalf("Max=%v want 100", r.Max)
	}
	card.DamageType = 2 // fire card
	r = Resolve(&Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card})
	if r.Max != 140 {
		t.Fatalf("Max=%v want 140", r.Max)
	}
}

// Trap on target multiplies incoming damage.
func TestTrap(t *testing.T) {
	caster := mkPart(1, 0, 4000)
	target := mkPart(2, 1, 3000)
	target.Effects = []duel.Effect{{Kind: "ward", AmountPct: 30, DamageType: 0}}
	card := &duel.Card{BaseMin: 100, BaseMax: 100}
	r := Resolve(&Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card})
	if r.Max != 130 {
		t.Fatalf("Max=%v want 130", r.Max)
	}
}

// Weakness can't invert below 0.
func TestWeaknessFloor(t *testing.T) {
	caster := mkPart(1, 0, 4000)
	caster.Effects = []duel.Effect{{Kind: "charm", AmountPct: -90, DamageType: 0}}
	target := mkPart(2, 1, 3000)
	card := &duel.Card{BaseMin: 100, BaseMax: 100}
	r := Resolve(&Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card})
	if r.Max < 0 || r.Max > 10.5 {
		t.Fatalf("Max=%v want ~10", r.Max)
	}
}

// Negative ward on the target reduces incoming damage.
func TestShield(t *testing.T) {
	caster := mkPart(1, 0, 4000)
	target := mkPart(2, 1, 3000)
	target.Effects = []duel.Effect{{Kind: "ward", AmountPct: -50, DamageType: 0}}
	card := &duel.Card{BaseMin: 100, BaseMax: 100}
	r := Resolve(&Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card})
	if r.Max != 50 {
		t.Fatalf("Max=%v want 50", r.Max)
	}
}

// StatDamage (rolled-up total) must not double-count with stat-block fields.
func TestNoDoubleCount(t *testing.T) {
	caster := mkPart(1, 0, 4000)
	caster.Stats.DamagePct = 95  // gear block
	caster.Stats.StatDamage = 95 // rolled-up total — same number
	target := mkPart(2, 1, 3000)
	target.Stats.ResistPct = 48
	target.Stats.StatResist = 48
	caster.Stats.Pierce = 22
	caster.Stats.StatPierce = 22
	card := &duel.Card{BaseMin: 100, BaseMax: 100}
	r := Resolve(&Ctx{Caster: caster, Target: target, Duel: mkDuel(), Card: card})
	// 100 * 1.95 * (1 - (48-22)/100) = 195 * 0.74 = 144.3
	if r.Max < 144 || r.Max > 145 {
		t.Fatalf("Max=%v want ~144.3", r.Max)
	}
}

// Damage limit clamp.
func TestClamp(t *testing.T) {
	d := mkDuel()
	d.DamageLimit = 999
	caster := mkPart(1, 0, 4000)
	caster.Stats.DamagePct = 2000
	target := mkPart(2, 1, 3000)
	card := &duel.Card{BaseMin: 100, BaseMax: 100}
	r := Resolve(&Ctx{Caster: caster, Target: target, Duel: d, Card: card})
	if r.Max != 999 {
		t.Fatalf("Max=%v want 999", r.Max)
	}
}

// Predict builds matrix, skipping teammates.
func TestPredictMatrix(t *testing.T) {
	d := mkDuel()
	caster := mkPart(1, 0, 4000)
	caster.Hand = []duel.Card{{BaseMin: 100, BaseMax: 100}}
	e1 := mkPart(2, 1, 2000)
	e2 := mkPart(3, 1, 500)
	mate := mkPart(4, 0, 4000)
	d.Participants = []duel.Participant{*caster, *e1, *e2, *mate}
	preds := Predict(d, 1)
	if len(preds) != 1 || len(preds[0].Targets) != 2 {
		t.Fatalf("preds=%+v", preds)
	}
	// e2 has 500 hp, card does 100 — not a kill
	if preds[0].Targets[1].Kills {
		t.Fatal("expected not-kill")
	}
}
