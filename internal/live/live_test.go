package live

import (
	"math"
	"testing"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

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
