package live

import (
	"math"
	"slices"
	"strings"

	"wizoracle/internal/combat"
	"wizoracle/internal/duel"
)

// PreviewPair evaluates a manually chosen base card without putting it
// in the ally's visible hand, last cast, or history of known attacks.
func (e *Engine) PreviewPair(d *duel.Duel, localGID, allyGID uint64, spellID string) []duel.AttackPair {
	if d == nil || d.PhaseName != "Planning" || localGID == allyGID {
		return nil
	}
	me, ally := member(d, localGID), member(d, allyGID)
	if me == nil || ally == nil || !me.IsPlayer || !ally.IsPlayer || me.TeamID != ally.TeamID ||
		me.HP <= 0 || ally.HP <= 0 || me.Stunned || ally.Stunned {
		return nil
	}
	sp := e.db.SpellByID(spellID)
	if sp == nil {
		return nil
	}
	card := duel.Card{TemplateID: uint64(sp.TemplateID), Name: sp.Name, School: sp.School}
	local := PredictDuel(d, localGID, e.db, e.tracker)
	other := predictCards(d, *ally, []duel.Card{card}, e.db, e.tracker)
	previews := []duel.AllyPreview{{CasterGID: allyGID, SpellName: sp.Name}}
	e.pairAttacks(d, *me, *ally, local, other, previews)
	return previews[0].Pairs
}

// Only immediate damage can combine for a KO this turn. Pure DoTs,
// utility cards and heals don't have an immediate attack to pair.
func immediateHit(t duel.TargetPredict) (duel.HitRange, bool) {
	f := t.Forecast
	if !t.Supported || isHealing(t) || f == nil {
		return duel.HitRange{}, false
	}
	initial := f.OverTime != nil
	if initial {
		if f.OverTime.Initial == nil {
			return duel.HitRange{}, false
		}
		f = &f.OverTime.Initial.Forecast
	}
	return duel.HitRange{
		Min: f.NormalMin, Max: f.NormalMax, CritMin: f.CritMin, CritMax: f.CritMax,
		CriticalChance: f.CriticalChance, Accuracy: t.Accuracy, Initial: initial,
	}, true
}

// Advance just the enemy's wards for the second wizard. A partial absorb
// can leave different amounts at the two ends of the first spell's roll.
func spendWards(p *duel.Participant, sp combat.Spell, caster combat.Caster, rules combat.Rules, f *combat.Forecast, high bool) {
	if len(p.Effects) == 0 {
		return
	}
	original := p.Effects
	p.Effects = slices.Clone(p.Effects)
	spent := false
	for i := range p.Effects {
		p.Effects[i].Order = i + 1
	}
	pulse := func(part combat.Spell, forecast *combat.Forecast) {
		if len(forecast.Rolls) > 0 {
			part.Min = forecast.Rolls[0]
			if high {
				part.Min = forecast.Rolls[len(forecast.Rolls)-1]
			}
		}
		t, _, _ := TargetFromParticipant(*p, part.EffectiveDamageSchool(), nil)
		_, left := combat.EffectsAfterHit(part, caster, t, rules, nil)
		if !slices.Equal(t.Effects, left) {
			spent = true
			updateWards(p, t.Effects, left)
		}
	}
	switch {
	case f.MultiHit != nil:
		sp.Enchant = math.Trunc(sp.Enchant / float64(len(f.MultiHit.SubHits)))
		for _, hit := range f.MultiHit.SubHits {
			sp.DamageSchool = hit.School
			pulse(sp, &hit.Forecast)
		}
	case f.OverTime != nil:
		sp.Enchant = math.Trunc(sp.Enchant / 2)
		pulse(sp, &f.OverTime.Initial.Forecast)
	default:
		pulse(sp, f)
	}
	if !spent {
		p.Effects = original
	}
}

// A hit can itself leave a trap or prism for the next wizard. Random
// effects have to wait for confirmation in the resolver.
func (e *Engine) followUpWards(card duel.Card) []duel.Effect {
	sp := e.db.SpellByTemplateID(uint32(card.TemplateID))
	if sp == nil {
		sp = e.db.LookupName(card.Name)
	}
	if sp == nil {
		return nil
	}
	var effects []duel.Effect
	for _, mod := range simpleEffects(sp.Effects) {
		if !strings.HasPrefix(mod.Target, "kEnemy") || !strings.HasPrefix(mod.Type, "kModifyIncomingDamage") ||
			mod.ChancePerTarget > 0 && mod.ChancePerTarget < 100 {
			continue
		}
		if effect, ok := modifier(sp, mod, e.enchantedParam(mod, card.EnchantID), "ward", card.EnchantID); ok {
			effects = append(effects, effect)
		}
	}
	return effects
}

func (e *Engine) pairAttacks(d *duel.Duel, me, ally duel.Participant, local, other []duel.Prediction, previews []duel.AllyPreview) {
	allyFirst := actsBefore(ally, me)
	if !allyFirst && !actsBefore(me, ally) {
		return
	}
	first, second := me, ally
	openers, finishers := local, other
	if allyFirst {
		first, second = ally, me
		openers, finishers = other, local
	}
	byIndex := make(map[int]*duel.AllyPreview)
	for i := range previews {
		byIndex[previews[i].HandIndex] = &previews[i]
	}
	caster, rules := CasterFromParticipant(first, d), RulesFromDuel(d)
	for i, opener := range openers {
		if opener.Card.Cloaked {
			continue
		}
		sp, _, _, ok := resolveCardSpell(opener.Card, first, e.db)
		if !ok {
			continue
		}
		wards := e.followUpWards(opener.Card)
		for _, row := range opener.Targets {
			hit, ok := immediateHit(row)
			enemy := member(d, row.GID)
			if !ok || enemy == nil || enemy.HP <= 0 || enemy.Untargetable {
				continue
			}
			low := *enemy
			spendWards(&low, sp, caster, rules, row.Forecast, false)
			high := low
			if hasAbsorb(*enemy) {
				high = *enemy
				spendWards(&high, sp, caster, rules, row.Forecast, true)
			}
			for _, ward := range wards {
				addEffect(&low, ward)
				addEffect(&high, ward)
			}
			for j, finisher := range finishers {
				localIndex, allyIndex := i, j
				if allyFirst {
					localIndex, allyIndex = j, i
				}
				preview := byIndex[allyIndex]
				if preview == nil || finisher.Card.Cloaked {
					continue
				}
				next, ok := e.secondHit(d, second, finisher, low, high)
				if ok {
					preview.Pairs = append(preview.Pairs, duel.AttackPair{
						LocalIndex: localIndex, TargetGID: enemy.GID, AllyFirst: allyFirst, First: hit, Second: next,
					})
				}
			}
		}
	}
}

func (e *Engine) secondHit(d *duel.Duel, caster duel.Participant, pred duel.Prediction, low, high duel.Participant) (duel.HitRange, bool) {
	for _, row := range pred.Targets {
		if row.GID != low.GID {
			continue
		}
		base, ok := immediateHit(row)
		if !ok {
			break
		}
		// Reuse the ordinary forecast when the opening hit changed nothing.
		forecast := func(target duel.Participant) (duel.HitRange, bool) {
			if slices.Equal(target.Effects, member(d, target.GID).Effects) {
				return base, true
			}
			next := *d
			next.Participants = slices.Clone(d.Participants)
			*member(&next, target.GID) = target
			result := predictCards(&next, caster, []duel.Card{pred.Card}, e.db, e.tracker)
			for _, t := range result[0].Targets {
				if t.GID == target.GID {
					return immediateHit(t)
				}
			}
			return duel.HitRange{}, false
		}
		a, ok := forecast(low)
		if !ok || slices.Equal(low.Effects, high.Effects) {
			return a, ok
		}
		b, ok := forecast(high)
		a.Min, a.Max = min(a.Min, b.Min), max(a.Max, b.Max)
		a.CritMin, a.CritMax = min(a.CritMin, b.CritMin), max(a.CritMax, b.CritMax)
		return a, ok
	}
	return duel.HitRange{}, false
}
