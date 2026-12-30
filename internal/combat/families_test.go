package combat

import (
	"math"
	"testing"
)

func TestHealingModifiersAndUnblockedCrit(t *testing.T) {
	sp := Spell{
		Name:   "Satyr",
		School: SchoolLife,
		Min:    860,
		Max:    860,
		Type:   SpellHealing,
	}
	// Self-heal: outgoing +30% and incoming +20% both apply; Infection -50% ward applies.
	c := Caster{Level: 100, School: SchoolLife, HealOut: 30, Critical: 300}
	tg := Target{
		Level:  100,
		HealIn: 20,
		Block:  100, // does NOT block critical heal, DOES attenuate multiplier to 1.5
		Effects: []Effect{
			{Name: "Infection", Kind: Ward, Amount: -50},
		},
	}
	hf := ForecastHeal(sp, c, tg, DefaultRules())
	// 860 * 1.30 = 1118 ; 1118 * 1.20 = 1341 ; 1341 * 0.50 = 670
	near(t, hf.NormalMin, 670, 1e-9)
	near(t, hf.NormalMax, 670, 1e-9)
	// Critical chance is unblocked: 300 / (300 + 100/3) = 0.9
	near(t, hf.CriticalChance, 0.9, 1e-9)
	// Critical multiplier attenuated by target block: 2 - 100/(300/3+100) = 1.5
	near(t, hf.CriticalMultiplier, 1.5, 1e-9)
	near(t, hf.CritMin, 1005, 1e-9)

	// Verify ForecastSpell dispatch populates Forecast.Heal cleanly.
	f, err := ForecastSpell(sp, c, tg, DefaultRules())
	if err != nil {
		t.Fatalf("ForecastSpell(healing): %v", err)
	}
	if f.SpellType != SpellHealing || f.Heal == nil || f.NormalMin != 670 {
		t.Fatalf("unexpected healing dispatch: %+v", f)
	}
}

func TestDrainHalfReturnAndHealStatsToggle(t *testing.T) {
	sp := Spell{
		Name:     "Vampire",
		School:   SchoolDeath,
		Min:      350,
		Max:      350,
		Accuracy: 85,
		Type:     SpellDrain,
		Drain:    &DrainSpec{HealFraction: 0.5},
	}
	c := Caster{Level: 100, School: SchoolDeath, Damage: 20, HealOut: 50, Accuracy: 15}
	tg := Target{HP: 1000}

	df := ForecastDrain(sp, c, tg, DefaultRules())
	// 350 * 1.20 = 420 damage; 50% drain = 210 heal (HealOut ignored by default).
	near(t, df.Damage.NormalMin, 420, 1e-9)
	near(t, df.HealNormalMin, 210, 1e-9)

	withHeal := DefaultRules()
	withHeal.DrainApplyHealStats = true
	df2 := ForecastDrain(sp, c, tg, withHeal)
	near(t, df2.HealNormalMin, 315, 1e-9) // 210 * 1.50
}

func TestPerPipTempestAndAvailablePips(t *testing.T) {
	pool := PipPool{
		Regular: 2,
		Power:   2,
		School:  map[School]int{SchoolStorm: 1, SchoolIce: 1},
	}
	// Caster is Fire casting Storm: regular=2, power=2 (off-school => 2),
	// storm school pip=1 (matches spell => 2), ice school pip=1 (neither => 1) => 7.
	if got := AvailablePipsForSchool(pool, SchoolFire, SchoolStorm); got != 7 {
		t.Fatalf("available pips = %d, want 7", got)
	}
	sp := Spell{
		Name:     "Tempest",
		School:   SchoolStorm,
		Accuracy: 70,
		Type:     SpellPerPip,
		Enchant:  100,
		PerPip: &PerPipSpec{
			DamagePerPipMin: 80,
			DamagePerPipMax: 80,
		},
	}
	c := Caster{School: SchoolStorm, Damage: 50, Accuracy: 30}
	tg := Target{HP: 1000}
	// Storm caster: regular=2, power=4, storm=2, ice=2 (primary school Storm) => 10 pips * 80 = 800 base; +100 enchant = 900; *1.5 = 1350
	f, err := ForecastPerPip(sp, pool, c, tg, DefaultRules())
	if err != nil {
		t.Fatalf("ForecastPerPip: %v", err)
	}
	near(t, f.NormalMin, 1350, 1e-9)
	if f.SpellType != SpellPerPip {
		t.Fatalf("spell type = %q", f.SpellType)
	}

	// Exact band selection.
	sp.PerPip = &PerPipSpec{
		PipsSpent: 3,
		Bands: []PipBand{
			{Pips: 1, Min: 100, Max: 100},
			{Pips: 3, Min: 300, Max: 300},
		},
	}
	sp.Enchant = 0
	f2, err := ForecastPerPip(sp, PipPool{}, Caster{}, Target{}, DefaultRules())
	if err != nil || f2.NormalMin != 300 {
		t.Fatalf("exact band failed: %v %+v", err, f2)
	}
}

func TestCriticalDotSpendsAbsorbBeforeNextTick(t *testing.T) {
	sp := Spell{School: SchoolDeath, Type: SpellDamageOverTime,
		OverTime: &OverTimeSpec{TotalMax: 300, NumRounds: 3}}
	f, err := ForecastSpell(sp, Caster{Level: 100, Critical: 100}, Target{Absorb: 150}, DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	near(t, f.NormalMax, 150, 0)
	near(t, f.CritMax, 450, 0)
	near(t, f.OverTime.Ticks[1].Forecast.CritMin, 200, 0)
}

func TestDeerKnightEpicWithPlague(t *testing.T) {
	// Resolver cast with +128% damage, 27 flat and Plague. The hanging
	// parameter was 738 before crit and 1123 / 1080 after each target's block.
	sp := Spell{Name: "Deer Knight", School: SchoolDeath, Type: SpellDamageOverTime, Accuracy: 100, Enchant: 300,
		OverTime: &OverTimeSpec{HasInitial: true, InitialMin: 300, InitialMax: 300, TotalMin: 270, TotalMax: 270, NumRounds: 3}}
	c := Caster{Level: 161, Damage: 128, FlatDamage: 27, Critical: 651, Pierce: 26,
		Effects: []Effect{{Name: "Plague", Kind: Charm, Amount: -25}}}
	for _, tc := range []struct {
		resist, block, initial, critInitial, tick, critTick float64
	}{
		{35, 198, 717, 1091, 223, 340},
		{45, 250, 639, 935, 199, 291},
	} {
		f, err := ForecastSpell(sp, c, Target{Resist: tc.resist, Block: tc.block, HP: 4000}, DefaultRules())
		if err != nil {
			t.Fatal(err)
		}
		near(t, f.OverTime.Initial.Forecast.NormalMin, tc.initial, 0)
		near(t, f.OverTime.Initial.Forecast.CritMin, tc.critInitial, 0)
		for _, tick := range f.OverTime.Ticks {
			near(t, tick.Forecast.NormalMin, tc.tick, 0)
			near(t, tick.Forecast.CritMin, tc.critTick, 0)
		}
		near(t, f.NormalMax, tc.initial+3*tc.tick, 0)
		near(t, f.CritMax, tc.critInitial+3*tc.critTick, 0)
	}
}

func TestOverTimeDoTWardConsumptionAndCumulativeKO(t *testing.T) {
	// Fire Elf: 100 initial + 210 over 3 rounds (70/tick).
	// Blade +35% persists across all pulses; Tower Shield -50% consumes on initial hit only.
	sp := Spell{
		Name:     "Fire Elf",
		School:   SchoolFire,
		Accuracy: 100,
		Type:     SpellDamageOverTime,
		OverTime: &OverTimeSpec{
			HasInitial: true,
			InitialMin: 100,
			InitialMax: 100,
			TotalMin:   210,
			TotalMax:   210,
			NumRounds:  3,
		},
	}
	c := Caster{
		School:  SchoolFire,
		Effects: []Effect{{Name: "Fireblade", Kind: Charm, Amount: 35, School: SchoolFire}},
	}
	tg := Target{
		HP:      300,
		Effects: []Effect{{Name: "Tower Shield", Kind: Ward, Amount: -50}},
	}
	otf, err := ForecastOverTime(sp, c, tg, DefaultRules())
	if err != nil {
		t.Fatalf("ForecastOverTime: %v", err)
	}
	if otf.Initial == nil {
		t.Fatal("missing initial hit")
	}
	// Initial: 100 * 1.35 = 135 ; * 0.50 = 67
	near(t, otf.Initial.Forecast.NormalMin, 67, 1e-9)
	if len(otf.Initial.ConsumedWards) != 1 || otf.Initial.ConsumedWards[0] != "Tower Shield" {
		t.Fatalf("initial consumed = %v, want [Tower Shield]", otf.Initial.ConsumedWards)
	}
	// Each tick: 70 * 1.35 = 94 (shield already gone, blade persists!)
	for i, tk := range otf.Ticks {
		near(t, tk.Forecast.NormalMin, 94, 1e-9)
		if len(tk.ConsumedWards) != 0 {
			t.Fatalf("tick %d unexpectedly consumed %v", i+1, tk.ConsumedWards)
		}
	}
	// Total: 67 + 94*3 = 349 >= 300 HP
	near(t, otf.NormalMin, 349, 1e-9)
	near(t, otf.KillOnHitProbability, 1, 1e-9)
	near(t, otf.Ticks[1].CumulativeKOOnHitProb, 0, 1e-9) // 67+188=255 < 300
	near(t, otf.Ticks[2].CumulativeKOOnHitProb, 1, 1e-9) // 349 >= 300
}

func TestHealOverTimeConsumesInfectionOnce(t *testing.T) {
	sp := Spell{
		Name:   "Sprite",
		School: SchoolLife,
		Type:   SpellHealOverTime,
		OverTime: &OverTimeSpec{
			HasInitial: true,
			InitialMin: 30,
			InitialMax: 30,
			TotalMin:   270,
			TotalMax:   270,
			NumRounds:  3,
			IsHeal:     true,
		},
	}
	tg := Target{Effects: []Effect{{Name: "Infection", Kind: Ward, Amount: -50}}}
	otf, err := ForecastOverTime(sp, Caster{}, tg, DefaultRules())
	if err != nil {
		t.Fatalf("ForecastOverTime(HoT): %v", err)
	}
	// Initial: 30 * 0.5 = 15; each tick: 90 uninhibited => 15 + 270 = 285
	near(t, otf.NormalMin, 285, 1e-9)
}

func TestMultiHitMinotaurAndHydra(t *testing.T) {
	// Hydra: Fire 190, Ice 190, Storm 190 with Fireblade +40% and Tower Shield -50%
	sp := Spell{
		Name:     "Hydra",
		School:   SchoolBalance,
		Accuracy: 100,
		Type:     SpellMultiHit,
		MultiHit: &MultiHitSpec{
			Hits: []SubHitSpec{
				{Name: "Fire Head", School: SchoolFire, Min: 190, Max: 190},
				{Name: "Ice Head", School: SchoolIce, Min: 190, Max: 190},
				{Name: "Storm Head", School: SchoolStorm, Min: 190, Max: 190},
			},
		},
	}
	c := Caster{
		Effects: []Effect{{Name: "Fireblade", Kind: Charm, Amount: 40, School: SchoolFire}},
	}
	tg := Target{
		HP:      500,
		Effects: []Effect{{Name: "Tower Shield", Kind: Ward, Amount: -50}},
	}
	mhf, err := ForecastMultiHit(sp, c, tg, DefaultRules())
	if err != nil {
		t.Fatalf("ForecastMultiHit: %v", err)
	}
	// Fire: 190 * 1.4 = 266 ; * 0.5 = 133 (consumes Tower Shield)
	// Ice: 190 (Fireblade does not match, shield gone)
	// Storm: 190
	near(t, mhf.SubHits[0].Forecast.NormalMin, 133, 1e-9)
	near(t, mhf.SubHits[1].Forecast.NormalMin, 190, 1e-9)
	near(t, mhf.SubHits[2].Forecast.NormalMin, 190, 1e-9)
	near(t, mhf.NormalMin, 513, 1e-9)
	near(t, mhf.KillOnHitProbability, 1, 1e-9)
}

func TestAOEIndependentVsSharedRoll(t *testing.T) {
	// Rolls: 80, 90, 100, 110, 120. Target 1 HP=100 (3/5 KO), Target 2 HP=110 (2/5 KO).
	// Independent on-hit: 0.6 * 0.4 = 0.24.
	// Shared roll on-hit: only rolls 110 and 120 kill both => 2/5 = 0.40!
	sp := Spell{Name: "AoE Test", School: SchoolFire, Min: 80, Max: 120, Accuracy: 80}
	aoe, err := ForecastAOEWithIDs(sp, Caster{}, []Target{{HP: 100}, {HP: 110}}, []string{"t1", "t2"}, DefaultRules())
	if err != nil {
		t.Fatalf("ForecastAOEWithIDs: %v", err)
	}
	near(t, aoe.AllKOProbabilityIndependent, 0.8*0.24, 1e-9)
	near(t, aoe.AllKOProbabilitySharedRoll, 0.8*0.40, 1e-9)
}

func TestAbsorbPoolAndNoCrit(t *testing.T) {
	sp := Spell{Name: "NoCrit Absorb", School: SchoolFire, Min: 200, Max: 200, Accuracy: 100, NoCrit: true}
	c := Caster{Level: 100, Critical: 500}
	tg := Target{
		HP:     1000,
		Absorb: 75,
		Effects: []Effect{
			{Name: "Spirit Armor", Kind: Absorb, Amount: 50},
		},
	}
	f := ForecastDirect(sp, c, tg, DefaultRules())
	// 200 - 75 scalar absorb - 50 effect absorb = 75; NoCrit => Crit == Normal and CritChance == 0
	near(t, f.NormalMin, 75, 1e-9)
	near(t, f.CritMin, 75, 1e-9)
	near(t, f.CriticalChance, 0, 1e-9)
	near(t, f.CriticalMultiplier, 1, 1e-9)

	// Confirm remaining absorb is tracked accurately for sequential hits.
	_, _, _, _, remEffects, remAbsorb := directDamageWithConsumption(100, sp, c, Target{Absorb: 150}, DefaultRules())
	near(t, remAbsorb, 50, 1e-9)
	if len(remEffects) != 0 {
		t.Fatalf("unexpected remaining effects: %+v", remEffects)
	}
}

func TestFloat32VsFloat64Parity(t *testing.T) {
	sp := fixedSpell(SchoolFire, 305)
	c := Caster{
		Damage: 32,
		Effects: []Effect{
			{Name: "blade", Kind: Charm, Amount: 35, Order: 1},
			{Name: "weak", Kind: Charm, Amount: -25, Order: 2},
		},
	}
	tg := Target{Resist: 15}
	f64 := ForecastDirect(sp, c, tg, DefaultRules())
	r32 := DefaultRules()
	r32.Rounding.UseSinglePrecision = true
	f32 := ForecastDirect(sp, c, tg, r32)
	if math.Abs(f64.NormalMin-f32.NormalMin) > 2 {
		t.Fatalf("float32/float64 diverged unexpectedly: f64=%v f32=%v", f64.NormalMin, f32.NormalMin)
	}
}
