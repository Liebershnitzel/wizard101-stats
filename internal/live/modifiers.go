package live

import (
	"slices"
	"strings"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

func actsBefore(me, ally duel.Participant) bool {
	return me.TeamID == ally.TeamID && me.SubCircle >= 0 && ally.SubCircle < 8 &&
		me.SubCircle/4 == ally.SubCircle/4 && me.SubCircle < ally.SubCircle
}

// A planning option changes just one side of a later cast. For a single
// ward, compute independent alternatives for each target in one pass.
// The dashboard selects only the recipient's row.
type plannedEffect struct {
	option  duel.BladeOption
	effects []duel.Effect
	globals []duel.Effect
	remove  *combatdb.Effect
	pips    *combatdb.Effect
}

func modifier(sp *combatdb.Spell, mod *combatdb.Effect, param int32, kind string, enchant uint64) (duel.Effect, bool) {
	school := SchoolIDFromName(combat.School(mod.DamageSchool))
	if school == 0 && mod.DamageSchool != "All" {
		return duel.Effect{}, false
	}
	effect := duel.Effect{
		Name: sp.Name, SpellID: uint64(sp.TemplateID), EnchantID: enchant,
		EffectType: duel.EffectTypeID(mod.Type), DamageType: school, Kind: kind, SourceList: "hanging",
	}
	if kind == "aura" {
		effect.SourceList = "aura"
	}
	switch effect.EffectType {
	case 26, 30:
		effect.ConvertTo = duel.ConversionSchool(param)
		if effect.ConvertTo == 0 {
			return duel.Effect{}, false
		}
	case 38, 39:
		effect.AmountFlat = float64(param)
	case 76, 77:
		effect.Kind = "overtime"
		effect.RoundsLeft = int(mod.NumRounds)
		effect.AmountPct = float64(param)
		if effect.EffectType == 77 && effect.RoundsLeft > 0 {
			effect.ParamPerRound = int(param) / effect.RoundsLeft
		}
	case 23, 25, 28, 29, 31, 40, 47, 48, 98, 138, 139:
		effect.AmountPct = float64(param)
	default:
		return duel.Effect{}, false
	}
	return effect, true
}

func (e *Engine) enchantedParam(mod *combatdb.Effect, enchant uint64) int32 {
	return enchantedParam(e.db, mod, enchant)
}

func enchantedParam(db *spelldb.DB, mod *combatdb.Effect, enchant uint64) int32 {
	if enchant == 0 {
		return mod.Param
	}
	sp := db.SpellByTemplateID(uint32(enchant))
	if sp == nil {
		return mod.Param
	}
	bonus := "kModifyCard" + strings.TrimPrefix(mod.Type, "kModify")
	for _, m := range sp.Effects {
		if m != nil && m.Type == bonus {
			return mod.Param + m.Param
		}
	}
	return mod.Param
}

// CardModifiers returns the simple template effects with the same enchant
// adjustments used for previews. Never modify the shared spell database.
func CardModifiers(db *spelldb.DB, sp *combatdb.Spell, enchant uint64) []combatdb.Effect {
	var out []combatdb.Effect
	for _, mod := range simpleEffects(sp.Effects) {
		m := *mod
		m.Param = enchantedParam(db, mod, enchant)
		out = append(out, m)
	}
	return out
}

func simpleEffects(mods []*combatdb.Effect) []*combatdb.Effect {
	var out []*combatdb.Effect
	for _, mod := range mods {
		if mod == nil {
			continue
		}
		switch mod.Class {
		case "EffectListSpellEffect":
			out = append(out, simpleEffects(mod.Effects)...)
		case "", "SpellEffect":
			out = append(out, mod)
		}
	}
	return out
}

func (e *Engine) effectOptions(d *duel.Duel, me duel.Participant) []plannedEffect {
	if e.db == nil || me.HP <= 0 || me.Stunned || d.PhaseName != "Planning" {
		return nil
	}
	var options []plannedEffect
	for index, card := range me.Hand {
		if card.Cloaked || card.TemplateID == 0 {
			continue
		}
		sp := e.db.SpellByTemplateID(uint32(card.TemplateID))
		if sp == nil {
			continue
		}
		b := plannedEffect{option: duel.BladeOption{HandIndex: index}}
		if globals := globalEffects(sp); len(globals) > 0 || sp.TypeName == "Global" {
			b.option.Team, b.option.Target, b.globals = true, "global", globals
			options = append(options, b)
			continue
		}
		for _, m := range simpleEffects(sp.Effects) {
			if m.ChancePerTarget > 0 && m.ChancePerTarget < 100 {
				continue
			}
			var target, kind string
			switch m.Target {
			case "kFriendlySingle", "kFriendlyTeam", "kFriendlyTeamAllAtOnce":
				target, kind = "caster", "charm"
				if strings.HasPrefix(m.Type, "kModifyIncoming") || m.Type == "kAbsorbHeal" {
					target, kind = "friendly", "ward"
				}
			case "kEnemySingle", "kEnemyTeam", "kEnemyTeamAllAtOnce":
				target, kind = "enemy", "ward"
			default:
				continue
			}
			team := strings.Contains(m.Target, "Team")
			if b.option.Target != "" && (b.option.Target != target || b.option.Team != team) {
				continue
			}
			switch m.Type {
			case "kRemoveWard", "kRemoveCharm", "kRemoveAura":
				b.remove = m
			case "kModifyPips", "kModifyPowerPips":
				if target != "caster" {
					continue
				}
				b.pips = m
			default:
				if sp.TypeName == "Aura" {
					kind = "aura"
				}
				effect, ok := modifier(sp, m, e.enchantedParam(m, card.EnchantID), kind, card.EnchantID)
				if !ok {
					continue
				}
				b.effects = append(b.effects, effect)
			}
			b.option.Target, b.option.Team = target, team
		}
		if b.option.Target != "" {
			options = append(options, b)
		}
	}
	return options
}

func addEffect(p *duel.Participant, effect duel.Effect) {
	effect.Order = len(p.Effects) + 1
	for _, active := range p.Effects {
		effect.Order = max(effect.Order, active.Order+1)
	}
	p.Effects = append(p.Effects[:len(p.Effects):len(p.Effects)], effect)
}

func clearAura(p *duel.Participant) {
	p.Effects = slices.DeleteFunc(slices.Clone(p.Effects), func(m duel.Effect) bool {
		return m.SourceList == "aura" || m.Kind == "aura"
	})
}

func removeMatching(p *duel.Participant, mod *combatdb.Effect) {
	if mod.Type == "kRemoveAura" {
		clearAura(p)
		return
	}
	remaining := mod.Param
	p.Effects = slices.Clone(p.Effects)
	for i := len(p.Effects) - 1; i >= 0 && remaining != 0; i-- {
		m := p.Effects[i]
		if !isHangingSource(m) || m.Protected || isOverTimeEffect(m) {
			continue
		}
		ward := m.Kind == "ward" || m.EffectType == 23 || m.EffectType == 25 ||
			m.EffectType == 26 || m.EffectType == 38 || m.EffectType == 39 ||
			m.EffectType == 138 || m.EffectType == 139
		if ward != (mod.Type == "kRemoveWard") {
			continue
		}
		beneficial := m.AmountPct > 0 || m.EffectType == 38
		if m.EffectType == 23 || m.EffectType == 138 || m.Kind == "ward" && m.EffectType == 0 {
			beneficial = m.AmountPct < 0
		}
		if mod.Disposition == "kBeneficial" && !beneficial || mod.Disposition == "kHarmful" && beneficial {
			continue
		}
		p.Effects = slices.Delete(p.Effects, i, i+1)
		remaining--
	}
}

func adjustPips(p *duel.Participant, typ string, amount int32) {
	free := 7 - p.Pips.Normal - p.Pips.Power
	for _, count := range p.Pips.School {
		free -= count
	}
	n := &p.Pips.Normal
	if typ == "kModifyPowerPips" {
		n = &p.Pips.Power
	}
	*n = max(0, *n+min(max(free, 0), int(amount)))
}

func (b *plannedEffect) project(d *duel.Duel, ally duel.Participant) duel.Duel {
	next := *d
	if b.option.Target == "global" {
		next.Globals = b.globals
		return next
	}
	next.Participants = slices.Clone(d.Participants)
	for i := range next.Participants {
		p := &next.Participants[i]
		switch b.option.Target {
		case "caster":
			if p.GID != ally.GID {
				continue
			}
		case "enemy":
			if p.TeamID == ally.TeamID {
				continue
			}
		case "friendly":
			if p.TeamID != ally.TeamID {
				continue
			}
		}
		if b.remove != nil {
			removeMatching(p, b.remove)
		}
		if b.pips != nil {
			adjustPips(p, b.pips.Type, b.pips.Param)
		}
		if len(b.effects) > 0 && b.effects[0].Kind == "aura" {
			clearAura(p)
		}
		for _, effect := range b.effects {
			addEffect(p, effect)
		}
	}
	return next
}

func changed(a, b duel.TargetPredict) bool {
	return a.Supported && b.Supported && (a.Min != b.Min || a.Max != b.Max ||
		a.CritMin != b.CritMin || a.CritMax != b.CritMax || a.FinalSchool != b.FinalSchool ||
		a.Accuracy != b.Accuracy || a.CriticalChance != b.CriticalChance)
}

func (e *Engine) projectEffect(d *duel.Duel, ally duel.Participant, cards []duel.Card, attacks []duel.AllyPreview, b *plannedEffect) {
	next := b.project(d, ally)
	caster, _ := selectCaster(&next, ally.GID)
	for _, attack := range attacks {
		card := cards[attack.HandIndex]
		pred := predictCards(&next, caster, []duel.Card{card}, e.db, e.tracker)[0]
		for i, t := range pred.Targets {
			if i < len(attack.Targets) && changed(attack.Targets[i], t) {
				attack.Targets = pred.Targets
				b.option.Previews = append(b.option.Previews, attack)
				break
			}
		}
	}
}
