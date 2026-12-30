package live

import (
	"math"
	"testing"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

func TestShadowUsesUniversalBonusesAndUniformFlatResist(t *testing.T) {
	damage := duel.FloatVector{Valid: true, Values: []float64{0.4, 0, 0, 0, 0, 0, 0, 0}}
	flat := duel.FloatVector{Valid: true, Values: []float64{26, 26, 26, 26, 26, 26, 26, 26}}
	p := duel.Participant{SchoolID: 1, Stats: duel.Stats{
		UnitScale: "decimal_fraction", DamageByIndex: damage, DamageAllPct: 0.79,
		PierceByIndex: damage, PierceAllPct: 0.1, ResistByIndex: damage, ResistAllPct: 0.7, ResistFlatByIndex: flat,
	}}
	c := CasterFromParticipant(p, nil)
	target, _, _ := TargetFromParticipant(p, combat.SchoolShadow, nil)
	if c.DamageBySchool[combat.SchoolShadow] != 79 || c.PierceBySchool[combat.SchoolShadow] != 10 ||
		c.DamageBySchool[combat.SchoolFire] != 119 || target.Resist != 70 || target.FlatResist != 26 {
		t.Fatalf("wrong bonuses: %+v %+v", c, target)
	}
}

func TestRetainAttackAfterCastUntilNewDuel(t *testing.T) {
	e := NewEngine(makeTestSpellDB(), nil, nil)
	d := &duel.Duel{DuelID: 1, Round: 2, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 7, IsPlayer: true, SchoolID: 1, HP: 2000, Hand: []duel.Card{{TemplateID: 1001, Name: "Fire Cat"}, {TemplateID: 1001, Name: "Fire Cat", EnchantID: 1006}}},
		{GID: 9, TeamID: 1, HP: 90, Effects: []duel.Effect{{Name: "Trap", Kind: "ward", AmountPct: 50, DamageType: 1}}},
	}}
	plan := e.ProcessSnapshot(d, 7)
	want := plan.Predictions[1].Targets[0]
	d.PhaseName = "Execution"
	d.Participants[0].Hand = d.Participants[0].Hand[:1]
	d.Participants[1].HP = 0
	d.Participants[1].Effects = nil
	result := e.ProcessSnapshot(d, 7)
	if result.LastAttack == nil || result.LastAttack.Card.EnchantID != 1006 || result.LastAttack.Targets[0].Min != want.Min || result.LastAttack.Targets[0].CritMin != want.CritMin {
		t.Fatalf("lost pre-cast result: %+v", result.LastAttack)
	}
	d.Round++
	d.PhaseName = "Planning"
	if e.ProcessSnapshot(d, 7).LastAttack == nil {
		t.Fatal("lost attack on next draw")
	}
	d.DuelID++
	if e.ProcessSnapshot(d, 7).LastAttack != nil {
		t.Fatal("carried attack into new duel")
	}
}

func makeTestSpellDB() *spelldb.DB {
	raw := &combatdb.Database{
		Spells: []*combatdb.Spell{
			{
				ID:         "Fire Cat",
				TemplateID: 1001,
				Name:       "Fire Cat",
				School:     "Fire",
				Accuracy:   100,
				Cost:       &combatdb.PipCost{RegularPips: 1},
				Damage: &combatdb.DamageSummary{
					Direct: &combatdb.DamageEstimate{Min: 100, Max: 100, School: "Fire", Confidence: "high", Method: "fixed"},
				},
			},
			{
				ID:         "Fairy",
				TemplateID: 1002,
				Name:       "Fairy",
				School:     "Life",
				Accuracy:   100,
				Cost:       &combatdb.PipCost{RegularPips: 2},
				Effects: []*combatdb.Effect{
					{Type: "kHeal", Param: 420},
				},
			},
			{
				ID:         "Vampire",
				TemplateID: 1003,
				Name:       "Vampire",
				School:     "Death",
				Accuracy:   85,
				Cost:       &combatdb.PipCost{RegularPips: 4},
				Damage: &combatdb.DamageSummary{
					Direct:     &combatdb.DamageEstimate{Min: 350, Max: 350, School: "Death", Confidence: "high", Method: "fixed"},
					Components: []combatdb.DamageComponent{{EffectType: "kStealHealth", Amount: 350, School: "Death"}},
				},
				Effects: []*combatdb.Effect{
					{Type: "kStealHealth", Param: 350, HealModifier: 0.5},
				},
			},
			{
				ID:         "Tempest",
				TemplateID: 1004,
				Name:       "Tempest",
				School:     "Storm",
				Accuracy:   70,
				Cost:       &combatdb.PipCost{XPip: true},
				Damage: &combatdb.DamageSummary{
					PerPip: []combatdb.PipDamage{{Pips: 1, Min: 80, Max: 80}},
				},
			},
			{
				ID:         "Enigmatic Gambit",
				TemplateID: 1005,
				Name:       "Enigmatic Gambit",
				School:     "Myth",
				Accuracy:   80,
				Effects: []*combatdb.Effect{
					{Class: "ConditionalSpellEffect", Type: "kDamage", Param: 200},
				},
				Damage: &combatdb.DamageSummary{
					Components: []combatdb.DamageComponent{{EffectType: "kDamage", Amount: 200, School: "Myth"}},
				},
			},
			{
				ID:         "Epic",
				TemplateID: 2001,
				Name:       "Epic",
				School:     "Sun",
				Effects: []*combatdb.Effect{
					{Type: "kModifyCardDamage", Param: 300},
				},
			},
		},
		Creatures: []*combatdb.Creature{
			{TemplateID: 9001, Name: "Obsidian Boss"},
		},
	}
	return spelldb.New(raw)
}

func TestScarecrowAgainstLegionShieldAndMassFeint(t *testing.T) {
	db := makeTestSpellDB()
	crow := &combatdb.Spell{
		ID: "Scarecrow", Name: "Scarecrow", TemplateID: 1006, School: "Death", Accuracy: 85,
		Damage: &combatdb.DamageSummary{
			Direct:     &combatdb.DamageEstimate{Min: 590, Max: 590, School: "Death", Confidence: "high", Method: "fixed"},
			Components: []combatdb.DamageComponent{{EffectType: "kStealHealth", Amount: 590, School: "Death"}},
		},
		Effects: []*combatdb.Effect{{Type: "kStealHealth", Param: 590, HealModifier: 0.5}},
	}
	db.Database.Spells = append(db.Database.Spells, crow)
	engine := NewEngine(spelldb.New(db.Database), nil, nil)
	caster := duel.Participant{
		GID: 1, IsPlayer: true, HP: 8457, SchoolID: 6,
		Hand:    []duel.Card{{TemplateID: 1006, EnchantID: 2001}},
		Stats:   duel.Stats{DamagePct: 128, DamageFlat: 27, Pierce: 26, CritRating: 651, UnitScale: "percent_points"},
		Effects: []duel.Effect{{Kind: "charm", Name: "Deathblade - Amulet", DamageType: 6, AmountPct: 45}},
	}
	shielded := duel.Participant{
		GID: 2, TeamID: 1, HP: 4905, MobLevel: 40, SchoolID: 6,
		Stats:   duel.Stats{ResistPct: 40, BlockRating: 220, UnitScale: "percent_points"},
		Effects: []duel.Effect{{Kind: "ward", Name: "Legion Shield", AmountPct: -45}},
	}
	feinted := shielded
	feinted.GID = 3
	feinted.Effects = append(feinted.Effects, duel.Effect{Kind: "ward", Name: "Mass Feint", AmountPct: 70, Order: 1})
	d := &duel.Duel{Participants: []duel.Participant{caster, shielded, feinted}, ScalarDamage: 1, ScalarPierce: 1}
	snap := engine.ProcessSnapshot(d, caster.GID)
	if len(snap.Predictions) != 1 || len(snap.Predictions[0].Targets) != 2 || snap.Predictions[0].Card.EnchantName != "Epic" {
		t.Fatalf("expected Epic Scarecrow against two targets: %+v", snap.Predictions)
	}
	targets := snap.Predictions[0].Targets
	if targets[0].Min != 1448 || targets[0].CritMin != 2167 || targets[1].Min != 2462 || targets[1].CritMin != 3684 {
		t.Fatalf("shielded %.0f/%.0f, feinted %.0f/%.0f", targets[0].Min, targets[0].CritMin, targets[1].Min, targets[1].CritMin)
	}
}

func TestLiveEngineMultiRoundInferenceLoop(t *testing.T) {
	db := makeTestSpellDB()
	eng := NewEngine(db, nil, nil)

	// Round 1: boss has hidden 40% Fire resist; decoder sees 0.
	d1 := &duel.Duel{
		DuelID:       0xabc123,
		Round:        1,
		Phase:        2,
		PhaseName:    "Planning",
		ScalarDamage: 1.0,
		ScalarPierce: 1.0,
		Participants: []duel.Participant{
			{
				GID:      0x10,
				TeamID:   0,
				IsPlayer: true,
				Name:     "Pyromancer",
				SchoolID: 1,
				HP:       3000,
				MaxHP:    3000,
				MobLevel: 100,
				Pips:     duel.PipSet{Normal: 2},
				Hand: []duel.Card{
					{TemplateID: 1001, Quantity: 2}, // Fire Cat (100-100 fixed)
				},
			},
			{
				GID:        0x20,
				TemplateID: 9001,
				TeamID:     1,
				IsMonster:  true,
				HP:         1000,
				MaxHP:      1000,
				MobLevel:   100,
			},
		},
	}

	snap1 := eng.ProcessSnapshot(d1, 0x10)
	if snap1.Duel.Participants[1].Name != "Obsidian Boss" {
		t.Fatalf("creature name not enriched: %q", snap1.Duel.Participants[1].Name)
	}
	if len(snap1.Predictions) != 1 || snap1.Predictions[0].Card.Name != "Fire Cat" {
		t.Fatalf("card not enriched/predicted: %+v", snap1.Predictions)
	}
	tp1 := snap1.Predictions[0].Targets[0]
	if tp1.Min != 100 || tp1.EvidenceTier != "template" {
		t.Fatalf("expected initial template prediction 100, got %+v", tp1)
	}

	// Round 2: player spends one Fire Cat; boss actually had 40% Fire resist so HP drops 60.
	d2 := &duel.Duel{
		DuelID:       0xabc123,
		Round:        2,
		Phase:        2,
		PhaseName:    "Planning",
		ScalarDamage: 1.0,
		ScalarPierce: 1.0,
		Participants: []duel.Participant{
			{
				GID:      0x10,
				TeamID:   0,
				IsPlayer: true,
				Name:     "Pyromancer",
				SchoolID: 1,
				HP:       3000,
				MaxHP:    3000,
				MobLevel: 100,
				Pips:     duel.PipSet{Normal: 2},
				Hand: []duel.Card{
					{TemplateID: 1001, Quantity: 1}, // one left for round 2!
				},
			},
			{
				GID:        0x20,
				TemplateID: 9001,
				TeamID:     1,
				IsMonster:  true,
				HP:         940,
				MaxHP:      1000,
				MobLevel:   100,
			},
		},
	}
	snap2 := eng.ProcessSnapshot(d2, 0x10)
	events := eng.CombatLog().Events()
	foundApplied := false
	for _, ev := range events {
		if ev.Kind == "damage" && ev.ObservedAmount == 60 && ev.InferenceApplied {
			foundApplied = true
			if ev.DeltaFromPred != -40 {
				t.Fatalf("expected delta -40 from initial 100 prediction, got %v", ev.DeltaFromPred)
			}
		}
	}
	if !foundApplied {
		t.Fatalf("expected auto-inferred damage event, got %+v", events)
	}

	belief, ok := eng.Tracker().Belief("0x20")
	if !ok {
		t.Fatal("expected inferred belief for 0x20")
	}
	resistCand, hasResist := belief.Candidate("resist", combat.SchoolFire)
	if !hasResist || !resistCand.Contains(40) {
		t.Fatalf("inferred Fire resist should contain 40, got %+v", resistCand)
	}

	tp2 := snap2.Predictions[0].Targets[0]
	if tp2.EvidenceTier != "inferred" || tp2.InferredResist == nil {
		t.Fatalf("expected inferred tier on round 2 forecast, got %+v", tp2)
	}
	if tp2.Min >= 100 {
		t.Fatalf("expected tightened forecast < 100 after 60 dmg observation, got %v", tp2.Min)
	}
}

func TestLivePredictSpellFamiliesAndUnitScale(t *testing.T) {
	db := makeTestSpellDB()
	d := &duel.Duel{
		DuelID:       99,
		Round:        1,
		ScalarDamage: 1.0,
		ScalarPierce: 1.0,
		Participants: []duel.Participant{
			{
				GID:      1,
				TeamID:   0,
				IsPlayer: true,
				SchoolID: 3, // Storm
				HP:       2000,
				MaxHP:    2000,
				MobLevel: 100,
				Pips:     duel.PipSet{Normal: 1, Power: 2}, // 5 pips for Storm Tempest
				Stats: duel.Stats{
					UnitScale:    "decimal_fraction",
					DamageAllPct: 0.25, // 25% damage
				},
				Hand: []duel.Card{
					{TemplateID: 1002, Quantity: 1}, // Fairy (heal ally)
					{TemplateID: 1003, Quantity: 1}, // Vampire (drain)
					{TemplateID: 1004, Quantity: 1}, // Tempest (X-pip)
					{TemplateID: 1005, Quantity: 1}, // Unsupported complex
				},
			},
			{
				GID:      2,
				TeamID:   1,
				HP:       1000,
				MaxHP:    1000,
				MobLevel: 100,
			},
		},
	}

	caster := CasterFromParticipant(d.Participants[0], d)
	if math.Abs(caster.Damage-25) > 1e-6 {
		t.Fatalf("decimal_fraction DamageAllPct 0.25 should normalize to 25, got %v", caster.Damage)
	}

	preds := PredictDuel(d, 1, db, nil)
	if len(preds) != 4 {
		t.Fatalf("expected 4 predictions, got %d", len(preds))
	}
	// Fairy targets ally (GID 1)
	if len(preds[0].Targets) != 1 || preds[0].Targets[0].GID != 1 || preds[0].Targets[0].SpellType != "healing" || !preds[0].Targets[0].Supported {
		t.Fatalf("Fairy heal targeting failed: %+v", preds[0].Targets)
	}
	// Vampire targets enemy (GID 2) as drain
	if preds[1].Targets[0].GID != 2 || preds[1].Targets[0].SpellType != "drain" || !preds[1].Targets[0].Supported {
		t.Fatalf("Vampire drain failed: %+v", preds[1].Targets[0])
	}
	// Tempest resolves with 5 Storm pips (5 * 80 = 400 base * 1.25 = 500)
	if !preds[2].Targets[0].Supported || preds[2].Targets[0].Min != 500 {
		t.Fatalf("Tempest per-pip failed: %+v", preds[2].Targets[0])
	}
	// Unsupported spell flagged honestly
	if preds[3].Targets[0].Supported || preds[3].Targets[0].EvidenceTier != "unsupported" {
		t.Fatalf("Complex spell should be unsupported: %+v", preds[3].Targets[0])
	}
}

func TestLiveDamageSourcesAndPrism(t *testing.T) {
	p := duel.Participant{Effects: []duel.Effect{
		{SourceList: "hanging", EffectType: 28, DamageType: 6, AmountPct: 35, SpellID: 5},
		{SourceList: "hanging", EffectType: 28, DamageType: 6, AmountPct: 45, SpellID: 5, EnchantID: 9},
		{SourceList: "aura", EffectType: 28, DamageType: 6, AmountPct: 25},
		{SourceList: "aura", EffectType: 23, AmountPct: 10},
		{SourceList: "hanging", EffectType: 26, DamageType: 6, ConvertTo: 5},
	}}
	c := CasterFromParticipant(p, nil)
	if len(c.Effects) != 2 || c.Effects[0].Variant == c.Effects[1].Variant || c.Aura != 0 || c.AuraBySchool[combat.SchoolDeath] != 25 {
		t.Fatalf("caster modifiers: %+v", c)
	}
	target, _, _ := TargetFromParticipant(p, combat.SchoolDeath, nil)
	if target.AuraResist != -10 || len(target.Effects) != 1 || target.Effects[0].ConvertTo != combat.SchoolLife {
		t.Fatalf("target modifiers: %+v", target)
	}
}

func TestLiveRulesGlobalsAndEffectTypeTranslation(t *testing.T) {
	// DamageLimit <= 10 -> DamageCurve.Limit
	r1 := RulesFromDuel(&duel.Duel{DamageLimit: 2.77})
	if r1.DamageCurve.Limit != 2.77 || r1.DamageLimit != 0 {
		t.Fatalf("DamageLimit 2.77 should map to DamageCurve.Limit, got %+v", r1)
	}
	// DamageLimit in (10, 1000] -> /100
	r2 := RulesFromDuel(&duel.Duel{DamageLimit: 277})
	if math.Abs(r2.DamageCurve.Limit-2.77) > 1e-9 || r2.DamageLimit != 0 {
		t.Fatalf("DamageLimit 277 should map to DamageCurve.Limit 2.77, got %+v", r2)
	}
	// DamageLimit > 1000 -> hit cap
	r3 := RulesFromDuel(&duel.Duel{DamageLimit: 2000000})
	if r3.DamageLimit != 2000000 {
		t.Fatalf("DamageLimit 2000000 should map to hit cap, got %+v", r3)
	}

	// Globals belong in Rules, NOT Caster.Aura.
	d := &duel.Duel{
		Globals: []duel.Effect{
			{EffectType: 28, DamageType: 1, AmountPct: 25, Kind: "global"}, // Fire bubble +25%
			{EffectType: 29, AmountPct: 25, Kind: "global"},                // Sanctuary +25% heal
			{EffectType: 31, AmountPct: 10, Kind: "global"},                // +10% global pierce
			{EffectType: 40, AmountPct: 15, Kind: "global"},                // +15% global accuracy
		},
	}
	rg := RulesFromDuel(d)
	if rg.GlobalSchool != combat.SchoolFire || rg.GlobalPercent != 25 || rg.GlobalHealPercent != 25 || rg.GlobalPierce != 10 || rg.GlobalAccuracy != 15 {
		t.Fatalf("unexpected global rules mapping: %+v", rg)
	}
	casterP := duel.Participant{
		SchoolID: 1,
		Effects: []duel.Effect{
			{EffectType: 28, AmountPct: 30, SourceList: "aura"},     // Berserk/Frenzy
			{EffectType: 31, AmountPct: 15, SourceList: "hanging"},  // Spear -> PierceCharm
			{EffectType: 31, AmountPct: 10, SourceList: "aura"},     // Infallible -> AuraPierce
			{EffectType: 40, AmountPct: -40, SourceList: "hanging"}, // Smoke Screen -> AccuracyCharm
			{EffectType: 40, AmountPct: 15, SourceList: "aura"},     // AuraAccuracy
			{EffectType: 29, AmountPct: 35, SourceList: "hanging"},  // Guiding Light -> HealCharm
			{EffectType: 29, AmountPct: 20, SourceList: "aura"},     // AuraHealOut
			{EffectType: 47, AmountPct: 20, SourceList: "aura"},     // Vengeance -> CriticalBonus
		},
	}
	c := CasterFromParticipant(casterP, d)
	if c.Aura != 30 || c.AuraPierce != 10 || c.AuraAccuracy != 15 || c.AuraHealOut != 20 || c.CriticalBonus != 20 {
		t.Fatalf("unexpected caster aura translation (globals must not leak into Aura): %+v", c)
	}
	if len(c.Effects) != 3 || c.Effects[0].Kind != combat.PierceCharm || c.Effects[1].Kind != combat.AccuracyCharm || c.Effects[2].Kind != combat.HealCharm {
		t.Fatalf("unexpected caster hanging effects: %+v", c.Effects)
	}

	// Target effects: Fortify sign flip (-15 -> AuraResist +15), Conviction (48),
	// DoT trap (138), HoT trap (139), HealAbsorb (39).
	targetP := duel.Participant{
		HP: 1000,
		Effects: []duel.Effect{
			{EffectType: 23, AmountPct: -15, SourceList: "aura"},     // Fortify
			{EffectType: 25, AmountPct: 20, SourceList: "aura"},      // AuraHealIn
			{EffectType: 48, AmountPct: 15, SourceList: "aura"},      // Conviction -> BlockBonus
			{EffectType: 138, AmountPct: 35, SourceList: "hanging"},  // OT damage trap
			{EffectType: 139, AmountPct: -50, SourceList: "hanging"}, // OT heal trap
			{EffectType: 39, AmountFlat: 250, SourceList: "hanging"}, // Heal absorb
		},
	}
	tg, _, _ := TargetFromParticipant(targetP, combat.SchoolFire, nil)
	if tg.AuraResist != 15 || tg.AuraHealIn != 20 || tg.BlockBonus != 15 {
		t.Fatalf("unexpected target aura/bonus translation: %+v", tg)
	}
	if len(tg.Effects) != 3 || !tg.Effects[0].OverTimeOnly || !tg.Effects[1].OverTimeOnly || tg.Effects[2].Kind != combat.HealAbsorb {
		t.Fatalf("unexpected target effects: %+v", tg.Effects)
	}
}
