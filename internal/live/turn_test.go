package live

import (
	"testing"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

func turnTestDuel() (*Engine, *duel.Duel) {
	e, d := bladeTestDuel()
	db := e.db.Database
	add := func(id uint32, name, typ, target, school string, amount int32) {
		db.Spells = append(db.Spells, &combatdb.Spell{Name: name, TemplateID: id, Effects: []*combatdb.Effect{
			{Type: typ, Target: target, DamageSchool: school, Param: amount},
		}})
	}
	add(21, "Feint", "kModifyIncomingDamage", "kEnemySingle", "All", 70)
	add(22, "Weakness", "kModifyOutgoingDamage", "kEnemySingle", "All", -25)
	add(23, "Weather", "kModifyOutgoingDamage", "kGlobal", "Fire", 20)
	add(24, "Tower", "kModifyIncomingDamage", "kFriendlySingle", "All", -50)
	add(25, "Light", "kModifyOutgoingHeal", "kFriendlySingle", "Life", 50)
	add(26, "Prism", "kModifyIncomingDamageType", "kEnemySingle", "Fire", 2330892)
	add(27, "Potent Trap", "kModifyCardIncomingDamage", "", "All", 10)
	add(28, "Reckless", "kModifyIncomingDamage", "kSelf", "All", 30)
	add(29, "Pierce", "kRemoveWard", "kEnemySingle", "All", 1)
	db.Spells[len(db.Spells)-1].Effects[0].Disposition = "kBeneficial"
	e.SetDB(spelldb.New(db))
	d.Participants = append(d.Participants, duel.Participant{GID: 4, HP: 500, SubCircle: 1, TeamID: 1})
	return e, d
}

func cast(gid uint64, name string) combatlog.Event {
	return combatlog.Event{DuelID: 7, Round: 3, CasterGID: gid, SpellName: name, Kind: combatlog.EventCast, Source: combatlog.SourceClientLog}
}

func apply(gid, target uint64, name, kind, typ string, param int32) combatlog.Event {
	ev := cast(gid, name)
	ev.Kind, ev.TargetGID = combatlog.EventEffectAdded, target
	ev.Modifier = &combatlog.Modifier{Type: typ, Kind: kind, Param: param}
	return ev
}

func hit(gid, target uint64, name string) combatlog.Event {
	ev := cast(gid, name)
	ev.Kind, ev.TargetGID = combatlog.EventDamage, target
	return ev
}

func TestFallbackForecastReachesOverlay(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[0].Hand = []duel.Card{{TemplateID: 1001}}
	e.ProcessSnapshot(d, 1)
	d.PhaseName = "Execution"
	d.Participants[0].Hand = nil
	// The hit arrived without a cast line. The planning hand still
	// identifies a single spent card for the dashboard's comparison.
	events := []combatlog.Event{hit(1, 3, "Fire Cat")}
	e.ProcessTurn(d, 1, events)
	if len(events[0].Changes) != 0 || events[0].PredictedMin != 100 {
		t.Fatalf("missing fallback forecast on hit: %+v", events[0])
	}
}

func TestHiddenCardEstimateIsLabeled(t *testing.T) {
	e, d := turnTestDuel()
	member(d, 2).Hand = nil
	e.ProcessSnapshot(d, 1)
	events := []combatlog.Event{
		cast(3, "Tower"), apply(3, 3, "Tower", "ward", "kModifyIncomingDamage", -50),
		cast(2, "Fire Cat"), hit(2, 3, "Fire Cat"),
	}
	e.FinishTurn(events)
	if !events[3].BaseCard || events[3].PredictedMin != 50 {
		t.Fatalf("hidden hand estimate: %+v", events[3])
	}
}

func TestTurnOrderAndConsumption(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[0].Hand = []duel.Card{{TemplateID: 1001}}
	e.ProcessSnapshot(d, 1)
	d.PhaseName = "Execution"
	d.Participants[2].HP = 0 // poll is already past both hits
	d.Participants[0].Hand = nil
	events := []combatlog.Event{
		cast(3, "Tower"), apply(3, 3, "Tower", "ward", "kModifyIncomingDamage", -50),
		cast(2, "Feint"), apply(2, 3, "Feint", "ward", "kModifyIncomingDamage", 70),
		cast(4, "Weather"), cast(1, "Fire Cat"), hit(1, 3, "Fire Cat"),
		cast(2, "Fire Cat"), hit(2, 3, "Fire Cat"),
	}
	s := e.ProcessTurn(d, 1, events)
	first := s.LastAttack.Targets[0]
	if first.Min != 102 || len(first.Changes) != 4 || first.Changes[1].Min != 50 || first.Changes[2].Min != 85 ||
		s.LastAttack.Targets[1].Min != 120 || len(s.LastAttack.Targets[1].Changes) != 2 ||
		events[6].PredictedMin != 102 || len(events[6].Changes) != 4 {
		t.Fatalf("wrong target or cast order %+v", s.LastAttack)
	}
	second := s.BladedAttacks[2].Targets[0]
	if second.Min != 120 || len(second.Changes) != 5 || len(events[8].Changes) != 5 {
		t.Fatalf("spent shield/trap reused %+v", second)
	}
	if len(d.Participants[2].Effects) != 0 || first.Changes[3].Min != 102 {
		t.Fatal("mutated inputs or earlier hit")
	}
}

func TestConfirmedRemovalsBeforeNextHit(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[2].Effects = []duel.Effect{
		{Kind: "ward", EffectType: 23, AmountPct: -80, Order: 1},
		{Kind: "ward", EffectType: 23, AmountPct: 35, Order: 2},
		{Kind: "overtime", EffectType: 76, RoundsLeft: 3, Order: 3},
		{Kind: "overtime", EffectType: 76, RoundsLeft: 5, Order: 4},
	}
	e.ProcessSnapshot(d, 1)
	remove := apply(2, 3, "Pierce", "ward", "kModifyIncomingDamage", -80)
	remove.Kind = combatlog.EventEffectRemoved
	dot := apply(2, 3, "Pierce", "overtime", "kDamageOverTime", 3)
	dot.Kind = combatlog.EventEffectRemoved
	e.FinishTurn([]combatlog.Event{cast(2, "Pierce"), remove, dot})
	left := member(e.turn.current(), 3).Effects
	if len(left) != 2 || left[0].AmountPct != 35 || left[1].RoundsLeft != 5 {
		t.Fatalf("unexpected remaining effects %+v", left)
	}
	events := []combatlog.Event{cast(1, "Fire Cat"), hit(1, 3, "Fire Cat")}
	e.FinishTurn(events)
	if events[1].PredictedMin != 135 {
		t.Fatalf("next attack: %+v", events[1])
	}
}

func TestTurnRemovalsAurasAndHeals(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[0].Effects = []duel.Effect{{Kind: "aura", EffectType: 23, AmountPct: 20}}
	e.ProcessSnapshot(d, 1)
	d.PhaseName = "Execution"
	weak := apply(4, 1, "Weakness", "charm", "kModifyOutgoingDamage", -25)
	remove := weak
	remove.Kind, remove.SpellName, remove.CasterGID = combatlog.EventEffectRemoved, "Cleanse", 2
	e.ProcessTurn(d, 1, []combatlog.Event{cast(4, "Weakness"), weak, cast(2, "Cleanse"), remove, cast(1, "Fire Cat")})
	events := []combatlog.Event{hit(1, 3, "Fire Cat"), cast(1, "Reckless"), apply(1, 1, "Reckless", "aura", "kModifyIncomingDamage", 30), cast(3, "Fire Cat"), hit(3, 1, "Fire Cat"),
		cast(1, "Light"), apply(1, 2, "Light", "charm", "kModifyOutgoingHeal", 50), cast(2, "Fairy"), hit(2, 1, "Fairy")}
	events[8].Kind = combatlog.EventHeal
	got := e.FinishTurn(events)
	if len(events[0].Changes) != 3 || events[0].Changes[1].Min != 75 || events[0].PredictedMin != 100 ||
		events[4].PredictedMin != 130 || events[8].PredictedMin != 630 || got[2].Targets[0].Min != 630 {
		t.Fatalf("unexpected changes %v %v %v", events[0].Changes, events[4].Changes, events[8].Changes)
	}
}

func TestTurnPlanningOptions(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[0].Hand = []duel.Card{{TemplateID: 21, EnchantID: 27}, {TemplateID: 23}, {TemplateID: 25}, {TemplateID: 26}, {TemplateID: 29}}
	d.Participants[3].Effects = []duel.Effect{{Name: "Tower", Kind: "ward", EffectType: 23, AmountPct: -50}}
	s := e.ProcessSnapshot(d, 1)
	opts := s.BladeOptions
	if len(opts) != 5 {
		t.Fatalf("missing support options %+v", opts)
	}
	if opts[0].Target != "enemy" || opts[0].Team || opts[0].Previews[0].Targets[0].Min != 180 ||
		opts[1].Target != "global" || opts[1].Previews[0].Targets[0].Min != 120 ||
		opts[2].Previews[0].Targets[0].Min != 630 || opts[3].Previews[0].Targets[0].FinalSchool != "Life" ||
		opts[4].Previews[0].Targets[1].Min != 100 || s.AllyPredictions[2][1].Targets[1].Min != 50 {
		t.Fatal("wrong projection or changed live state")
	}
	d.Participants[0].SubCircle = 6
	if len(e.ProcessSnapshot(d, 1).BladeOptions) != 0 {
		t.Fatal("retroactive projection")
	}
}

func TestTurnPipGiftAndRandomCharm(t *testing.T) {
	e, d := turnTestDuel()
	db := e.db.Database
	db.Spells = append(db.Spells,
		&combatdb.Spell{TemplateID: 31, Name: "Gift", Effects: []*combatdb.Effect{{Type: "kModifyPips", Target: "kFriendlySingle", Param: 2}}},
		&combatdb.Spell{TemplateID: 32, Name: "Random charm", Effects: []*combatdb.Effect{{Class: "RandomSpellEffect"}}})
	e.SetDB(spelldb.New(db))
	d.Participants[0].Hand = []duel.Card{{TemplateID: 31}}
	ally := &d.Participants[1]
	ally.Hand = []duel.Card{{TemplateID: 1004}}
	ally.Pips.Normal = 1
	s := e.ProcessSnapshot(d, 1)
	if len(s.BladeOptions) != 1 || s.BladeOptions[0].Previews[0].Targets[0].Min != 240 {
		t.Fatal("missing pip preview")
	}
	d.PhaseName = "Execution"
	gift := apply(1, 2, "Gift", "pip", "kModifyPips", 2)
	gift.Kind = combatlog.EventPipsChanged
	ally.Pips.Normal = 3
	ally.Effects = []duel.Effect{{SpellID: 32, EffectType: 28, DamageType: 3, SourceList: "hanging", Kind: "charm", AmountPct: 35}}
	mid := e.ProcessTurn(d, 1, []combatlog.Event{cast(1, "Gift"), gift})
	if mid.AllyPredictions[2][0].Targets[0].Min != 240 {
		t.Fatal("used future charm or counted pips twice")
	}
	events := []combatlog.Event{cast(1, "Random charm"), apply(1, 2, "Random charm", "charm", "kModifyOutgoingDamage", 35), cast(2, "Tempest"), hit(2, 3, "Tempest")}
	e.ProcessTurn(d, 1, events)
	if events[1].Modifier.School != "Storm" || len(events[3].Changes) != 3 || events[3].PredictedMin != 324 || events[3].Changes[0].Min != 80 {
		t.Fatalf("bad pip or random school replay: %+v", events[3])
	}
}

func TestTurnTickSpendsOnlyMatchingWards(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[2].Effects = []duel.Effect{
		{Name: "Burn", Kind: "overtime", EffectType: 76, DamageType: 1, ParamPerRound: 100},
		{Name: "Feint", Kind: "ward", EffectType: 23, AmountPct: 70},
		{Name: "Ice shield", Kind: "ward", EffectType: 23, AmountPct: -50, DamageType: 2},
	}
	e.ProcessSnapshot(d, 1)
	tick := hit(0, 3, "")
	tick.Kind = combatlog.EventDoTTick
	events := []combatlog.Event{tick, cast(2, "Fire Cat"), hit(2, 3, "Fire Cat")}
	e.FinishTurn(events)
	if len(events[2].Changes) != 2 || events[2].Changes[0].Min != 170 || events[2].PredictedMin != 100 || len(member(e.turn.current(), 3).Effects) != 2 {
		t.Fatalf("bad tick consumption %+v", events[2])
	}
}

func TestTurnDrainIgnoresAbsorbAndPartialShieldPersists(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[2].Effects = []duel.Effect{{Kind: "absorb", EffectType: 38, AmountFlat: 150}}
	e.ProcessSnapshot(d, 1)
	first := hit(2, 3, "Fire Cat")
	first.Hit = &combatlog.HitDetails{Stages: []combatlog.HitStage{{Name: "Outgoing", Amount: 120}}}
	events := []combatlog.Event{cast(1, "Vampire"), hit(1, 3, "Vampire"), cast(2, "Fire Cat"), first, cast(1, "Fire Cat"), hit(1, 3, "Fire Cat")}
	e.FinishTurn(events)
	if len(events[3].Changes) != 0 || events[5].PredictedMin != 70 || d.Participants[2].Effects[0].AmountFlat != 150 {
		t.Fatalf("absorb remaining after drain and partial hit %+v", events[5])
	}
}

func TestTurnCleanseBeforeFirstHitOfSameSpell(t *testing.T) {
	e, d := turnTestDuel()
	d.Participants[1].Effects = []duel.Effect{{Kind: "charm", EffectType: 28, AmountPct: -20}}
	e.ProcessSnapshot(d, 1)
	remove := apply(2, 2, "Fire Cat", "charm", "kModifyOutgoingDamage", -20)
	remove.Kind = combatlog.EventEffectRemoved
	events := []combatlog.Event{cast(2, "Fire Cat"), remove, hit(2, 3, "Fire Cat"), hit(2, 4, "Fire Cat")}
	e.FinishTurn(events)
	for _, ev := range events[2:] {
		if len(ev.Changes) != 2 || ev.Changes[0].Min != 80 || ev.PredictedMin != 100 {
			t.Fatalf("cleanse before area hit %+v", ev)
		}
	}
}
