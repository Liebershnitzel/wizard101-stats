package live

import (
	"strings"

	"wizoracle/internal/combat"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
	"wizoracle/internal/spelldb"
)

func selectCaster(d *duel.Duel, casterGID uint64) (duel.Participant, bool) {
	if d == nil || len(d.Participants) == 0 {
		return duel.Participant{}, false
	}
	if casterGID != 0 {
		for _, p := range d.Participants {
			if p.GID == casterGID {
				return p, true
			}
		}
	}
	for _, p := range d.Participants {
		if p.IsPlayer {
			return p, true
		}
	}
	return d.Participants[0], true
}

func resolveCardSpell(c duel.Card, casterP duel.Participant, db *spelldb.DB) (combat.Spell, spelldb.ForecastInput, bool, bool) {
	pool := PipPoolFromParticipant(casterP)
	casterSchool := SchoolFromID(casterP.SchoolID)

	if db != nil {
		sp := db.SpellByTemplateID(uint32(c.TemplateID))
		if sp == nil && strings.TrimSpace(c.Name) != "" {
			sp = db.LookupName(c.Name)
		}
		if sp != nil {
			mapped := spelldb.MapForecastInput(sp)
			if mapped.Type == spelldb.InputPerPip {
				pips := combat.AvailablePipsForSchool(pool, casterSchool, combat.School(sp.School))
				if pips > 0 {
					mapped = spelldb.MapPerPipInput(sp, pips)
				}
			}
			if !mapped.Supported {
				return mapped.Spell, mapped, true, false
			}
			if ench := enchantFlatForCard(c, db); ench != 0 {
				mapped.Spell.Enchant = ench
				if mapped.Spell.Healing != nil {
					mapped.Spell.Healing.Enchant = ench
				}
			}
			return mapped.Spell, mapped, true, true
		}
	}

	if c.BaseMax > 0 {
		sch := SchoolFromID(c.DamageType)
		if sch == "" && c.School != "" {
			sch = combat.School(c.School)
		}
		acc := c.Accuracy
		if acc <= 0 {
			acc = 100
		}
		sp := combat.Spell{
			Name:     c.Name,
			School:   sch,
			Min:      c.BaseMin,
			Max:      c.BaseMax,
			Accuracy: acc,
			Enchant:  enchantFlatForCard(c, db),
			Type:     combat.SpellDirectDamage,
		}
		mapped := spelldb.ForecastInput{
			Spell:      sp,
			Supported:  true,
			Type:       spelldb.InputDirectDamage,
			Confidence: "medium",
			Method:     "card_base_range",
		}
		return sp, mapped, false, true
	}

	return combat.Spell{Name: c.Name}, spelldb.ForecastInput{
		Supported: false,
		Type:      "unknown",
		Notes:     []string{"card not matched in combatdb and carries no decoded base damage range"},
	}, false, false
}

// PredictDuel computes per-card, per-target forecasts for the chosen caster
// using the canonical internal/combat engine and optional infer.Tracker beliefs.
func PredictDuel(d *duel.Duel, casterGID uint64, db *spelldb.DB, tracker *infer.Tracker) []duel.Prediction {
	casterP, ok := selectCaster(d, casterGID)
	if !ok || len(casterP.Hand) == 0 {
		return nil
	}
	return predictCards(d, casterP, casterP.Hand, db, tracker)
}

func predictCards(d *duel.Duel, casterP duel.Participant, cards []duel.Card, db *spelldb.DB, tracker *infer.Tracker) []duel.Prediction {
	rules := RulesFromDuel(d)
	caster := CasterFromParticipant(casterP, d)
	pool := PipPoolFromParticipant(casterP)

	var out []duel.Prediction
	for _, card := range cards {
		sp, mapped, dbMatched, supported := resolveCardSpell(card, casterP, db)
		pred := duel.Prediction{Card: card}

		isHeal := sp.Type == combat.SpellHealing || sp.Type == combat.SpellHealOverTime
		var targets []duel.Participant
		for _, p := range d.Participants {
			if isHeal {
				if p.TeamID == casterP.TeamID {
					targets = append(targets, p)
				}
			} else {
				if p.TeamID != casterP.TeamID {
					targets = append(targets, p)
				}
			}
		}

		for _, tgP := range targets {
			var beliefPtr *infer.TargetBelief
			if tracker != nil {
				if b, found := tracker.Belief(TargetKey(tgP)); found {
					bc := b
					beliefPtr = &bc
				}
			}
			if !supported {
				reason := strings.Join(mapped.Notes, "; ")
				if reason == "" {
					reason = "spell family not supported for exact prediction"
				}
				pred.Targets = append(pred.Targets, duel.TargetPredict{
					GID:               tgP.GID,
					Supported:         false,
					SpellType:         mapped.Type,
					UnsupportedReason: reason,
					EvidenceTier:      string(combat.TierUnsupported),
					Confidence:        "unsupported",
				})
				continue
			}

			tg, tier, conf := TargetFromParticipant(tgP, sp.EffectiveDamageSchool(), beliefPtr)
			var f combat.Forecast
			var err error
			if sp.Type == combat.SpellPerPip && sp.PerPip != nil {
				f, err = combat.ForecastPerPip(sp, pool, caster, tg, rules)
			} else {
				f, err = combat.ForecastSpell(sp, caster, tg, rules)
			}
			if err != nil {
				pred.Targets = append(pred.Targets, duel.TargetPredict{
					GID:               tgP.GID,
					Supported:         false,
					SpellType:         string(sp.Type),
					UnsupportedReason: err.Error(),
					EvidenceTier:      string(combat.TierUnsupported),
					Confidence:        "unsupported",
				})
				continue
			}

			// Upgrade evidence tier to template when target stats were decoded or assumed
			// but card range came from combatdb template.
			if dbMatched && tier == combat.TierUnvalidated {
				tier = combat.TierTemplate
				conf = "template"
			}
			f.EvidenceTier = tier

			tp := duel.TargetPredict{
				GID:                  tgP.GID,
				Min:                  f.NormalMin,
				Max:                  f.NormalMax,
				CritMin:              f.CritMin,
				CritMax:              f.CritMax,
				Kills:                !isHeal && f.NormalMin >= float64(tgP.HP) && tgP.HP > 0,
				Steps:                formatSteps(f),
				Supported:            true,
				SpellType:            string(f.SpellType),
				EvidenceTier:         string(tier),
				Confidence:           conf,
				ExpectedDamage:       f.ExpectedDamage,
				KillProbability:      f.KillProbability,
				KillOnHitProbability: f.KillOnHitProbability,
				CriticalChance:       f.CriticalChance,
				CriticalMultiplier:   f.CriticalMultiplier,
				Accuracy:             f.Accuracy,
				FinalSchool:          string(f.FinalSchool),
				Forecast:             &f,
			}
			if beliefPtr != nil {
				evalSchool := f.FinalSchool
				if evalSchool == "" {
					evalSchool = sp.School
				}
				if c, ok := beliefPtr.Candidate(infer.HiddenResist, evalSchool); ok {
					cc := c
					tp.InferredResist = &cc
				}
				if c, ok := beliefPtr.Candidate(infer.HiddenFlatResist, evalSchool); ok {
					cc := c
					tp.InferredFlatResist = &cc
				}
				if c, ok := beliefPtr.Candidate(infer.HiddenBlock, evalSchool); ok {
					cc := c
					tp.InferredBlock = &cc
				}
			}
			pred.Targets = append(pred.Targets, tp)
		}
		out = append(out, pred)
	}
	return out
}

func (e *Engine) allyForecasts(d *duel.Duel, localGID uint64, local []duel.Prediction) (map[uint64][]duel.Prediction, []duel.AllyPreview, []duel.BladeOption) {
	me, ok := selectCaster(d, localGID)
	if !ok {
		return nil, nil, nil
	}
	effects := e.effectOptions(d, me)
	hands := make(map[uint64][]duel.Prediction)
	var out []duel.AllyPreview
	for _, p := range d.Participants {
		if !p.IsPlayer || p.GID == 0 || p.GID == me.GID || p.TeamID != me.TeamID || p.HP <= 0 {
			continue
		}
		var cards []duel.Card
		for _, card := range p.Hand {
			if !card.Cloaked {
				cards = append(cards, card)
			}
		}
		if len(cards) > 0 {
			hands[p.GID] = predictCards(d, p, cards, e.db, e.tracker)
		}
		start := len(out)
		forecasts := hands[p.GID]
		for index, pred := range hands[p.GID] {
			before := len(out)
			out = appendAttackPreview(out, p.GID, pred, false)
			if len(out) > before {
				out[before].HandIndex = index
			}
		}
		// A visible attack may be unaffordable or unusable on a particular
		// target. Keep the fallback available separately from the real hand.
		if name := e.lastHits[p.GID]; name != "" {
			repeat := predictCards(d, p, []duel.Card{{Name: name}}, e.db, e.tracker)
			before := len(out)
			out = appendAttackPreview(out, p.GID, repeat[0], true)
			if len(out) > before {
				out[before].HandIndex = len(cards)
				cards = append(cards, repeat[0].Card)
				forecasts = append(forecasts, repeat[0])
			}
		}
		// FirstTeam orders the two teams. Within a team, seats act in
		// ascending sub-circle order regardless of who won initiative.
		if len(out) > start && actsBefore(me, p) && !p.Stunned && !me.Stunned {
			for i := range effects {
				e.projectEffect(d, p, cards, out[start:], &effects[i])
			}
		}
		if d.PhaseName == "Planning" && me.HP > 0 && !p.Stunned && !me.Stunned && len(out) > start && len(local) > 0 {
			e.pairAttacks(d, me, p, local, forecasts, out[start:])
		}
	}
	var options []duel.BladeOption
	for _, b := range effects {
		if len(b.option.Previews) > 0 {
			options = append(options, b.option)
		}
	}
	return hands, out, options
}

func isHealing(t duel.TargetPredict) bool {
	return t.SpellType == "healing" || t.SpellType == "heal_over_time"
}

func appendAttackPreview(out []duel.AllyPreview, gid uint64, pred duel.Prediction, repeat bool) []duel.AllyPreview {
	preview := duel.AllyPreview{CasterGID: gid, SpellName: pred.Card.Name, Repeat: repeat}
	for _, t := range pred.Targets {
		if !t.Supported {
			continue
		}
		t.Forecast = nil
		t.Steps = nil
		preview.Targets = append(preview.Targets, t)
	}
	if len(preview.Targets) > 0 {
		return append(out, preview)
	}
	return out
}

func formatSteps(f combat.Forecast) []string {
	var steps []string
	if len(f.Branches) > 0 {
		for _, b := range f.Branches {
			if !b.Critical {
				for _, st := range b.Steps {
					steps = append(steps, formatStepLine(st))
				}
				break
			}
		}
	}
	for _, n := range f.Notes {
		steps = append(steps, n)
	}
	return steps
}

func formatStepLine(st combat.Step) string {
	if st.Note != "" {
		return st.Name + ": " + st.Note
	}
	return st.Name
}
