package live

import (
	"slices"

	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

type drawHistory struct {
	caster     uint64
	hand, deck []duel.Card
	received   []duel.Card
	round      int
	fromBack   bool
	matched    int
}

func sameCards(a, b []duel.Card) bool {
	return slices.EqualFunc(a, b, func(x, y duel.Card) bool {
		return x.TemplateID == y.TemplateID && x.EnchantID == y.EnchantID
	})
}

// A refill must remove exactly the observed cards from one end and leave
// every other card in place. A reshuffle or mismatched refill cancels the estimate.
func (h *drawHistory) checkOrder(deck, added []duel.Card) {
	if len(deck) == 0 || len(h.deck) != len(deck)+len(added) {
		h.matched = 0
		return
	}
	if len(added) == 0 {
		if !sameCards(deck, h.deck) {
			h.matched = 0
		}
		return
	}
	front := sameCards(h.deck[:len(added)], added) && sameCards(h.deck[len(added):], deck)
	reversed := slices.Clone(added)
	slices.Reverse(reversed)
	back := sameCards(h.deck[len(deck):], reversed) && sameCards(h.deck[:len(deck)], deck)
	if front == back {
		h.matched = 0
		return
	}
	if h.fromBack != back {
		h.matched = 0
		h.fromBack = back
	}
	h.matched += len(added)
}

func (h *drawHistory) observe(d *duel.Duel, caster uint64, db *spelldb.DB) *duel.DrawPreview {
	p, ok := selectCaster(d, caster)
	if !ok || !p.IsPlayer || p.GID != caster || caster == 0 || p.MaxHandSize <= 0 ||
		len(p.Hand) > p.MaxHandSize || len(p.HandDecode.Warnings) != 0 {
		*h = drawHistory{}
		return nil
	}
	for _, card := range p.Hand {
		if card.TemplateID == 0 || card.Cloaked {
			*h = drawHistory{}
			return nil
		}
	}
	if h.caster != caster {
		if len(p.Hand) == 0 {
			return nil
		}
		*h = drawHistory{caster: caster}
	} else {
		// Existing cards stay in order and arrivals are appended. A changed
		// prefix can mean enchanting, fusion or missed polls, so skip it.
		var mainDraws []duel.Card
		if len(p.Hand) > len(h.hand) && sameCards(h.hand, p.Hand[:len(h.hand)]) {
			if h.round != d.Round {
				h.received = nil
				h.round = d.Round
			}
			for _, card := range p.Hand[len(h.hand):] {
				h.received = append(h.received, card)
				if !card.TreasureCard && !card.SideBoard {
					mainDraws = append(mainDraws, card)
				}
			}
		}
		h.checkOrder(p.PlayDeck, mainDraws)
	}
	h.hand = slices.Clone(p.Hand)
	h.deck = slices.Clone(p.PlayDeck)
	out := &duel.DrawPreview{OpenSlots: p.MaxHandSize - len(p.Hand), Round: h.round, Received: h.received}
	if h.matched < 2 {
		return out
	}
	for i := 0; i < min(p.MaxHandSize, len(h.deck)); i++ {
		index := i
		if h.fromBack {
			index = len(h.deck) - 1 - i
		}
		card := h.deck[index]
		spell := db.SpellByTemplateID(uint32(card.TemplateID))
		if spell == nil || spell.Name == "" {
			break
		}
		card.Name = spell.Name
		if enchant := db.SpellByTemplateID(uint32(card.EnchantID)); enchant != nil {
			card.EnchantName = enchant.Name
		}
		out.Next = append(out.Next, card)
	}
	return out
}
