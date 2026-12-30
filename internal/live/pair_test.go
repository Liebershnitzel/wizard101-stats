package live

import (
	"testing"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

func TestPartySpendsEffectsOnceInSeatOrder(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[0].SubCircle = 6
	d.Participants[0].Hand = []duel.Card{{TemplateID: 11}, {TemplateID: 1001, EnchantID: 2001}}
	d.Participants[2].Effects = []duel.Effect{{Kind: "ward", EffectType: 23, AmountPct: -50}}
	d.Participants = append(d.Participants, duel.Participant{GID: 5, SubCircle: 4, IsPlayer: true, HP: 500}, duel.Participant{GID: 6, SubCircle: 7, IsPlayer: true, HP: 500})
	card := duel.Card{TemplateID: 1001}
	picks := []PartyChoice{{6, card}, {2, card}, {5, card}}
	for count := 1; count <= 2; count++ {
		partial := e.PreviewParty(d, 1, picks[:count])
		if len(partial) != 2 || len(partial[0].Hits) != count+1 || partial[0].Hits[count].Caster != 6 {
			t.Fatalf("partial plan with %d teammates: %+v", count, partial)
		}
	}
	rows := e.PreviewParty(d, 1, picks)
	if len(rows) != 2 || rows[0].LocalIndex != 1 || rows[1].Hits[0].Min != 100 {
		t.Fatal(rows)
	}
	for i, gid := range []uint64{5, 2, 1, 6} {
		h := rows[0].Hits[i]
		if h.Caster != gid || h.Min != []float64{50, 100, 400, 100}[i] {
			t.Fatal(rows)
		}
	}
	if len(d.Participants[2].Effects) != 1 {
		t.Fatal("changed real wards")
	}
	picks[0] = picks[1]
	if e.PreviewParty(d, 1, picks) != nil {
		t.Fatal("double-counted one wizard")
	}
}

func TestPairBothOrdersAndTargets(t *testing.T) {
	e, d := turnTestDuel()
	me, ally, enemy := &d.Participants[0], &d.Participants[1], &d.Participants[2]
	me.Hand = []duel.Card{{TemplateID: 11}, {TemplateID: 1001, EnchantID: 2001}}
	enemy.GID = 9007199254740993
	enemy.Effects = []duel.Effect{{Kind: "ward", EffectType: 23, AmountPct: -50}}
	for _, tc := range []struct {
		seat          int
		first, second float64
	}{
		{4, 200, 100}, {6, 50, 400},
	} {
		me.SubCircle = tc.seat
		s := e.ProcessSnapshot(d, 1)
		if len(s.AllyPreviews[0].Pairs) > 0 || len(s.AllyPreviews[1].Pairs) != 2 {
			t.Fatalf("unexpected pairs %+v", s.AllyPreviews)
		}
		pair, other := s.AllyPreviews[1].Pairs[0], s.AllyPreviews[1].Pairs[1]
		if pair.AllyFirst != (tc.seat == 6) || pair.LocalIndex != 1 || pair.TargetGID != enemy.GID || pair.First.Min != tc.first || pair.Second.Min != tc.second || other.First.Min+other.Second.Min != 500 {
			t.Fatalf("seat %d: %+v %+v", tc.seat, pair, other)
		}
		if len(enemy.Effects) != 1 || enemy.Effects[0].Order != 0 || s.Predictions[1].Targets[0].Min != 200 || s.AllyPredictions[2][1].Targets[0].Min != 50 {
			t.Fatal("pair projection changed live effects or solo forecasts")
		}
	}
	me.SubCircle = ally.SubCircle
	if len(e.ProcessSnapshot(d, 1).AllyPreviews[1].Pairs) > 0 {
		t.Fatal("guessed seat order")
	}
	me.SubCircle = 6
	d.PhaseName = "Execution"
	if len(e.ProcessSnapshot(d, 1).AllyPreviews[1].Pairs) > 0 {
		t.Fatal("counted an attack again during execution")
	}
}

func TestPairRepeatAndAbsorbRange(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[0].Hand = []duel.Card{{Name: "Range", School: "Fire", BaseMin: 80, BaseMax: 120}}
	d.Participants[1].Hand = nil
	e.ProcessTurn(d, 1, []combatlog.Event{hit(2, 3, "Fire Cat")})
	d.Participants[2].Effects = []duel.Effect{{Kind: "ward", EffectType: 38, AmountFlat: 150}}
	s := e.ProcessSnapshot(d, 1)
	p := s.AllyPreviews[0]
	if !p.Repeat || len(p.Pairs) != 2 || p.Pairs[0].First.Max != 0 || p.Pairs[0].Second.Min != 30 || p.Pairs[0].Second.Max != 70 {
		t.Fatalf("repeat with remaining absorb %+v", p)
	}
	d.Participants[1].Hand = []duel.Card{{Name: "Expensive", School: "Fire", BaseMin: 300, BaseMax: 300, PipCost: 7}}
	s = e.ProcessSnapshot(d, 1)
	if len(s.AllyPredictions[2]) != 1 || len(s.AllyPreviews) != 2 || !s.AllyPreviews[1].Repeat || len(s.AllyPreviews[1].Pairs) != 2 {
		t.Fatal("a visible attack must preserve the fallback separately from the hand")
	}
}

func TestPairInitialHitAndFollowUpTrap(t *testing.T) {
	e, d := turnTestDuel()
	db := e.db.Database
	db.Spells = append(db.Spells, &combatdb.Spell{Name: "Burn", TemplateID: 3001, School: "Fire", Accuracy: 85,
		Damage: &combatdb.DamageSummary{
			Direct:   &combatdb.DamageEstimate{Min: 65, Max: 65, School: "Fire", Confidence: "high", Method: "fixed"},
			OverTime: []combatdb.DamageComponent{{EffectType: "kDamageOverTime", Amount: 270, NumRounds: 3, School: "Fire"}},
		}, Effects: []*combatdb.Effect{{Type: "kModifyIncomingDamage", Target: "kEnemySingle", Param: 30, DamageSchool: "Fire"}},
	})
	e.SetDB(spelldb.New(db))
	d.Participants[0].Hand = []duel.Card{{TemplateID: 3001}}
	s := e.ProcessSnapshot(d, 1)
	p := s.AllyPreviews[1].Pairs
	if len(p) != 2 || !p[0].First.Initial || p[0].First.Min != 65 || p[0].First.Accuracy != 85 || p[0].Second.Min != 130 {
		t.Fatalf("initial hit plus followup %+v", p)
	}
}
