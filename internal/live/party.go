package live

import (
	"cmp"
	"slices"

	"wizoracle/internal/duel"
)

type PartyChoice struct {
	GID  uint64
	Card duel.Card
}

type PartyHit struct {
	duel.HitRange
	Caster uint64 `json:"caster_gid"`
}

type PartyForecast struct {
	LocalIndex int        `json:"local_index"`
	Target     uint64     `json:"target_gid"`
	Hits       []PartyHit `json:"hits"`
}

// PreviewParty evaluates one chosen card per teammate and every hoverable
// local attack. Each enemy is a separate what-if target for the whole party.
func (e *Engine) PreviewParty(d *duel.Duel, local uint64, picks []PartyChoice) []PartyForecast {
	if d == nil || d.PhaseName != "Planning" || len(picks) < 1 || len(picks) > 3 {
		return nil
	}
	me := member(d, local)
	if me == nil {
		return nil
	}
	order := append(slices.Clone(picks), PartyChoice{GID: local})
	seats := map[int]bool{}
	for _, choice := range order {
		p := member(d, choice.GID)
		if p == nil || !p.IsPlayer || p.HP <= 0 || p.Stunned || choice.Card.Cloaked || seats[p.SubCircle] ||
			p.GID != local && !actsBefore(*me, *p) && !actsBefore(*p, *me) {
			return nil
		}
		seats[p.SubCircle] = true
	}
	slices.SortFunc(order, func(a, b PartyChoice) int {
		return cmp.Compare(member(d, a.GID).SubCircle, member(d, b.GID).SubCircle)
	})
	var out []PartyForecast
	for i, card := range me.Hand {
		if card.Cloaked {
			continue
		}
		for j := range order {
			if order[j].GID == local {
				order[j].Card = card
			}
		}
		low := e.partyRoll(d, order, false)
		var high map[uint64][]PartyHit
		for _, enemy := range d.Participants {
			hits := low[enemy.GID]
			if len(hits) != len(order) {
				continue
			}
			if hasAbsorb(enemy) {
				if high == nil {
					high = e.partyRoll(d, order, true)
				}
				upper := high[enemy.GID]
				if len(upper) != len(hits) {
					continue
				}
				for j := range hits {
					hits[j].Max = max(hits[j].Max, upper[j].Max)
					hits[j].CritMax = max(hits[j].CritMax, upper[j].CritMax)
				}
			}
			out = append(out, PartyForecast{LocalIndex: i, Target: enemy.GID, Hits: hits})
		}
	}
	return out
}

func hasAbsorb(p duel.Participant) bool {
	return slices.ContainsFunc(p.Effects, func(m duel.Effect) bool { return m.EffectType == 38 || m.Kind == "absorb" })
}

func (e *Engine) partyRoll(d *duel.Duel, order []PartyChoice, high bool) map[uint64][]PartyHit {
	state := *d
	state.Participants = slices.Clone(d.Participants)
	rows := make(map[uint64][]PartyHit)
	for _, choice := range order {
		p := *member(&state, choice.GID)
		sp, _, _, ok := resolveCardSpell(choice.Card, p, e.db)
		if !ok {
			return nil
		}
		pred := predictCards(&state, p, []duel.Card{choice.Card}, e.db, e.tracker)[0]
		wards := e.followUpWards(choice.Card)
		for _, row := range pred.Targets {
			enemy := member(&state, row.GID)
			hit, ok := immediateHit(row)
			if !ok || enemy == nil || enemy.HP <= 0 || enemy.Untargetable {
				continue
			}
			rows[row.GID] = append(rows[row.GID], PartyHit{HitRange: hit, Caster: p.GID})
			spendWards(enemy, sp, CasterFromParticipant(p, &state), RulesFromDuel(&state), row.Forecast, high)
			for _, ward := range wards {
				addEffect(enemy, ward)
			}
		}
	}
	return rows
}
