package live

import (
	"testing"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

func bladeTestDuel() (*Engine, *duel.Duel) {
	db := makeTestSpellDB().Database
	db.Spells = append(db.Spells,
		&combatdb.Spell{Name: "Fireblade", TemplateID: 11, TypeName: "Charm", Effects: []*combatdb.Effect{
			{Type: "kModifyOutgoingDamage", Param: 35, Target: "kFriendlySingle", DamageSchool: "Fire"},
		}},
		&combatdb.Spell{Name: "Sharpen", TemplateID: 12, Effects: []*combatdb.Effect{{Type: "kModifyCardOutgoingDamage", Param: 10}}},
		&combatdb.Spell{Name: "Team", TemplateID: 13, TypeName: "Charm", Effects: []*combatdb.Effect{
			{Type: "kModifyOutgoingDamage", Param: 20, Target: "kFriendlyTeam", DamageSchool: "All"},
		}})
	return NewEngine(spelldb.New(db), nil, nil), &duel.Duel{DuelID: 7, Round: 3, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 1, SubCircle: 4, HP: 500, IsPlayer: true, Hand: []duel.Card{{TemplateID: 11}, {TemplateID: 11, EnchantID: 12}, {TemplateID: 13}}},
		{GID: 2, SubCircle: 5, HP: 500, IsPlayer: true, Hand: []duel.Card{{TemplateID: 1002}, {TemplateID: 1001}, {TemplateID: 1003}}},
		{GID: 3, SubCircle: 0, HP: 500, TeamID: 1},
	}}
}

func TestBladeBeforeHit(t *testing.T) {
	e, d := bladeTestDuel()
	for _, seats := range [][2]int{{4, 5}, {0, 1}, {5, 4}, {1, 0}, {4, 4}, {4, 9}} {
		d.Participants[0].SubCircle, d.Participants[1].SubCircle = seats[0], seats[1]
		s := e.ProcessSnapshot(d, 1)
		if s.AllyPredictions[2][1].Targets[0].Min != 100 || len(d.Participants[1].Effects) != 0 {
			t.Fatal("projection leaked into live state")
		}
		if seats[0] >= seats[1] || seats[1] > 7 {
			if len(s.BladeOptions) != 0 {
				t.Fatalf("out of turn projection for %v", seats)
			}
			continue
		}
		if len(s.BladeOptions) != 3 || len(s.BladeOptions[0].Previews) != 1 || !s.BladeOptions[2].Team || len(s.BladeOptions[2].Previews) != 2 {
			t.Fatal("wrong blade eligibility")
		}
		for i, want := range []float64{135, 145, 120} {
			p := s.BladeOptions[i].Previews[0]
			if p.CasterGID != 2 || p.HandIndex != 1 || p.Targets[0].Min != want || p.Targets[0].Forecast == nil {
				t.Fatalf("wrong projection %v: %+v", seats, p)
			}
		}
	}
}

func TestExistingBladeDoesNotStackWithItself(t *testing.T) {
	e, d := bladeTestDuel()
	d.Participants[1].Effects = []duel.Effect{{Name: "Fireblade", EffectType: 28, Kind: "charm", SpellID: 11, DamageType: 1, AmountPct: 35}}
	s := e.ProcessSnapshot(d, 1)
	if len(s.BladeOptions) != 2 || s.BladeOptions[0].HandIndex != 1 || s.AllyPreviews[1].HandIndex != 1 || s.AllyPreviews[1].Targets[0].Min != 135 {
		t.Fatal("already active variant counted twice or sharpened variant dropped")
	}
}

func TestBladeResolverOrderAndHiddenAttack(t *testing.T) {
	e, d := bladeTestDuel()
	d.Participants[1].Hand = nil
	e.ProcessSnapshot(d, 1)
	d.PhaseName = "Execution"
	d.Participants[0].Hand = nil
	d.Participants[2].HP = 0
	cast := combatlog.Event{DuelID: 7, Round: 3, CasterGID: 2, SpellName: "Fire Cat", Source: combatlog.SourceClientLog, Kind: combatlog.EventCast}
	blade := combatlog.Event{DuelID: 7, Round: 3, CasterGID: 1, TargetGID: 2, SpellName: "Fireblade", ObservedAmount: 45, Source: combatlog.SourceClientLog, Kind: combatlog.EventBladeApplied}
	if s := e.ProcessTurn(d, 1, []combatlog.Event{cast, blade}); len(s.BladedAttacks) != 0 || len(s.BladeOptions) != 0 {
		t.Fatal("applied a blade retroactively")
	}
	s := e.ProcessTurn(d, 1, []combatlog.Event{cast})
	got := s.BladedAttacks[2]
	if !got.BaseCard || got.BladeName != "Fireblade" || got.Targets[0].Min != 145 || len(s.AllyPredictions) != 0 {
		t.Fatalf("bad hidden card replay %+v", got)
	}
	d.DuelID++
	if len(e.ProcessSnapshot(d, 1).BladedAttacks) != 0 {
		t.Fatal("stale duel")
	}
}
