package main

import (
	"testing"

	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
)

func TestNearbyDuelDoesNotClaimLocalWizard(t *testing.T) {
	nearby := &duel.Duel{DuelID: 42, PhaseName: "Planning", Participants: []duel.Participant{{GID: 8, IsPlayer: true, Hand: []duel.Card{{TemplateID: 7}}}}}
	own := &duel.Duel{DuelID: 2465720795998552171, Participants: []duel.Participant{{GID: 9, IsPlayer: true}}}
	candidates := []duel.CandidateReport{{Addr: 1, DuelID: nearby.DuelID}, {Addr: 2, DuelID: own.DuelID}}
	read := func(addr uint64) (*duel.Duel, error) {
		if addr == 1 {
			return nearby, nil
		}
		return own, nil
	}
	battle := combatlog.LocalBattle{ID: 13205611}
	if localDuel(candidates, battle, 0, read) != 2 || localDuel(candidates[:1], battle, 0, read) != 0 {
		t.Fatal("wrong duel selected")
	}
	battle.Ended = true
	if localDuel(candidates, battle, 0, read) != 0 || localDuel(candidates, combatlog.LocalBattle{}, 0, read) != 0 {
		t.Fatal("spectating a nearby duel")
	}
	if localDuel(candidates, combatlog.LocalBattle{}, 9, read) != 2 {
		t.Fatal("explicit wizard missing")
	}
	nearby.Participants[0].Hand = append(nearby.Participants[0].Hand, duel.Card{TemplateID: 8})
	if !participating(nearby, combatlog.LocalBattle{}, 0, 0) {
		t.Fatal("offline log hand fallback missing")
	}
}

func TestPlanningHandOutweighsScannedAllyStats(t *testing.T) {
	var selector wizardSelector
	d := &duel.Duel{DuelID: 1, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 10, IsPlayer: true, GameStatsAddr: 100, Hand: []duel.Card{{TemplateID: 1}, {TemplateID: 2, Cloaked: true}}},
		{GID: 20, IsPlayer: true, Hand: []duel.Card{{TemplateID: 3}, {TemplateID: 4}}},
	}}
	check := func(want uint64) {
		t.Helper()
		if got := selector.choose(d, &duel.Stats{}, 100); got != want {
			t.Fatalf("selected wizard %d, want %d", got, want)
		}
	}
	check(20)
	d.Participants[1].Hand = nil
	check(20)
	both := d.Participants
	d.Participants = both[:1]
	check(0)
	d.Participants = both
	check(20)
	d.PhaseName = "Execution"
	check(20)
	d.DuelID++
	check(10)
}

func TestMissingProvisionalHandAfterGracePeriod(t *testing.T) {
	cards := []duel.Card{{TemplateID: 1}, {TemplateID: 2}}
	for _, confirmed := range []bool{false, true} {
		var selector wizardSelector
		ally := duel.Participant{GID: 10, IsPlayer: true, Hand: cards}
		if confirmed {
			ally.GameStatsAddr = 200
		}
		d := &duel.Duel{DuelID: 1, PhaseName: "Planning", Participants: []duel.Participant{ally}}
		selector.choose(d, &ally.Stats, 200)
		d.Participants = []duel.Participant{{GID: 20, IsPlayer: true, GameStatsAddr: 100, Hand: cards[:1]}}
		if selector.choose(d, &duel.Stats{}, 100) != 0 {
			t.Fatal("switched before the grace period")
		}
		got := selector.recoverMissing(d, &duel.Stats{}, 100)
		if confirmed && got != 0 || !confirmed && got != 20 {
			t.Fatalf("confirmed=%t, recovered wizard %d", confirmed, got)
		}
	}
}

func TestPlanningRecoversWhenConfirmedWizardLeaves(t *testing.T) {
	var selector wizardSelector
	cards := []duel.Card{{TemplateID: 1}, {TemplateID: 2}}
	ally := duel.Participant{GID: 10, IsPlayer: true, GameStatsAddr: 100, Hand: cards}
	d := &duel.Duel{DuelID: 1, PhaseName: "Planning", Participants: []duel.Participant{ally}}
	if got := selector.choose(d, &ally.Stats, 100); got != ally.GID {
		t.Fatal("expected initial hand and stats match")
	}
	d.Participants = []duel.Participant{{GID: 20, IsPlayer: true, Hand: cards}}
	if got := selector.choose(d, nil, 0); got != 20 {
		t.Fatalf("selected %d after the previous wizard left, want 20", got)
	}
}

func TestJoiningDuringAnimationPrefersMatchingStats(t *testing.T) {
	var selector wizardSelector
	cards := []duel.Card{{TemplateID: 1}, {TemplateID: 2}}
	d := &duel.Duel{DuelID: 1, PhaseName: "Execution", Participants: []duel.Participant{
		{GID: 10, IsPlayer: true, Hand: cards},
		{GID: 20, IsPlayer: true, GameStatsAddr: 100},
	}}
	if got := selector.choose(d, &duel.Stats{}, 100); got != 20 {
		t.Fatalf("animation reveal overrode the stats match, got %d", got)
	}
	d.PhaseName = "Planning"
	d.Participants[0].Hand = nil
	d.Participants[1].Hand = cards[:1]
	if got := selector.choose(d, &duel.Stats{}, 100); got != 20 {
		t.Fatalf("wrong owner after one-card refill, got %d", got)
	}
}

func TestPlanningWizardSurvivesOtherPhases(t *testing.T) {
	var selector wizardSelector
	storm := duel.Participant{GID: 10, IsPlayer: true, GameStatsAddr: 100, SchoolID: 3}
	death := duel.Participant{GID: 20, IsPlayer: true, GameStatsAddr: 200, SchoolID: 6,
		Hand: []duel.Card{{TemplateID: 1}, {TemplateID: 2}}}
	d := &duel.Duel{DuelID: 1, Participants: []duel.Participant{storm, death}}
	check := func(phase string, want uint64) {
		t.Helper()
		d.PhaseName = phase
		if got := selector.choose(d, &storm.Stats, storm.GameStatsAddr); got != want {
			t.Fatalf("%s selected wizard %d, want %d", phase, got, want)
		}
	}
	check("Planning", death.GID)
	check("Execution", death.GID)
	// During animations the client can reveal a teammate's cards, hide
	// ours or leave our participant out of a partial poll entirely.
	storm.Hand, death.Hand = death.Hand, nil
	d.Participants = []duel.Participant{storm}
	check("Execution", 0)
	d.Participants = []duel.Participant{death, storm}
	check("Execution", death.GID)
	check("Resolution", death.GID)
	check("PrePlanning", death.GID)
	check("Planning", storm.GID)
}

func TestSingleCardHandsUseNewStatsEvidence(t *testing.T) {
	var selector wizardSelector
	card := []duel.Card{{TemplateID: 1}}
	d := &duel.Duel{DuelID: 1, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 10, IsPlayer: true, Hand: card},
		{GID: 20, IsPlayer: true, GameStatsAddr: 100},
	}}
	selector.choose(d, nil, 0)
	d.Participants[1].Hand = card
	if got := selector.choose(d, &duel.Stats{}, 100); got != 20 {
		t.Fatalf("new stats match did not correct provisional wizard %d", got)
	}
}

func TestProvisionalHandYieldsToMatchingWizard(t *testing.T) {
	var selector wizardSelector
	cards := []duel.Card{{TemplateID: 1}, {TemplateID: 2}}
	d := &duel.Duel{DuelID: 1, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 10, IsPlayer: true, GameStatsAddr: 100},
		{GID: 20, IsPlayer: true, Hand: cards},
	}}
	// The ally loads first, then both hands appear, then the ally disappears.
	selector.choose(d, &duel.Stats{}, 100)
	d.Participants[0].Hand = cards
	if got := selector.choose(d, &duel.Stats{}, 100); got != 10 {
		t.Fatal("first visible hand overrode matching stats when both hands loaded")
	}
	d.Participants[1].Hand = nil
	if got := selector.choose(d, &duel.Stats{}, 100); got != 10 {
		t.Fatal("matching hand and stats failed to identify wizard")
	}
	d.Participants[0].Hand = nil
	d.Participants[1].Hand = cards
	if got := selector.choose(d, nil, 0); got != 10 {
		t.Fatal("discard switched away from confirmed wizard")
	}
}
