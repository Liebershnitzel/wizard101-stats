package main

import (
	"testing"
	"wizoracle/internal/duel"
)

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
	d.Participants[0].Hand[1].Cloaked = false
	check(20)
	d.Participants[1].Hand = nil
	check(20)
	d.PhaseName = "Execution"
	check(20)
	d.DuelID++
	check(10)
}
