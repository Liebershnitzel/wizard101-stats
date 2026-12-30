package live

import (
	"reflect"
	"testing"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

func TestVisibleAllyCardsUseCasterForecasts(t *testing.T) {
	db := makeTestSpellDB()
	e := NewEngine(db, nil, nil)
	const ally = 9007199254740993
	d := &duel.Duel{DuelID: 100, Round: 1, Participants: []duel.Participant{
		{GID: ally - 1, IsPlayer: true, HP: 500},
		{GID: ally, IsPlayer: true, HP: 500, SchoolID: 1, Hand: []duel.Card{
			{TemplateID: 1001}, {TemplateID: 1003, Cloaked: true},
			{TemplateID: 1001}, {TemplateID: 1002}, {Name: "Feint"},
		}},
		{GID: 3, TeamID: 1, HP: 500, IsPlayer: true, Hand: []duel.Card{{TemplateID: 1003}}},
		{GID: 4, TeamID: 1, HP: 500},
	}}
	s := e.ProcessSnapshot(d, ally-1)
	got := s.AllyPredictions[ally]
	if len(s.Predictions) != 0 || len(s.AllyPredictions) != 1 || len(got) != 4 || len(s.AllyPreviews) != 3 || !isHealing(s.AllyPreviews[2].Targets[0]) {
		t.Fatal("expected the four visible ally cards, two attacks and one heal")
	}
	all := PredictDuel(d, ally, db, e.tracker)
	if !reflect.DeepEqual(got, []duel.Prediction{all[0], all[2], all[3], all[4]}) {
		t.Fatal("ally and local forecasts differ")
	}
	if len(got[0].Targets) != 2 || got[0].Targets[0].Forecast == nil || got[2].Targets[0].GID != ally-1 || got[2].Targets[0].SpellType != "healing" {
		t.Fatal("missing attack math or incorrect heal targets")
	}
	d.Participants[1].Hand = nil
	if len(e.ProcessSnapshot(d, ally-1).AllyPredictions) != 0 {
		t.Fatal("stale hand")
	}
}

func TestPartyForecastUsesLiveIncomingAndBubble(t *testing.T) {
	db := makeTestSpellDB().Database
	db.Spells = append(db.Spells,
		&combatdb.Spell{Name: "Weather", Effects: []*combatdb.Effect{{Target: "kGlobal", Type: "kModifyOutgoingDamage", Param: 25, DamageSchool: "Fire"}}},
		&combatdb.Spell{Name: "Ceiling", Effects: []*combatdb.Effect{{Target: "kGlobal", Type: "kMaximumIncomingDamage", Param: 95, DamageSchool: "Balance", NumRounds: 2}}})
	e := NewEngine(spelldb.New(db), nil, nil)
	d := &duel.Duel{DuelID: 100, Round: 1, Participants: []duel.Participant{
		{GID: 1, IsPlayer: true, HP: 500, SchoolID: 1, Hand: []duel.Card{{TemplateID: 1001, Name: "Fire Cat"}}},
		{GID: 2, IsPlayer: true, HP: 500, SchoolID: 1},
		{GID: 3, TeamID: 1, HP: 500},
	}}
	run := func(want float64, events ...combatlog.Event) {
		t.Helper()
		s := e.ProcessTurn(d, 1, events)
		if got := s.Predictions[0].Targets[0].Min; got != want {
			t.Fatalf("player %g, want %g", got, want)
		}
		if len(s.AllyPreviews) != 1 || !s.AllyPreviews[0].Repeat || s.AllyPreviews[0].Targets[0].Min != want || len(d.Participants[1].Hand) != 0 {
			t.Fatalf("ally %+v, want %g", s.AllyPreviews, want)
		}
	}
	run(100, combatlog.Event{DuelID: 100, CasterGID: 2, SpellName: "Fire Cat", Kind: combatlog.EventDamage, Source: combatlog.SourceClientLog})
	d.Participants[1].Hand = []duel.Card{{Name: "Feint"}}
	snapshot := e.ProcessSnapshot(d, 1)
	if len(snapshot.AllyPreviews) != 1 || !snapshot.AllyPreviews[0].Repeat {
		t.Fatal("partial hand hid repeat estimate")
	}
	if cards := snapshot.AllyPredictions[2]; len(cards) != 1 || cards[0].Card.Name != "Feint" {
		t.Fatal("repeat estimate appeared as a card")
	}
	d.Participants[1].Hand = nil
	d.Participants[2].Effects = []duel.Effect{{SourceList: "aura", EffectType: 23, AmountPct: 30}}
	run(130)
	run(162, combatlog.Event{DuelID: 100, CasterGID: 3, SpellName: "Weather", Round: 1, Kind: combatlog.EventCast, Source: combatlog.SourceClientLog})
	d.Round++
	run(162)
	d.Participants[2].Effects = nil
	run(125)
	run(95, combatlog.Event{DuelID: 100, CasterGID: 3, SpellName: "Ceiling", Round: 2, Kind: combatlog.EventCast, Source: combatlog.SourceClientLog})
	d.Round++
	run(95)
	d.Round++
	run(100)
	d.DuelID++
	s := e.ProcessSnapshot(d, 1)
	if len(s.AllyPreviews) > 0 || len(s.Duel.Globals) > 0 || s.Predictions[0].Targets[0].Min != 100 {
		t.Fatal("cross-duel state")
	}
}

func TestBubbleCapAndDirection(t *testing.T) {
	sp := combat.Spell{School: "Fire", Min: 6000, Max: 6000, Accuracy: 100}
	c := combat.Caster{Level: 100, Critical: 500}
	d := &duel.Duel{Globals: []duel.Effect{{EffectType: 24, AmountFlat: 9999}}}
	f := combat.ForecastDirect(sp, c, combat.Target{HP: 10000}, RulesFromDuel(d))
	if f.CritMax != 9999 || f.NormalMin != 6000 || f.KillProbability != 0 {
		t.Fatalf("cap %.0f/%.0f", f.NormalMin, f.CritMax)
	}
	d.Globals = []duel.Effect{{EffectType: 23, AmountPct: -25}}
	if combat.ForecastDirect(sp, c, combat.Target{}, RulesFromDuel(d)).NormalMin != 4500 {
		t.Fatal("incoming reduction increased damage")
	}
	d.Globals = []duel.Effect{{EffectType: 28, DamageType: 2, AmountPct: 25}}
	if combat.ForecastDirect(sp, c, combat.Target{}, RulesFromDuel(d)).NormalMin != 6000 {
		t.Fatal("off-school global applied")
	}
}

func TestCombinedGlobalAndPrism(t *testing.T) {
	spell := &combatdb.Spell{Effects: []*combatdb.Effect{{Class: "EffectListSpellEffect", Effects: []*combatdb.Effect{
		{Target: "kGlobal", DamageSchool: "Death", Type: "kModifyOutgoingArmorPiercing", Param: 20},
		{Target: "kGlobal", DamageSchool: "Death", Type: "kCritBoostSchoolSpecific", Param: 20},
	}}}}
	r := RulesFromDuel(&duel.Duel{Globals: globalEffects(spell)})
	sp := combat.Spell{School: "Death", Min: 100, Max: 100, Accuracy: 100}
	c := combat.Caster{Level: 50, Critical: 300}
	tg := combat.Target{Resist: 30}
	death := combat.ForecastDirect(sp, c, tg, r)
	sp.School = "Fire"
	fire := combat.ForecastDirect(sp, c, tg, r)
	if death.NormalMin != 90 || fire.NormalMin != 70 || death.CriticalChance <= fire.CriticalChance {
		t.Fatalf("combined bubble matched wrong school: %.0f %.0f / %g %g", death.NormalMin, fire.NormalMin, death.CriticalChance, fire.CriticalChance)
	}
	prism := &combatdb.Spell{Effects: []*combatdb.Effect{{Target: "kGlobal", DamageSchool: "Balance", Type: "kModifyOutgoingDamageType", Param: 2504141}}}
	r = RulesFromDuel(&duel.Duel{Globals: globalEffects(prism)})
	sp.School = "Balance"
	tg.ResistBySchool = map[combat.School]float64{"Moon": 50}
	if got := combat.ForecastDirect(sp, c, tg, r).NormalMin; got != 50 {
		t.Fatalf("global prism damage %g", got)
	}
}
