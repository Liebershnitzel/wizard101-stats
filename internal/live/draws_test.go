package live

import (
	"slices"
	"testing"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

func drawCards(ids ...uint64) []duel.Card {
	var cards []duel.Card
	for _, id := range ids {
		cards = append(cards, duel.Card{TemplateID: id})
	}
	return cards
}

func TestObservedRefillOrder(t *testing.T) {
	engine := NewEngine(nil, nil, nil)
	d := &duel.Duel{DuelID: 100, Round: 1, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 1, IsPlayer: true, MaxHandSize: 4, Hand: drawCards(8, 9, 10, 11)},
		{GID: 2, IsPlayer: true, MaxHandSize: 4, Hand: drawCards(2)},
	}}
	me := &d.Participants[0]
	poll := func() *duel.DrawPreview { return engine.ProcessSnapshot(d, 1).Draws }
	if got := poll(); got.OpenSlots != 0 || len(got.Received) > 0 {
		t.Fatalf("first hand counted as a draw: %+v", got)
	}
	me.Hand = drawCards(8, 10, 11)
	me.Hand[0].EnchantID = 9
	if got := poll(); got.OpenSlots != 1 || len(got.Received) > 0 {
		t.Fatalf("enchantment counted as a draw: %+v", got)
	}
	me.Hand = me.Hand[:1]
	if got := poll(); got.OpenSlots != 3 || len(got.Next) > 0 {
		t.Fatalf("invented order on discard: %+v", got)
	}
	d.Round++
	me.Hand = append(me.Hand, drawCards(12, 13, 13)...)
	poll()
	if got := poll(); got.Round != 2 || !sameCards(got.Received, drawCards(12, 13, 13)) || len(got.Next) > 0 {
		t.Fatalf("lost refill order or duplicate: %+v", got)
	}
	d.DuelID++
	if got := poll(); len(got.Received) > 0 {
		t.Fatal("draws carried into another duel")
	}
}

func TestDrawEstimateRequiresMatchingRefillAndRemainder(t *testing.T) {
	db := spelldb.New(&combatdb.Database{Spells: []*combatdb.Spell{
		{TemplateID: 3, Name: "Feint"}, {TemplateID: 4, Name: "Epic"},
	}})
	for _, reverse := range []bool{false, true} {
		var h drawHistory
		d := &duel.Duel{Round: 1, Participants: []duel.Participant{{GID: 1, IsPlayer: true, MaxHandSize: 4}}}
		me := &d.Participants[0]
		poll := func(hand, deck []duel.Card) *duel.DrawPreview {
			if reverse {
				slices.Reverse(deck)
			}
			me.Hand, me.PlayDeck = hand, deck
			return h.observe(d, 1, db)
		}
		poll(drawCards(9), drawCards(1, 2, 3, 4))
		if got := poll(drawCards(9, 1), drawCards(2, 3, 4)); len(got.Next) > 0 {
			t.Fatal("single match exposed order")
		}
		if got := poll(drawCards(9, 1, 2), drawCards(3, 4)); !sameCards(got.Next, drawCards(3, 4)) || got.Next[0].Name != "Feint" {
			t.Fatalf("reverse=%v next %+v", reverse, got.Next)
		}
		tc := duel.Card{TemplateID: 99, TreasureCard: true}
		if got := poll(append(drawCards(9, 1, 2), tc), drawCards(3, 4)); len(got.Next) != 2 || len(got.Received) != 3 {
			t.Fatal("treasure draw advanced the main deck")
		}
		if got := poll(drawCards(9), drawCards(4, 3)); len(got.Next) > 0 {
			t.Fatal("reordered deck retained stale estimate")
		}
		poll(drawCards(9), drawCards(1, 2, 3, 4))
		if got := poll(drawCards(9, 1, 2), drawCards(4, 3)); len(got.Next) > 0 {
			t.Fatal("matching prefix with changed remainder accepted")
		}
	}
}
