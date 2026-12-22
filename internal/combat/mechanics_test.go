package combat

import (
	"errors"
	"math"
	"testing"
)

func stepIndex(steps []Step, name string) int {
	for i, s := range steps {
		if s.Name == name {
			return i
		}
	}
	return -1
}

func fixedSpell(school School, base float64) Spell {
	return Spell{Name: "fixed", School: school, Min: base, Max: base, Accuracy: 100}
}

func TestEnchantBeforeGearAndFlatDamageAfterGear(t *testing.T) {
	sp := fixedSpell(SchoolFire, 100)
	sp.Enchant = 100
	c := Caster{Damage: 100, FlatDamage: 50, Effects: []Effect{{Name: "blade", Kind: Charm, Amount: 25}}}
	f := ForecastDirect(sp, c, Target{}, DefaultRules())
	// Enchant behaves like Sun damage and is included before gear percent:
	// (100+100)*2=400. Jewel-style flat damage is then added and is still
	// multiplied by hanging buffs: (400+50)*1.25=562 after truncation.
	near(t, f.Branches[0].Damage, 562, 1e-9)
}

func TestReverseOrderedTargetWardsAffectTruncation(t *testing.T) {
	sp := fixedSpell(SchoolFire, 101)
	tg := Target{Effects: []Effect{
		{Name: "old trap", Kind: Ward, Amount: 33, Order: 1},
		{Name: "new shield", Kind: Ward, Amount: -25, Order: 2},
	}}
	f := ForecastDirect(sp, Caster{}, tg, DefaultRules())
	// Target effects are newest-first: trunc(101*.75)=75, then
	// trunc(75*1.33)=99. Applying them oldest-first would produce 100.
	near(t, f.Branches[0].Damage, 99, 1e-9)
	steps := f.Branches[0].Steps
	shield := stepIndex(steps, "new shield")
	trap := stepIndex(steps, "old trap")
	if shield < 0 || trap < 0 || shield > trap {
		t.Fatalf("target wards were not newest-first: shield=%d trap=%d steps=%+v", shield, trap, steps)
	}
}

func TestEqualOrderTargetEffectsReverseInputOrder(t *testing.T) {
	sp := fixedSpell(SchoolFire, 101)
	tg := Target{Effects: []Effect{
		{Name: "first applied", Kind: Ward, Amount: 33},
		{Name: "second applied", Kind: Ward, Amount: -25},
	}}
	f := ForecastDirect(sp, Caster{}, tg, DefaultRules())
	steps := f.Branches[0].Steps
	if stepIndex(steps, "second applied") > stepIndex(steps, "first applied") {
		t.Fatalf("equal-order target effects did not reverse input order: %+v", steps)
	}
}

func TestCasterCharmsUseApplicationOrder(t *testing.T) {
	sp := fixedSpell(SchoolFire, 100)
	c := Caster{Effects: []Effect{
		{Name: "first blade", Kind: Charm, Amount: 10, Order: 1},
		{Name: "second blade", Kind: Charm, Amount: 20, Order: 2},
	}}
	f := ForecastDirect(sp, c, Target{}, DefaultRules())
	steps := f.Branches[0].Steps
	first := stepIndex(steps, "first blade")
	second := stepIndex(steps, "second blade")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("caster charms were not oldest-first: first=%d second=%d steps=%+v", first, second, steps)
	}
}

func TestPrismChangesOnlySubsequentTargetMatching(t *testing.T) {
	sp := fixedSpell(SchoolFire, 100)
	tg := Target{Effects: []Effect{
		{Name: "older ice shield", Kind: Ward, Amount: -50, School: SchoolIce, Order: 1},
		{Name: "fire prism", Kind: Prism, School: SchoolFire, ConvertTo: SchoolIce, Order: 2},
		{Name: "newer fire shield", Kind: Ward, Amount: -50, School: SchoolFire, Order: 3},
	}}
	f := ForecastDirect(sp, Caster{}, tg, DefaultRules())
	// Newest-first: the newer Fire shield sees pre-conversion Fire damage; the
	// prism then converts the check school; the older Ice shield sees converted
	// Ice damage. 100*.5*.5=25.
	near(t, f.Branches[0].Damage, 25, 1e-9)
	steps := f.Branches[0].Steps
	fireShield := stepIndex(steps, "newer fire shield")
	prism := stepIndex(steps, "fire prism")
	iceShield := stepIndex(steps, "older ice shield")
	if !(fireShield >= 0 && fireShield < prism && prism < iceShield) {
		t.Fatalf("bad prism sequence fire=%d prism=%d ice=%d steps=%+v", fireShield, prism, iceShield, steps)
	}
}

func TestPrismSelectsTargetGearInConvertedSchool(t *testing.T) {
	sp := fixedSpell(SchoolFire, 100)
	c := Caster{FlatDamageBySchool: map[School]float64{SchoolFire: 20, SchoolIce: 100}}
	tg := Target{
		Effects:            []Effect{{Name: "fire prism", Kind: Prism, School: SchoolFire, ConvertTo: SchoolIce}},
		ResistBySchool:     map[School]float64{SchoolFire: 0, SchoolIce: 50},
		FlatResistBySchool: map[School]float64{SchoolFire: 0, SchoolIce: 10},
	}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	// Outgoing flat uses the original Fire school (+20). Incoming flat and
	// percent resist use post-prism Ice: (100+20-10)*.5=55.
	near(t, f.Branches[0].Damage, 55, 1e-9)
	if f.FinalSchool != SchoolIce {
		t.Fatalf("final school %q", f.FinalSchool)
	}
	near(t, f.EffectiveResist, 50, 1e-9)
}

func TestDuplicateVariantSemantics(t *testing.T) {
	sp := fixedSpell(SchoolFire, 100)
	c := Caster{Effects: []Effect{
		{Name: "blade copy 1", Kind: Charm, Amount: 40, Order: 1, Variant: "trained-blade"},
		{Name: "blade copy 2", Kind: Charm, Amount: 40, Order: 2, Variant: "trained-blade"},
	}}
	f := ForecastDirect(sp, c, Target{}, DefaultRules())
	near(t, f.Branches[0].Damage, 140, 1e-9)

	c.Effects = append(c.Effects, Effect{Name: "item blade", Kind: Charm, Amount: 40, Order: 3, Variant: "item-blade"})
	f = ForecastDirect(sp, c, Target{}, DefaultRules())
	near(t, f.Branches[0].Damage, 196, 1e-9)

	// Variant is authoritative even when displayed amounts differ. The newer
	// copy fires first on the target side; the older copy of the same variant is
	// then suppressed.
	tg := Target{Effects: []Effect{
		{Name: "small trap", Kind: Ward, Amount: 30, Order: 1, Variant: "same-card"},
		{Name: "large trap", Kind: Ward, Amount: 70, Order: 2, Variant: "same-card"},
	}}
	f = ForecastDirect(sp, Caster{}, tg, DefaultRules())
	near(t, f.Branches[0].Damage, 170, 1e-9)
}

func TestNegativeStatsActAsBoosts(t *testing.T) {
	sp := fixedSpell(SchoolFire, 100)
	c := Caster{Damage: -20, Pierce: 20}
	tg := Target{AuraResist: -25, FlatResist: -10, Resist: -50}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	// 100*.8 (negative damage) *1.25 (negative target aura) +10 (negative flat
	// resist) *1.5 (negative percent resist) =165.
	near(t, f.Branches[0].Damage, 165, 1e-9)
	near(t, f.EffectiveResist, -50, 1e-9)
	if f.Pierce.Resist != 0 || f.Pierce.Unused != 20 {
		t.Fatalf("negative defenses must not consume pierce and unused pierce must not boost: %+v", f.Pierce)
	}
}

func TestPierceConsumesAuraShieldThenRawResist(t *testing.T) {
	sp := fixedSpell(SchoolFire, 1000)
	c := Caster{Pierce: 80}
	tg := Target{AuraResist: 20, Resist: 40, Effects: []Effect{{Name: "tower", Kind: Ward, Amount: -50}}}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	if f.Pierce.Aura != 20 || f.Pierce.Wards != 50 || f.Pierce.Resist != 10 || f.Pierce.Unused != 0 {
		t.Fatalf("bad pierce allocation %+v", f.Pierce)
	}
	near(t, f.EffectiveResist, 30, 1e-9)
	near(t, f.Branches[0].Damage, 700, 1e-9)
}

func TestUnusedPierceDoesNotBoost(t *testing.T) {
	sp := fixedSpell(SchoolFire, 100)
	c := Caster{Pierce: 50}
	tg := Target{Resist: 10}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	near(t, f.Branches[0].Damage, 100, 1e-9)
	if f.Pierce.Resist != 10 || f.Pierce.Unused != 40 {
		t.Fatalf("bad unused-pierce ledger %+v", f.Pierce)
	}
}

func TestConfigurableRounding(t *testing.T) {
	sp := fixedSpell(SchoolFire, 50)
	caster := Caster{Effects: []Effect{
		{Name: "five A", Kind: Charm, Amount: 5, Order: 1, Variant: "a"},
		{Name: "five B", Kind: Charm, Amount: 5, Order: 2, Variant: "b"},
	}}

	each := DefaultRules()
	f := ForecastDirect(sp, caster, Target{}, each)
	near(t, f.Branches[0].Damage, 54, 1e-9) // trunc(52.5)=52 then trunc(54.6)=54

	finalOnly := DefaultRules()
	finalOnly.Rounding = RoundingPolicy{Mode: RoundTruncate, Quantum: 1, EachStep: false}
	f = ForecastDirect(sp, caster, Target{}, finalOnly)
	near(t, f.Branches[0].Damage, 55, 1e-9) // trunc(50*1.05*1.05)=trunc(55.125)

	legacyFinalOnly := DefaultRules()
	legacyFinalOnly.TruncateEachStep = false
	f = ForecastDirect(sp, caster, Target{}, legacyFinalOnly)
	near(t, f.Branches[0].Damage, 55, 1e-9)

	nearest := DefaultRules()
	nearest.Rounding = RoundingPolicy{Mode: RoundNearest, Quantum: 1, EachStep: true}
	f = ForecastDirect(sp, caster, Target{}, nearest)
	near(t, f.Branches[0].Damage, 56, 1e-9) // 52.5->53 then 55.65->56

	none := DefaultRules()
	none.Rounding = RoundingPolicy{Mode: RoundNone, Quantum: 1, EachStep: false}
	f = ForecastDirect(sp, caster, Target{}, none)
	near(t, f.Branches[0].Damage, 55.125, 1e-9)
}

func TestCriticalOccursBeforeFinalOnlyRounding(t *testing.T) {
	sp := fixedSpell(SchoolFire, 50)
	caster := Caster{Effects: []Effect{{Name: "five", Kind: Charm, Amount: 5, Variant: "a"}}}

	finalOnly := DefaultRules()
	finalOnly.Rounding = RoundingPolicy{Mode: RoundTruncate, Quantum: 1, EachStep: false}
	f := ForecastDirect(sp, caster, Target{}, finalOnly)
	// Fixed spell: branch zero normal, branch one critical. Critical x2 is
	// applied to the unrounded 52.5 before the single final truncation.
	near(t, f.Branches[0].Damage, 52, 1e-9)
	near(t, f.Branches[1].Damage, 105, 1e-9)

	each := DefaultRules()
	f = ForecastDirect(sp, caster, Target{}, each)
	near(t, f.Branches[0].Damage, 52, 1e-9)
	near(t, f.Branches[1].Damage, 104, 1e-9)
}

func TestCriticalJointRollAndMultiplier(t *testing.T) {
	d := CriticalProbability(100, 300, 100)
	near(t, d.CriticalRollChance, .9, 1e-12)
	near(t, d.BlockChance, .1, 1e-12)
	near(t, d.SuccessfulChance, .81, 1e-12)
	near(t, d.Multiplier, 1.5, 1e-12)

	// The rating model does not invent block for a zero-block target merely
	// because the first critical roll is capped at 95%.
	d = CriticalProbability(100, 100, 0)
	near(t, d.CriticalRollChance, .95, 1e-12)
	near(t, d.BlockChance, 0, 1e-12)
	near(t, d.SuccessfulChance, .95, 1e-12)

	chance, mult := Critical(100, 300, 100)
	near(t, chance, .9, 1e-12)
	near(t, mult, 1.5, 1e-12)
}

func TestCriticalUsesSeparateAttackerAndTargetLevelsAndFlatBonuses(t *testing.T) {
	d := CriticalProbabilityDetailed(50, 100, 300, 100, 0, 0, DefaultCriticalConfig())
	// Base ratios are .9/.1 at level 100, but the level-50 attacker halves only
	// the critical side: .9*.5=.45; block remains .1.
	near(t, d.CriticalRollChance, .45, 1e-12)
	near(t, d.BlockChance, .1, 1e-12)
	near(t, d.SuccessfulChance, .405, 1e-12)

	d = CriticalProbabilityDetailed(100, 50, 300, 100, 0, 0, DefaultCriticalConfig())
	near(t, d.CriticalRollChance, .9, 1e-12)
	near(t, d.BlockChance, .05, 1e-12)

	// Flat bonuses are percent-point additions after the ratio and before the
	// median clamp; they are not ratings in the denominator.
	d = CriticalProbabilityDetailed(100, 100, 300, 100, 10, 5, DefaultCriticalConfig())
	near(t, d.CriticalRollChance, .95, 1e-12) // 1.0 clamped
	near(t, d.BlockChance, .15, 1e-12)

	// A level-zero target cannot block through rating in this model.
	d = CriticalProbabilityDetailed(100, 0, 300, 100, 0, 0, DefaultCriticalConfig())
	near(t, d.BlockChance, 0, 1e-12)
	near(t, d.SuccessfulChance, .9, 1e-12)
}

func TestAccuracyHelpers(t *testing.T) {
	near(t, AccuracyChance(85, 10), .95, 1e-12)
	near(t, AccuracyChance(100, 30), 1, 1e-12)
	near(t, AccuracyChance(20, -50), 0, 1e-12)
	near(t, AccuracyPercent(85, 10), 95, 1e-12)
}

func TestPerBranchLedgersAreIndependentAndCriticalIsLast(t *testing.T) {
	sp := Spell{School: SchoolFire, Min: 80, Max: 120, Accuracy: 100}
	c := Caster{Level: 100, Critical: 300}
	tg := Target{Level: 100, Block: 100}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	if len(f.Branches) != 10 {
		t.Fatalf("got %d branches", len(f.Branches))
	}
	for i, b := range f.Branches {
		if b.Critical != (i%2 == 1) {
			t.Fatalf("branch %d broke roll-normal/critical alternating compatibility order", i)
		}
	}
	criticalSteps := func(steps []Step) int {
		n := 0
		for _, s := range steps {
			if s.Name == "critical hit" {
				n++
			}
		}
		return n
	}
	if criticalSteps(f.Branches[0].Steps) != 0 || criticalSteps(f.Branches[5].Steps) != 1 {
		t.Fatalf("critical ledger entries incorrect")
	}
	if f.Branches[5].Steps[len(f.Branches[5].Steps)-1].Name != "critical hit" {
		t.Fatalf("critical is not the last critical-branch step: %+v", f.Branches[5].Steps)
	}
	f.Branches[0].Steps[0].After = -99999
	if f.Branches[5].Steps[0].After == -99999 {
		t.Fatal("branch step ledgers share backing storage")
	}
	if len(f.Branches[0].Pierce.Allocations) > 0 {
		f.Branches[0].Pierce.Allocations[0].Used = -99999
		if f.Branches[5].Pierce.Allocations[0].Used == -99999 {
			t.Fatal("branch pierce ledgers share backing storage")
		}
	}
	near(t, f.CriticalChance, .81, 1e-12)
}

func TestFiniteRollDistribution(t *testing.T) {
	dist := RollDistribution(65, 105)
	if len(dist) != BaseRollCount {
		t.Fatalf("got %d outcomes", len(dist))
	}
	var total float64
	for _, outcome := range dist {
		total += outcome.Probability
		near(t, outcome.Probability, .2, 1e-12)
	}
	near(t, total, 1, 1e-12)
	fixed := RollDistribution(100, 100)
	if len(fixed) != 1 || fixed[0].Value != 100 || fixed[0].Probability != 1 {
		t.Fatalf("bad fixed distribution %+v", fixed)
	}
}

func TestSchoolMatching(t *testing.T) {
	if !(Effect{School: SchoolFire}).Matches(SchoolFire) {
		t.Fatal("exact school should match")
	}
	if !(Effect{School: " fire "}).Matches(SchoolFire) {
		t.Fatal("school matching should normalize case and whitespace")
	}
	if !(Effect{}).Matches(SchoolStorm) {
		t.Fatal("empty school should be universal")
	}
	if (Effect{School: SchoolIce}).Matches(SchoolFire) {
		t.Fatal("different schools should not match")
	}
}

func TestUnsupportedSpellFamilies(t *testing.T) {
	// Empty-spec calls and unmodeled modern mechanics must return typed
	// UnsupportedSpellTypeError rather than fabricating pseudo-exact output.
	for _, typ := range []SpellType{SpellHealing, SpellDrain, SpellDamageOverTime, SpellHealOverTime, SpellPerPip, SpellMultiHit, SpellGambit, SpellShadowPact, SpellFusion} {
		_, err := ForecastSpell(Spell{Type: typ}, Caster{}, Target{}, DefaultRules())
		if err == nil {
			t.Fatalf("%s unexpectedly succeeded without required spec", typ)
		}
		got, ok := IsUnsupportedSpellType(err)
		if !ok || got != typ {
			t.Fatalf("bad unsupported error for %s: %v", typ, err)
		}
		if !errors.Is(err, ErrUnsupportedSpellType) {
			t.Fatalf("unsupported error for %s does not match sentinel", typ)
		}
	}
	if err := ValidateSpellType(SpellDirectDamage); err != nil {
		t.Fatalf("direct damage should validate: %v", err)
	}
	if err := ValidateSpellType(SpellDamageOverTime); err != nil {
		t.Fatalf("damage-over-time should validate when spec is provided: %v", err)
	}
	for _, typ := range []SpellType{SpellGambit, SpellShadowPact, SpellFusion} {
		if err := ValidateSpellType(typ); err == nil {
			t.Fatalf("%s should remain explicitly unsupported", typ)
		}
	}
	f, err := ForecastSpell(Spell{Min: 100, Max: 100, Accuracy: 100}, Caster{}, Target{}, DefaultRules())
	if err != nil || len(f.Branches) != 2 {
		t.Fatalf("direct dispatch failed branches=%d err=%v", len(f.Branches), err)
	}
}

func TestBranchProbabilitiesUseJointCriticalSuccess(t *testing.T) {
	sp := fixedSpell(SchoolFire, 100)
	c := Caster{Level: 100, Critical: 300}
	tg := Target{Level: 100, Block: 100}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	if len(f.Branches) != 2 {
		t.Fatalf("got %d branches", len(f.Branches))
	}
	near(t, f.Branches[0].Probability, .19, 1e-12) // no crit or blocked crit
	near(t, f.Branches[1].Probability, .81, 1e-12) // crit roll yes AND block roll no
	var sum float64
	for _, b := range f.Branches {
		sum += b.Probability
	}
	if math.Abs(sum-1) > 1e-12 {
		t.Fatalf("probabilities sum to %.12g", sum)
	}
}

func TestBinaryFloat32PercentOperationOrder(t *testing.T) {
	// The resolver helper at VA 0x1420f7d70 does not evaluate x*(1+p). It
	// separately executes mulss for x*p and addss for x+(x*p), then truncates
	// with cvttss2si. At x=100,p=.15 the float32 product is exactly 15, so the
	// result is 115. A direct float64/factorized calculation of 100*1.15 is
	// slightly below 115 and truncates to 114.
	sp := fixedSpell(SchoolFire, 100)
	caster := Caster{Effects: []Effect{{Name: "fifteen", Kind: Charm, Amount: 15, Variant: "binary-float32-order"}}}
	strict := DefaultRules()
	strict.Rounding.UseSinglePrecision = true
	f := ForecastDirect(sp, caster, Target{}, strict)
	near(t, f.Branches[0].Damage, 115, 1e-9)

	// DefaultRules intentionally remains the compatibility configuration used
	// by inverse inference; strict binary float32 arithmetic is opt-in because
	// it exposes hardware rounding boundaries such as float32(-0.6).
	f = ForecastDirect(sp, caster, Target{}, DefaultRules())
	if f.Branches[0].Damage != 115 && f.Branches[0].Damage != 114 {
		t.Fatalf("unexpected compatibility result %.12g", f.Branches[0].Damage)
	}
}
