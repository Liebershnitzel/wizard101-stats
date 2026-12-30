package main

import (
	"strings"
	"testing"

	"wizoracle/internal/duel"
)

func TestHoverPlanningOnly(t *testing.T) {
	for _, size := range []int{720, 1080, 1440} {
		w := size * 16 / 9
		if handSlot(w, size, w/2, size/2, 7) != 3 || handSlot(w, size, w/2, 0, 7) != -1 || handSlot(w, size, 10, size/2, 2) != -1 {
			t.Fatal(size)
		}
	}
	s := &duel.Snapshot{Duel: &duel.Duel{PhaseName: "Planning", Participants: []duel.Participant{{GID: 3, Name: "Boss", HP: 300}}}, Predictions: []duel.Prediction{
		{Card: duel.Card{Name: "Hit"}, Targets: []duel.TargetPredict{{Supported: true, GID: 3, Min: 100, Max: 150, CritMin: 200, CritMax: 300, CriticalChance: .5, Accuracy: 95}}},
		{Card: duel.Card{Name: "Hidden", Cloaked: true}},
	}}
	h := makeHand(7, s)
	if !strings.Contains(h.cards[0], "Crit 200–300  (50%)") || h.cards[1] != "" {
		t.Fatal(h)
	}
	s.Duel.PhaseName = "Execution"
	if makeHand(7, s) != nil {
		t.Fatal("stale overlay")
	}
}
