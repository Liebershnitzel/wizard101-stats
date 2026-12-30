package combat

import (
	"math"
	"testing"
)

func TestAbsorbLIFOAndZeroShortCircuit(t *testing.T) {
	// Target stack oldest->newest:
	//   order 1: Trap +50%
	//   order 2: Absorb 100
	//   order 3: Absorb 100 (duplicate amount/name must NOT be suppressed)
	//   order 4: Shield -50%
	// Incoming 400 -> Shield(-50%) = 200 -> Absorb(100) = 100 -> Absorb(100) = 0 -> short-circuit!
	// Older Trap(+50%) is preserved (NOT consumed, NOT applied).
	sp := fixedSpell(SchoolFire, 400)
	tg := Target{
		HP:     1000,
		Resist: 25,
		Effects: []Effect{
			{Name: "Fire Trap", Kind: Ward, Amount: 50, School: SchoolFire, Order: 1},
			{Name: "Spirit Armor", Kind: Absorb, Amount: 100, Order: 2},
			{Name: "Spirit Armor", Kind: Absorb, Amount: 100, Order: 3},
			{Name: "Tower Shield", Kind: Ward, Amount: -50, Order: 4},
		},
	}
	dmg, _, ledger, _, rem, remScalar := directDamageWithConsumption(400, sp, Caster{Level: 100, School: SchoolFire, Pierce: 20}, tg, DefaultRules())
	// Pierce 20 reduces Tower Shield 50 -> 30 => 400 * 0.70 = 280 -> -100 = 180 -> -100 = 80 -> Trap (+50%) = 120 -> resist (25%) = 90.
	near(t, ledger.Wards, 20, 1e-9)
	near(t, dmg, 90, 1e-9)
	_ = rem
	_ = remScalar

	// Now reduce incoming to 200 with no pierce so the two absorbs reduce to 0 and short-circuit Trap.
	dmgZero, _, _, _, remZero, _ := directDamageWithConsumption(200, sp, Caster{Level: 100, School: SchoolFire}, tg, DefaultRules())
	near(t, dmgZero, 0, 1e-9)
	if len(remZero) != 2 {
		t.Fatalf("expected Trap (short-circuited) and partial Absorb remaining, got %+v", remZero)
	}
	foundTrap := false
	for _, e := range remZero {
		if e.Name == "Fire Trap" {
			foundTrap = true
		}
	}
	if !foundTrap {
		t.Fatalf("older Fire Trap should be preserved when absorb hits 0, got %+v", remZero)
	}

	// Scalar Target.Absorb applies AFTER hanging wards and BEFORE flat/percent resist.
	tgScalar := Target{
		HP:         1000,
		Absorb:     50,
		FlatResist: 10,
		Resist:     50,
		Effects: []Effect{
			{Name: "Trap", Kind: Ward, Amount: 100, Order: 1},
		},
	}
	// 100 * 2 (trap) = 200 -> -50 (absorb) = 150 -> -10 (flat resist) = 140 -> *0.5 (resist) = 70.
	dmgScalar := ForecastDirect(fixedSpell(SchoolFire, 100), Caster{}, tgScalar, DefaultRules())
	near(t, dmgScalar.NormalMin, 70, 1e-9)
}

func TestAbsorbLIFOExactOrder(t *testing.T) {
	// Verify trap applied after absorb short-circuit check when damage survives absorb:
	// order 1: Trap +50%
	// order 2: Absorb 100
	// order 3: Absorb 100
	// order 4: Shield -50%
	// Base 400, pierce 20 -> shield 30% -> 280 -> -100 -> 180 -> -100 -> 80 -> trap +50% -> 120 -> resist 25% -> 90.
	sp := fixedSpell(SchoolFire, 400)
	tg := Target{
		HP:     1000,
		Resist: 25,
		Effects: []Effect{
			{Name: "Fire Trap", Kind: Ward, Amount: 50, School: SchoolFire, Order: 1},
			{Name: "Spirit Armor", Kind: Absorb, Amount: 100, Order: 2},
			{Name: "Spirit Armor", Kind: Absorb, Amount: 100, Order: 3},
			{Name: "Tower Shield", Kind: Ward, Amount: -50, Order: 4},
		},
	}
	f := ForecastDirect(sp, Caster{Level: 100, School: SchoolFire, Pierce: 20}, tg, DefaultRules())
	near(t, f.NormalMin, 90, 1e-9)
}

func TestDrainIgnoresAbsorbsAndHealStats(t *testing.T) {
	sp := Spell{
		Name:     "Vampire",
		School:   SchoolDeath,
		Min:      300,
		Max:      300,
		Accuracy: 100,
		Enchant:  100, // post-2020: 100% of enchant applies (not 2/3)
		Type:     SpellDrain,
		Drain:    &DrainSpec{HealFraction: 0.5},
	}
	c := Caster{
		Level:   100,
		School:  SchoolDeath,
		Damage:  0,
		HealOut: 80,
		Effects: []Effect{{Name: "Guiding Light", Kind: HealCharm, Amount: 35}},
	}
	tg := Target{
		HP:     50, // overkill! drain still heals from full 400 dealt damage
		Absorb: 250,
		HealIn: 50,
		Effects: []Effect{
			{Name: "Spirit Armor", Kind: Absorb, Amount: 300},
			{Name: "Infection", Kind: HealWard, Amount: -50},
		},
	}
	r := DefaultRules()
	r.GlobalHealPercent = 25 // Sanctuary ignored for drains by default

	df := ForecastDrain(sp, c, tg, r)
	// Base 300 + 100 enchant = 400 (both absorbs bypassed!), 50% drain = 200 heal (heal stats/Infection/Sanctuary ignored).
	near(t, df.Damage.NormalMin, 400, 1e-9)
	near(t, df.HealNormalMin, 200, 1e-9)

	// Also verify calling ForecastDrain directly without sp.Type set still ignores absorbs.
	spUnset := sp
	spUnset.Type = ""
	df2 := ForecastDrain(spUnset, c, tg, r)
	near(t, df2.Damage.NormalMin, 400, 1e-9)
	near(t, df2.HealNormalMin, 200, 1e-9)
}

func TestCardVsDamageSchoolAndCasterPrism(t *testing.T) {
	// Balance card dealing Fire damage, converted by caster prism blade to Ice!
	// Card school (Balance) governs gear damage, flat damage, pierce, accuracy, crit.
	// Running damage school (Fire -> Ice) governs charms, global, wards, resist, block.
	sp := Spell{
		Name:         "Weaved Spectral",
		School:       SchoolBalance,
		DamageSchool: SchoolFire,
		Min:          100,
		Max:          100,
		Accuracy:     80,
	}
	c := Caster{
		Level:              100,
		School:             SchoolBalance,
		DamageBySchool:     map[School]float64{SchoolBalance: 50, SchoolFire: 0, SchoolIce: 0},
		FlatDamageBySchool: map[School]float64{SchoolBalance: 20, SchoolFire: 0, SchoolIce: 0},
		PierceBySchool:     map[School]float64{SchoolBalance: 10, SchoolFire: 0, SchoolIce: 0},
		AccuracyBySchool:   map[School]float64{SchoolBalance: 15, SchoolFire: 0, SchoolIce: 0},
		CriticalBySchool:   map[School]float64{SchoolBalance: 300, SchoolFire: 0, SchoolIce: 0},
		Effects: []Effect{
			{Name: "Fireblade", Kind: Charm, Amount: 40, School: SchoolFire, Order: 1},
			{Name: "Fire-to-Ice Prism Blade", Kind: Prism, School: SchoolFire, ConvertTo: SchoolIce, Order: 2},
			{Name: "Iceblade", Kind: Charm, Amount: 35, School: SchoolIce, Order: 3},
			{Name: "Wrong Fireblade", Kind: Charm, Amount: 50, School: SchoolFire, Order: 4}, // skipped post-prism
		},
	}
	tg := Target{
		HP:             10000,
		Level:          100,
		ResistBySchool: map[School]float64{SchoolFire: 80, SchoolIce: 20},
		BlockBySchool:  map[School]float64{SchoolFire: 900, SchoolIce: 100},
	}
	r := DefaultRules()
	r.GlobalSchool = SchoolIce
	r.GlobalPercent = 25

	f := ForecastDirect(sp, c, tg, r)
	// Base 100 * 1.50 (Balance dmg) = 150 + 20 (Balance flat) = 170
	// Fireblade (+40%): 238 -> Prism Fire->Ice -> Iceblade (+35%): 321 (Wrong Fireblade skipped)
	// Global Ice (+25%): 401
	// Balance pierce 10 reduces Ice resist 20 -> 10 => 401 * 0.90 = 360
	near(t, f.NormalMin, 360, 1e-9)
	if f.FinalSchool != SchoolIce {
		t.Fatalf("final school = %q, want Ice", f.FinalSchool)
	}
	// Accuracy: 80 + 15 (Balance) = 95%
	near(t, f.Accuracy, 95, 1e-9)
	// Crit uses Balance (300) and block uses post-prism Ice (100): mult = 2 - 100/(100+100) = 1.5
	near(t, f.CriticalMultiplier, 1.5, 1e-9)
}

func TestGlobalBubbleAndPierceAccuracyCharms(t *testing.T) {
	sp := Spell{Name: "Strike", School: SchoolFire, Min: 100, Max: 100, Accuracy: 75}
	c := Caster{
		Level:        100,
		School:       SchoolFire,
		Pierce:       5,
		AuraPierce:   10,
		Accuracy:     5,
		AuraAccuracy: 10,
		Effects: []Effect{
			{Name: "Fire Spear", Kind: PierceCharm, Amount: 10, School: SchoolFire, Order: 1},
			{Name: "Fire Spear", Kind: PierceCharm, Amount: 10, School: SchoolFire, Order: 2}, // duplicate suppressed
			{Name: "Smoke Screen", Kind: AccuracyCharm, Amount: -40, Order: 3},
			{Name: "Smoke Screen", Kind: AccuracyCharm, Amount: -40, Order: 4}, // duplicate suppressed
			{Name: "Precision", Kind: AccuracyCharm, Amount: 15, Order: 5},
		},
	}
	tg := Target{HP: 1000, Resist: 35}
	r := DefaultRules()
	r.GlobalSchool = SchoolIce // does NOT match Fire
	r.GlobalPercent = 30
	r.GlobalPierce = 10
	r.GlobalAccuracy = 20

	f := ForecastDirect(sp, c, tg, r)
	// Pierce = 5 + 10 (aura) + 10 (one spear) + 10 (global) = 35 -> completely pierces 35% resist!
	near(t, f.Pierce.Start, 35, 1e-9)
	near(t, f.NormalMin, 100, 1e-9) // Ice global skipped
	// Accuracy = 75 + 5 + 10 (aura) + 20 (global) - 40 (one smoke screen) + 15 (precision) = 85%
	near(t, f.Accuracy, 85, 1e-9)
}

func TestHealingModifierIsolation(t *testing.T) {
	sp := Spell{Name: "Satyr", School: SchoolLife, Min: 500, Max: 500, Type: SpellHealing}
	c := Caster{
		Level:       100,
		School:      SchoolLife,
		Aura:        30, // damage aura (Berserk) — must be ignored!
		HealOut:     20,
		FlatHealOut: 10,
		AuraHealOut: 10,
		Effects: []Effect{
			{Name: "Lifeblade", Kind: Charm, Amount: 40, School: SchoolLife},   // ignored!
			{Name: "Weakness", Kind: Charm, Amount: -25},                       // ignored!
			{Name: "Guiding Light", Kind: HealCharm, Amount: 35, Order: 1},     // applies
			{Name: "Guiding Light", Kind: HealCharm, Amount: 35, Order: 2},     // duplicate suppressed
		},
	}
	tg := Target{
		HealIn:     10,
		FlatHealIn: 15,
		AuraHealIn: 20,
		Effects: []Effect{
			{Name: "Tower Shield", Kind: Ward, Amount: -50, Order: 1},              // ignored!
			{Name: "Feint", Kind: Ward, Amount: 70, Order: 2},                      // ignored!
			{Name: "OverTime Infection", Kind: HealWard, Amount: -50, Order: 3, OverTimeOnly: true}, // ignored on direct heal!
			{Name: "Heal Trap", Kind: HealWard, Amount: 25, Order: 4},              // applies after absorb
			{Name: "Heal Absorb", Kind: HealAbsorb, Amount: 100, Order: 5},         // applies first (LIFO)
			{Name: "Heal Absorb", Kind: HealAbsorb, Amount: 50, Order: 6},          // duplicate NOT suppressed!
		},
	}
	r := DefaultRules()
	r.GlobalHealPercent = 25 // Sanctuary
	r.GlobalPercent = 50     // damage bubble — must be ignored!

	// 500 * 1.20 (out) = 600 + 10 (flat out) = 610 * 1.10 (aura out) = 671
	// * 1.35 (Guiding Light) = 905 * 1.25 (Sanctuary) = 1131 * 1.20 (aura in) = 1357
	// - 50 (absorb) = 1307 - 100 (absorb) = 1207 * 1.25 (heal ward) = 1508
	// + 15 (flat in) = 1523 * 1.10 (in) = 1675
	hf := ForecastHeal(sp, c, tg, r)
	near(t, hf.NormalMin, 1675, 1e-9)
}

func TestOverTimeEnchantSplitsSharedCritAndOTTraps(t *testing.T) {
	// Pure DoT: apply the enchant once, then store an integer per-round amount.
	pure := Spell{
		Name:     "Scald",
		School:   SchoolFire,
		Accuracy: 100,
		Enchant:  100,
		Type:     SpellDamageOverTime,
		OverTime: &OverTimeSpec{TotalMin: 300, TotalMax: 300, NumRounds: 3},
	}
	otfPure, err := ForecastOverTime(pure, Caster{}, Target{HP: 500}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, otfPure.Ticks[0].Forecast.NormalMin, 133, 1e-9)
	near(t, otfPure.Ticks[1].Forecast.NormalMin, 133, 1e-9)
	near(t, otfPure.Ticks[2].Forecast.NormalMin, 133, 1e-9)
	near(t, otfPure.NormalMin, 399, 1e-9)

	// 2. Hybrid DoT: 50/50 split (odd 101 -> 50 initial, 51 across 3 ticks = 17/17/17).
	// OverTimeOnly trap skips initial hit and triggers on tick 1 only!
	hybrid := Spell{
		Name:     "Fire Elf",
		School:   SchoolFire,
		Accuracy: 100,
		Enchant:  101,
		Type:     SpellDamageOverTime,
		OverTime: &OverTimeSpec{HasInitial: true, InitialMin: 100, InitialMax: 100, TotalMin: 300, TotalMax: 300, NumRounds: 3},
	}
	tgOT := Target{
		HP: 1000,
		Effects: []Effect{
			{Name: "OT Trap", Kind: Ward, Amount: 50, School: SchoolFire, OverTimeOnly: true},
		},
	}
	otfHyb, err := ForecastOverTime(hybrid, Caster{}, tgOT, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, otfHyb.Initial.Forecast.NormalMin, 150, 1e-9) // 100+50, OT trap skipped!
	if len(otfHyb.Initial.ConsumedWards) != 0 {
		t.Fatalf("OT trap should not be consumed on initial hit: %v", otfHyb.Initial.ConsumedWards)
	}
	near(t, otfHyb.Ticks[0].Forecast.NormalMin, 175, 1e-9) // (100+17)*1.5 = 175.5 -> 175
	if len(otfHyb.Ticks[0].ConsumedWards) != 1 || otfHyb.Ticks[0].ConsumedWards[0] != "OT Trap" {
		t.Fatalf("OT trap should be consumed on tick 1: %v", otfHyb.Ticks[0].ConsumedWards)
	}
	near(t, otfHyb.Ticks[1].Forecast.NormalMin, 117, 1e-9)
	near(t, otfHyb.Ticks[2].Forecast.NormalMin, 117, 1e-9)

	// 3. Shared crit vs independent crit: 2 ticks of 100, HP=350, crit=0.5 (mult 2.0 => crit tick 200).
	// Shared crit: total is 200 (p=0.5) or 400 (p=0.5) => KO prob = 0.5!
	// Independent crit: total 200 (0.25), 300 (0.50), 400 (0.25) => KO prob = 0.25!
	dotCrit := Spell{
		Name:     "Crit DoT",
		School:   SchoolFire,
		Accuracy: 100,
		Type:     SpellDamageOverTime,
		OverTime: &OverTimeSpec{TotalMin: 200, TotalMax: 200, NumRounds: 2},
	}
	casterCrit := Caster{Level: 100, CriticalBonus: 50}
	otfShared, err := ForecastOverTime(dotCrit, casterCrit, Target{HP: 350, Level: 100}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, otfShared.KillOnHitProbability, 0.5, 1e-9)

	dotCrit.OverTime.IndependentCrit = true
	otfIndep, err := ForecastOverTime(dotCrit, casterCrit, Target{HP: 350, Level: 100}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, otfIndep.KillOnHitProbability, 0.25, 1e-9)
}

func TestBlockedTickLeavesOlderPrismAndTrap(t *testing.T) {
	target := Target{Effects: []Effect{
		{Kind: Ward, School: SchoolIce, Amount: 30},
		{Kind: Prism, School: SchoolFire, ConvertTo: SchoolIce},
		{Kind: Ward, School: SchoolFire, Amount: -100},
	}}
	first, remaining, _ := ResolveDamageTick(SchoolFire, 100, 0, target, DefaultRules())
	target.Effects = remaining
	second, _, _ := ResolveDamageTick(SchoolFire, 100, 0, target, DefaultRules())
	if first != 0 || second != 130 {
		t.Fatalf("blocked and unblocked ticks = %g, %g, want 0, 130", first, second)
	}
}

func TestMultiHitEnchantSplitAndCoupledCrit(t *testing.T) {
	// Balance Hydra with +300 Epic -> +100 per head, Balance gear dmg applies to all 3 heads,
	// Fireblade applies only to Fire head.
	hydra := Spell{
		Name:     "Hydra",
		School:   SchoolBalance,
		Accuracy: 100,
		Enchant:  300,
		Type:     SpellMultiHit,
		MultiHit: &MultiHitSpec{
			Hits: []SubHitSpec{
				{Name: "Fire Head", School: SchoolFire, Min: 100, Max: 100},
				{Name: "Ice Head", School: SchoolIce, Min: 100, Max: 100},
				{Name: "Storm Head", School: SchoolStorm, Min: 100, Max: 100},
			},
		},
	}
	c := Caster{
		Level:          100,
		School:         SchoolBalance,
		DamageBySchool: map[School]float64{SchoolBalance: 50},
		Effects:        []Effect{{Name: "Fireblade", Kind: Charm, Amount: 40, School: SchoolFire}},
	}
	mhf, err := ForecastMultiHit(hydra, c, Target{HP: 10000, Level: 100}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	// Each head base: (100+100)*1.5 = 300; Fire head *1.4 = 420. Total = 1020.
	near(t, mhf.SubHits[0].Forecast.NormalMin, 420, 1e-9)
	near(t, mhf.SubHits[1].Forecast.NormalMin, 300, 1e-9)
	near(t, mhf.SubHits[2].Forecast.NormalMin, 300, 1e-9)
	near(t, mhf.NormalMin, 1020, 1e-9)

	// Coupled caster crit roll U ~ Uniform(0,1) with independent target block rolls!
	// 2 hits of 100, critRoll=0.8, block=0.25 => mult=2.0 (Wait: set ratings so critRoll=0.8, block=0.25 directly via Bonus).
	twoHit := Spell{
		Name:     "Minotaur",
		School:   SchoolMyth,
		Accuracy: 100,
		Type:     SpellMultiHit,
		MultiHit: &MultiHitSpec{
			Hits: []SubHitSpec{
				{School: SchoolMyth, Min: 100, Max: 100},
				{School: SchoolMyth, Min: 100, Max: 100},
			},
		},
	}
	// CriticalBonus=80, BlockBonus=25, ratings=0 -> critRoll=0.8, block=0.25, mult=2.0!
	// Both crit => 400 damage, prob = 0.8 * 0.75 * 0.75 = 0.45!
	// (If crit were independent per hit, P(both crit) would be (0.8*0.75)^2 = 0.36.)
	mhCrit, err := ForecastMultiHit(twoHit, Caster{Level: 100, CriticalBonus: 80}, Target{HP: 350, Level: 100, BlockBonus: 25}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, mhCrit.KillOnHitProbability, 0.45, 1e-9)
}

func TestAOESplitModesAndDrainHealSum(t *testing.T) {
	// SplitDivide across 2 targets: 200+100 -> 100+50 = 150 each.
	divSpell := Spell{
		Name:            "Divided Hit",
		School:          SchoolFire,
		Min:             200,
		Max:             200,
		Enchant:         100,
		Accuracy:        100,
		TargetSplitMode: SplitDivide,
	}
	div, err := ForecastAOE(divSpell, Caster{}, []Target{{HP: 500}, {HP: 500}}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, div.Targets[0].Forecast.NormalMin, 150, 1e-9)
	near(t, div.Targets[1].Forecast.NormalMin, 150, 1e-9)

	// SplitSelectTarget default 0.75^(N-1): 2 targets -> 0.75 * 200 = 150.
	selSpell := Spell{
		Name:            "Select Target",
		School:          SchoolStorm,
		Min:             200,
		Max:             200,
		Accuracy:        100,
		TargetSplitMode: SplitSelectTarget,
	}
	sel, err := ForecastAOE(selSpell, Caster{}, []Target{{HP: 500}, {HP: 500}}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, sel.Targets[0].Forecast.NormalMin, 150, 1e-9)

	// Custom SelectTargetValues override.
	selSpell.SelectTargetValues = []float64{1.0, 0.6}
	selCustom, err := ForecastAOE(selSpell, Caster{}, []Target{{HP: 500}, {HP: 500}}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, selCustom.Targets[0].Forecast.NormalMin, 120, 1e-9)

	// AoE drain sums heal across all targets (Scarecrow hitting 3 enemies).
	scarecrow := Spell{
		Name:     "Scarecrow",
		School:   SchoolDeath,
		Min:      400,
		Max:      400,
		Accuracy: 100,
		Type:     SpellDrain,
		Drain:    &DrainSpec{HealFraction: 0.5},
	}
	aoeDrain, err := ForecastAOE(scarecrow, Caster{}, []Target{{HP: 100}, {HP: 100}, {HP: 100}}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, aoeDrain.TotalExpectedHeal, 600, 1e-9) // 3 * 200
	near(t, aoeDrain.TotalHealNormalMin, 600, 1e-9)
	near(t, aoeDrain.TotalHealNormalMax, 600, 1e-9)
}

func TestArchmasterySchoolPipsComplete(t *testing.T) {
	pool := PipPool{
		Shadow: 2, // shadow pips excluded from X-pip total
		School: map[School]int{SchoolIce: 1},
	}
	if got := AvailablePipsForSchool(pool, SchoolStorm, SchoolStorm); got != 2 {
		t.Fatalf("Storm casting Storm w/ Ice pip = %d, want 2", got)
	}
	if got := AvailablePipsForSchool(pool, SchoolStorm, SchoolIce); got != 2 {
		t.Fatalf("Storm casting Ice w/ Ice pip = %d, want 2", got)
	}
	if got := AvailablePipsForSchool(pool, SchoolStorm, SchoolFire); got != 1 {
		t.Fatalf("Storm casting Fire w/ Ice pip = %d, want 1", got)
	}
	firePool := PipPool{School: map[School]int{SchoolFire: 1}}
	if got := AvailablePipsForSchool(firePool, SchoolFire, SchoolIce); got != 1 {
		t.Fatalf("Fire casting Ice w/ Fire pip = %d, want 1", got)
	}
	firePool.Mastery = []School{SchoolIce}
	if got := AvailablePipsForSchool(firePool, SchoolFire, SchoolIce); got != 2 {
		t.Fatalf("Fire casting Ice w/ Fire pip + Ice mastery = %d, want 2", got)
	}
}

func TestShadowPactBacklash(t *testing.T) {
	cases := []struct {
		level, rounds int
		early         bool
		maxHP         float64
		wantPct       float64
		wantDmg       float64
	}{
		{1, 0, false, 1000, 0, 0},
		{2, 0, false, 1000, 10, 100},
		{3, 0, false, 1000, 20, 200},
		{4, 0, false, 1000, 30, 300},
		{1, 2, true, 1000, 20, 200},
		{3, 1, true, 1005, 30, 301}, // trunc(1005*0.30) = 301
		{0, -3, true, -50, 0, 0},    // clamped
		{9, 0, false, 1000, 30, 300},
	}
	for _, tc := range cases {
		pct, dmg := ShadowPactBacklash(tc.level, tc.rounds, tc.early, tc.maxHP)
		if pct != tc.wantPct || dmg != tc.wantDmg {
			t.Errorf("ShadowPactBacklash(%d,%d,%v,%v) = (%v,%v), want (%v,%v)",
				tc.level, tc.rounds, tc.early, tc.maxHP, pct, dmg, tc.wantPct, tc.wantDmg)
		}
	}
}

func TestBinaryPercentStepPrecision(t *testing.T) {
	if got := binaryPercentStep(100, 0.15, true); got != 115 {
		t.Fatalf("binaryPercentStep(100, 0.15, true) = %v, want 115", got)
	}
	r32 := DefaultRules()
	r32.Rounding.UseSinglePrecision = true
	f := ForecastDirect(fixedSpell(SchoolFire, 100), Caster{
		Effects: []Effect{{Name: "Blade", Kind: Charm, Amount: 15, School: SchoolFire}},
	}, Target{}, r32)
	near(t, f.NormalMin, 115, 1e-9)
	if math.Abs(binaryPercentStep(100, -0.15, true)-85) > 1e-9 {
		t.Fatalf("100 at -15%% float32 should be 85, got %v", binaryPercentStep(100, -0.15, true))
	}
}
