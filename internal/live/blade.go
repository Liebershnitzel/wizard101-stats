package live

import (
	"maps"
	"slices"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
)

type plannedBlade struct {
	option  duel.BladeOption
	effects []duel.Effect
}

func actsBefore(me, ally duel.Participant) bool {
	return me.TeamID == ally.TeamID && me.SubCircle >= 0 && ally.SubCircle < 8 &&
		me.SubCircle/4 == ally.SubCircle/4 && me.SubCircle < ally.SubCircle
}

// Only positive, friendly damage charms qualify. An outgoing aura, a
// self-only blade or an unknown school must never become a universal buff.
func (e *Engine) bladeOptions(d *duel.Duel, me duel.Participant) []plannedBlade {
	if e.db == nil || me.HP <= 0 || d.PhaseName != "Planning" {
		return nil
	}
	var blades []plannedBlade
	for index, card := range me.Hand {
		if card.Cloaked || card.TemplateID == 0 {
			continue
		}
		sp := e.db.SpellByTemplateID(uint32(card.TemplateID))
		if sp == nil || sp.TypeName != "Charm" {
			continue
		}
		var bonus int32
		if enchant := e.db.SpellByTemplateID(uint32(card.EnchantID)); card.EnchantID != 0 && enchant != nil {
			for _, mod := range enchant.Effects {
				if mod != nil && mod.Type == "kModifyCardOutgoingDamage" {
					bonus += mod.Param
				}
			}
		}
		b := plannedBlade{option: duel.BladeOption{HandIndex: index}}
		for _, mod := range sp.Effects {
			if mod == nil || mod.Type != "kModifyOutgoingDamage" || mod.Param <= 0 ||
				(mod.Target != "kFriendlySingle" && mod.Target != "kFriendlyTeam") {
				continue
			}
			school := SchoolIDFromName(combat.School(mod.DamageSchool))
			if school == 0 && mod.DamageSchool != "All" {
				continue
			}
			b.option.Team = mod.Target == "kFriendlyTeam"
			b.effects = append(b.effects, duel.Effect{
				Kind: "charm", Name: sp.Name, EffectType: 28, DamageType: school,
				AmountPct: float64(mod.Param + bonus), SpellID: card.TemplateID, EnchantID: card.EnchantID,
			})
		}
		if len(b.effects) > 0 {
			blades = append(blades, b)
		}
	}
	return blades
}

// Apply to a private caster copy before the whole damage pipeline. Multiplying
// final damage would miss charm stacking, shields, flat resist and damage caps.
func withBlade(ally duel.Participant, effects []duel.Effect) duel.Participant {
	order := len(ally.Effects)
	for _, effect := range ally.Effects {
		order = max(order, effect.Order+1)
	}
	ally.Effects = ally.Effects[:len(ally.Effects):len(ally.Effects)]
	for _, effect := range effects {
		effect.Order = order
		order++
		ally.Effects = append(ally.Effects, effect)
	}
	return ally
}

func (e *Engine) projectBlade(d *duel.Duel, ally duel.Participant, cards []duel.Card, attacks []duel.AllyPreview, b *plannedBlade) {
	ally = withBlade(ally, b.effects)
	for _, attack := range attacks {
		card := cards[attack.HandIndex]
		pred := predictCards(d, ally, []duel.Card{card}, e.db, e.tracker)[0]
		// Only offer a preview when the modifier actually changes a hit.
		if bladeChangedHit(attack.Targets, pred.Targets) {
			attack.Targets = pred.Targets
			b.option.Previews = append(b.option.Previews, attack)
		}
	}
}

func bladeChangedHit(base, projected []duel.TargetPredict) bool {
	for _, before := range base {
		for _, after := range projected {
			if after.GID == before.GID && before.Supported && after.Supported &&
				(after.Min != before.Min || after.Max != before.Max ||
					after.CritMin != before.CritMin || after.CritMax != before.CritMax) {
				return true
			}
		}
	}
	return false
}

// Resolution can reveal an ally's attack only after their pips, blades and
// the target's wards are gone. Keep the planning inputs for that round.
type bladeHistory struct {
	plan    duel.Duel
	local   uint64
	options []plannedBlade
	applied map[uint64][]duel.Effect
	attacks map[uint64]duel.AttackPreview
	started bool
}

func (h *bladeHistory) resolving(d *duel.Duel) bool {
	return h.started && h.plan.Round == d.Round
}

func (h *bladeHistory) remember(d *duel.Duel, options []plannedBlade) {
	h.plan = *d
	h.plan.Participants = slices.Clone(d.Participants)
	h.options = options
	h.started = false
	h.applied = make(map[uint64][]duel.Effect)
}

// FinishTurn handles resolver lines that arrive after the duel leaves memory.
func (e *Engine) FinishTurn(local uint64, events []combatlog.Event) map[uint64]duel.AttackPreview {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.observeBlades(local, events)
	for _, event := range events {
		e.log.AppendEvent(event)
	}
	return e.blades.attacks
}

func (e *Engine) observeBlades(local uint64, events []combatlog.Event) {
	h := &e.blades
	if h.local != local {
		*h = bladeHistory{local: local}
	}
	for _, ev := range events {
		if ev.Source != combatlog.SourceClientLog || ev.DuelID != h.plan.DuelID || ev.Round != h.plan.Round || h.applied == nil {
			continue
		}
		if ev.Kind == combatlog.EventBladeApplied && ev.CasterGID == local && ev.TargetGID != local {
			me, _ := selectCaster(&h.plan, local)
			target, ok := selectCaster(&h.plan, ev.TargetGID)
			if !ok || target.GID != ev.TargetGID || !actsBefore(me, target) {
				continue
			}
			h.started = true
			for _, blade := range h.options {
				effect := blade.effects[0]
				if effect.Name == ev.SpellName && effect.AmountPct == ev.ObservedAmount {
					h.applied[ev.TargetGID] = blade.effects
					break
				}
			}
		}
		effects := h.applied[ev.CasterGID]
		if ev.Kind != combatlog.EventCast || len(effects) == 0 {
			continue
		}
		ally, ok := selectCaster(&h.plan, ev.CasterGID)
		if !ok || ally.GID != ev.CasterGID || !ally.IsPlayer {
			continue
		}
		card := revealedAttack(ally.Hand, ev.SpellName)
		pred := predictCards(&h.plan, withBlade(ally, effects), []duel.Card{card}, e.db, e.tracker)[0]
		if preview := appendAttackPreview(nil, ally.GID, pred, false); len(preview) > 0 {
			delete(h.applied, ally.GID)
			if !bladeChangedHit(predictCards(&h.plan, ally, []duel.Card{card}, e.db, e.tracker)[0].Targets, pred.Targets) {
				continue
			}
			h.attacks = maps.Clone(h.attacks)
			if h.attacks == nil {
				h.attacks = make(map[uint64]duel.AttackPreview)
			}
			h.attacks[ally.GID] = duel.AttackPreview{
				DuelID: ev.DuelID, Round: ev.Round, CasterGID: ally.GID, Card: card,
				BladeName: effects[0].Name, BaseCard: card.TemplateID == 0, Targets: preview[0].Targets,
			}
		}
	}
}

func revealedAttack(hand []duel.Card, name string) duel.Card {
	card := duel.Card{Name: name}
	for _, visible := range hand {
		if visible.Cloaked || visible.Name != name {
			continue
		}
		if card.TemplateID != 0 && (visible.EnchantID != card.EnchantID || visible.TemplateID != card.TemplateID) {
			return duel.Card{Name: name}
		}
		card = visible
	}
	return card
}
