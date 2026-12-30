package live

import (
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
)

type attackHistory struct {
	duelID, caster uint64
	round          int
	planning       []duel.Prediction
	last           *duel.AttackPreview
}

// Match the cast against the last planning hand, preserving enchantments
// when duplicate copies of a spell are in the player's hand.
func (h *attackHistory) capture(d *duel.Duel, caster uint64, results []combatlog.Event) {
	if h.caster != caster || h.round != d.Round || len(h.planning) == 0 {
		return
	}
	player, ok := selectCaster(d, caster)
	if !ok || player.GID != caster {
		return
	}
	var spell string
	for _, ev := range results {
		if ev.Round == h.round && ev.CasterGID == caster && ev.Kind == combatlog.EventCast {
			spell = ev.SpellName
			break
		}
	}
	if spell == "" && d.PhaseName != "Execution" {
		return
	}
	type key struct {
		name        string
		id, enchant uint64
	}
	identity := func(c duel.Card) key { return key{c.Name, c.TemplateID, c.EnchantID} }
	remaining := map[key]int{}
	for _, card := range player.Hand {
		remaining[identity(card)]++
	}
	var removed, named *duel.Prediction
	var candidates, byName int
	for i := range h.planning {
		p := &h.planning[i]
		if spell != "" && p.Card.Name != spell {
			continue
		}
		if spell != "" {
			named = p
			byName++
		}
		k := identity(p.Card)
		if remaining[k] > 0 {
			remaining[k]--
			continue
		}
		removed = p
		candidates++
	}
	if candidates != 1 {
		if byName != 1 {
			return
		}
		removed = named
	}
	attack := &duel.AttackPreview{DuelID: h.duelID, Round: h.round, CasterGID: caster, Card: removed.Card}
	for _, t := range removed.Targets {
		if !t.Supported || t.SpellType == "healing" || t.SpellType == "heal_over_time" {
			continue
		}
		t.Forecast = nil
		t.Steps = nil
		attack.Targets = append(attack.Targets, t)
	}
	if len(attack.Targets) > 0 {
		h.last = attack
	}
}

func (h *attackHistory) compare(ev *combatlog.Event) {
	last := h.last
	if last == nil || ev.Kind != combatlog.EventDamage || ev.CasterGID != last.CasterGID ||
		ev.Round != last.Round || ev.SpellName != last.Card.Name || ev.DuelID != last.DuelID {
		return
	}
	for _, t := range last.Targets {
		if t.GID != ev.TargetGID {
			continue
		}
		// A single resolver delta cannot be compared with a whole DoT or multi-hit total.
		if t.SpellType != "direct_damage" && t.SpellType != "drain" {
			return
		}
		ev.BaseCard = last.BaseCard
		ev.PredictedMin, ev.PredictedMax = t.Min, t.Max
		ev.PredictedCritMin, ev.PredictedCritMax = t.CritMin, t.CritMax
		within, delta := combatlog.CompareWithPrediction(ev.ObservedAmount, t)
		ev.WithinPredicted = &within
		ev.DeltaFromPred = delta
		return
	}
}
