package live

import (
	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
)

// A confirmed global replaces the prior bubble regardless of caster, even
// when the global is the secondary effect of a damage spell.
func globalEffects(sp *combatdb.Spell) []duel.Effect {
	var out []duel.Effect
	var visit func([]*combatdb.Effect)
	visit = func(effects []*combatdb.Effect) {
		for _, effect := range effects {
			if effect == nil {
				continue
			}
			if effect.Class == "EffectListSpellEffect" {
				visit(effect.Effects)
				continue
			}
			if effect.Target != "kGlobal" {
				continue
			}
			g := duel.Effect{Name: sp.Name, SpellID: uint64(sp.TemplateID), Kind: "global", SourceList: "client_log",
				EffectType: duel.EffectTypeID(effect.Type), DamageType: SchoolIDFromName(combat.School(effect.DamageSchool)),
				RoundsLeft: int(effect.NumRounds), EffectTarget: 3}
			switch g.EffectType {
			case 24:
				g.AmountFlat = float64(effect.Param)
			case 30:
				g.ConvertTo = duel.ConversionSchool(effect.Param)
			case 0:
				continue
			default:
				g.AmountPct = float64(effect.Param)
			}
			out = append(out, g)
		}
	}
	visit(sp.Effects)
	return out
}

func (e *Engine) updateBubble(d *duel.Duel, results []combatlog.Event) {
	for _, ev := range results {
		if ev.DuelID != d.DuelID || ev.Source != combatlog.SourceClientLog || e.db == nil {
			continue
		}
		if ev.Kind == combatlog.EventDamage && ev.Hit != nil {
			// Match the bubble active at this point in resolver order. A
			// later cast in this batch may change the cap again.
			stages := ev.Hit.Stages
			for _, g := range e.bubble {
				if g.EffectType != 24 || g.AmountFlat != ev.ObservedAmount || g.RoundsLeft > 0 && ev.Round-e.bubbleRound >= g.RoundsLeft {
					continue
				}
				if n := len(stages); n >= 2 && stages[n-1].Name == "Hit" && stages[n-2].Amount > stages[n-1].Amount {
					stages[n-1].Name = g.Name + " cap"
				}
			}
		}
		if ev.Kind != combatlog.EventCast {
			continue
		}
		sp := e.db.LookupName(ev.SpellName)
		if sp == nil {
			continue
		}
		if effects := globalEffects(sp); len(effects) > 0 || sp.TypeName == "Global" {
			e.bubble = effects
			e.bubbleRound = ev.Round
		}
	}
	// Prefer a decoded live field, and never stack it with the trace copy.
	if len(d.Globals) > 0 && d.Globals[0].SourceList != "client_log" {
		return
	}
	d.Globals = nil
	for _, g := range e.bubble {
		if g.RoundsLeft > 0 {
			g.RoundsLeft -= max(0, d.Round-e.bubbleRound)
			if g.RoundsLeft <= 0 {
				continue
			}
		}
		d.Globals = append(d.Globals, g)
	}
}
