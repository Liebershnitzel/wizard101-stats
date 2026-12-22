package combat

import (
	"math"
	"testing"
)

func near(t *testing.T, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("got %.9g want %.9g", got, want)
	}
}

func TestStatCurveBoundaries(t *testing.T) {
	// 2026 Darkmoor PvE defaults: linear through 275%, 276% at 309 raw, asymptote 2.77.
	d := DefaultRules().DamageCurve
	near(t, d.Transform(275), 2.75, 1e-9)
	if d.Transform(276) <= 2.75 {
		t.Fatal("2026 damage curve should continue increasing after intersection")
	}
	if math.Abs(d.Transform(100000)-2.77) > 1e-9 {
		t.Fatalf("2026 damage curve should approach 2.77 asymptote, got %.12g", d.Transform(100000))
	}
	// Legacy Spring 2021 PvE rules: intersection 150%, asymptote 2.0.
	legacy := Legacy2021PvERules().DamageCurve
	near(t, legacy.Transform(150), 1.5, 1e-9)
	if legacy.Transform(151) <= 1.5 {
		t.Fatal("legacy curve should continue increasing after intersection")
	}
	if math.Abs(legacy.Transform(100000)-2) > 1e-9 {
		t.Fatalf("legacy curve should approach 2.0 asymptote, got %.12g", legacy.Transform(100000))
	}
	// Resist curve intersection 100%, asymptote 1.25.
	r := DefaultRules().ResistCurve
	near(t, r.Transform(100), 1.0, 1e-9)
	// PvP crit divisor per Karamelle dev diary.
	pvp := PvPRules()
	near(t, pvp.Critical.CriticalLevelDivisor, 185, 1e-9)
	// Hard-cap guard prevents NaN/Inf.
	hardCap := Curve{Limit: 2.0, K0: 200, N0: 0}
	got := hardCap.Transform(250)
	if math.IsNaN(got) || math.IsInf(got, 0) || got != 2.0 {
		t.Fatalf("hard-cap curve returned %v, want 2.0", got)
	}
}

func TestFiveDiscreteRolls(t *testing.T) {
	got := BaseRolls(65, 105)
	want := []float64{65, 75, 85, 95, 105}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestPipelineOrderAndPierce(t *testing.T) {
	sp := Spell{Name: "Test", School: "Fire", Min: 100, Max: 100, Accuracy: 100}
	c := Caster{Level: 100, School: "Fire", Damage: 100, FlatDamage: 50, Pierce: 30, Effects: []Effect{{Kind: Charm, Amount: 40, School: "Fire", Order: 1}}}
	tg := Target{HP: 10000, Resist: 50, FlatResist: 10, Effects: []Effect{{Kind: Ward, Amount: -50, Order: 1}, {Kind: Ward, Amount: 30, Order: 2}}}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	// 100*2 +50 =250; blade x1.4=350; trap x1.3=455. Pierce reduces the 50% shield to 20%, so x.8=364; flat resist=354; 50% linear resist gives 177.
	if len(f.Branches) == 0 {
		t.Fatal("no branches")
	}
	near(t, f.Branches[0].Damage, 177, 1e-9)
	if f.Pierce.Wards != 30 || f.Pierce.Resist != 0 {
		t.Fatalf("bad pierce ledger %+v", f.Pierce)
	}
}

func TestPierceBeforeResistCurve(t *testing.T) {
	sp := Spell{School: "Fire", Min: 100, Max: 100, Accuracy: 100}
	c := Caster{Level: 100, Damage: 0, Pierce: 60}
	tg := Target{HP: 10000, Resist: 120}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	// 120-60=60 raw resist, still linear, so effective resist is exactly 60%.
	near(t, f.EffectiveResist, 60, 1e-9)
	near(t, f.Branches[0].Damage, 40, 1e-9)
}

func TestProbabilityBranches(t *testing.T) {
	sp := Spell{School: "Fire", Min: 80, Max: 120, Accuracy: 90}
	c := Caster{Level: 100, School: "Fire", Critical: 100, Accuracy: 10}
	tg := Target{HP: 100, Block: 0}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	if len(f.Branches) != 10 {
		t.Fatalf("got %d branches", len(f.Branches))
	}
	near(t, f.Accuracy, 100, 1e-9)
	var total float64
	for _, b := range f.Branches {
		total += b.Probability
	}
	near(t, total, 1, 1e-9)
	if f.KillOnHitProbability <= 0 || f.KillOnHitProbability > 1 {
		t.Fatalf("bad kill chance %v", f.KillOnHitProbability)
	}
}
