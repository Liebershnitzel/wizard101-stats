package live

import (
	"math"
	"strings"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
)

func isOverTimeEffect(e duel.Effect) bool {
	if e.Kind == "overtime" || e.Kind == "overtime-related" {
		return true
	}
	name := strings.ToLower(e.Name)
	return strings.Contains(name, "overtime") || strings.Contains(name, "over_time")
}

func isHealOverTimeEffect(e duel.Effect) bool {
	if e.EffectType == 77 {
		return true
	}
	name := strings.ToLower(e.Name)
	return strings.Contains(name, "heal")
}

func effectBaseTick(e duel.Effect) float64 {
	if e.ParamPerRound > 0 {
		return float64(e.ParamPerRound)
	}
	// Before its first tick, a live DoT carries the full amount. Once
	// ticking, the client replaces it with the remaining tick count.
	if e.EffectType == 76 && e.RoundsLeft > 0 && e.AmountPct > 0 {
		return math.Trunc(e.AmountPct / float64(e.RoundsLeft))
	}
	if e.AmountFlat > 0 {
		return e.AmountFlat
	}
	if e.AmountPct > 0 {
		return e.AmountPct
	}
	return 0
}

// Memory identifies the spell and target but omits its caster. Resolver
// additions carry the full outgoing amount even after the live effect has
// switched to a per-round parameter and countdown.
func (e *Engine) identifyDOTCasters(d *duel.Duel, results []combatlog.Event) {
	var history []combatlog.Event
	for i := range d.Participants {
		p := &d.Participants[i]
		for j := range p.Effects {
			ef := &p.Effects[j]
			if ef.EffectType != 76 || ef.RoundsLeft <= 0 || ef.Name == "" {
				continue
			}
			if history == nil {
				history = append(e.log.Events(), results...)
			}
			ef.CasterGID = dotCaster(d, p.GID, *ef, history)
		}
	}
}

func dotCaster(d *duel.Duel, target uint64, ef duel.Effect, events []combatlog.Event) uint64 {
	elapsed := 0
	if ef.ParamPerRound > 0 {
		elapsed = ef.RoundsLeft - int(ef.AmountPct)
	}
	var caster uint64
	for i := range events {
		ev := &events[i]
		if ev.DuelID != d.DuelID || ev.TargetGID != target || ev.Kind != combatlog.EventEffectAdded ||
			ev.Modifier == nil || ev.Modifier.Type != "kDamageOverTime" || ev.CasterGID == 0 ||
			!strings.EqualFold(ev.SpellName, ef.Name) {
			continue
		}
		// The first tick occurs either this round or next, depending on initiative.
		age := d.Round - ev.Round
		if age < elapsed || age > elapsed+1 {
			continue
		}
		total := int(ev.Modifier.Param)
		if ef.ParamPerRound > 0 {
			if total/ef.RoundsLeft != ef.ParamPerRound {
				continue
			}
		} else if total != int(ef.AmountPct) {
			continue
		}
		if caster != 0 && caster != ev.CasterGID {
			return 0
		}
		caster = ev.CasterGID
	}
	return caster
}

func tickPierce(d *duel.Duel, team int, school combat.School, caster uint64) (float64, bool) {
	opponent := member(d, caster)
	if caster == 0 {
		for i := range d.Participants {
			p := &d.Participants[i]
			if p.TeamID != team {
				if opponent != nil {
					return 0, false
				}
				opponent = p
			}
		}
	}
	if opponent == nil {
		return 0, false
	}
	c := CasterFromParticipant(*opponent, d)
	pierce, ok := c.PierceBySchool[school]
	if !ok {
		pierce = c.Pierce
	}
	return pierce + c.AuraPierce, true
}

func activeTickTarget(p duel.Participant, belief *infer.TargetBelief) combat.Target {
	target, _, _ := TargetFromParticipant(p, "", nil)
	if belief == nil {
		return target
	}
	// Nonempty school maps replace the scalar for every school, including
	// after a prism. Only fill missing defenses from observations.
	inferred, _, _ := TargetFromParticipant(duel.Participant{}, "", belief)
	if target.Resist == 0 && len(target.ResistBySchool) == 0 {
		target.ResistBySchool = inferred.ResistBySchool
	}
	if target.FlatResist == 0 && len(target.FlatResistBySchool) == 0 {
		target.FlatResistBySchool = inferred.FlatResistBySchool
	}
	return target
}

// EvaluateActiveOverTimes computes live per-tick damage schedules for all active
// hanging DoT/HoT effects on every combatant in d. Each remaining tick consumes
// matching target-side wards/traps/shields/prisms in newest-first order (with
// variant deduplication per tick), so placing a Feint, Trap, or Shield before
// the next tick updates the remaining damage and KO verdict immediately.
func EvaluateActiveOverTimes(d *duel.Duel, tracker *infer.Tracker) {
	if d == nil {
		return
	}
	rules := RulesFromDuel(d)
	for pi := range d.Participants {
		p := &d.Participants[pi]
		p.ActiveDOTs = nil

		type tickSource struct {
			school combat.School
			pierce float64
		}
		var sources []tickSource
		maxRounds := 0
		for _, ef := range p.Effects {
			if !isOverTimeEffect(ef) {
				continue
			}
			baseTick := effectBaseTick(ef)
			if baseTick <= 0 {
				continue
			}
			rounds := ef.RoundsLeft
			if ef.EffectType == 76 && ef.ParamPerRound > 0 && ef.AmountPct > 0 && int(ef.AmountPct) <= rounds {
				rounds = int(ef.AmountPct)
			}
			if rounds <= 0 {
				rounds = 1
			}
			if rounds > 12 {
				rounds = 12
			}
			isHeal := isHealOverTimeEffect(ef)
			school := SchoolFromID(ef.DamageType)
			schoolName := string(school)
			if schoolName == "" {
				schoolName = "Unknown"
			}
			name := ef.Name
			if name == "" || strings.HasPrefix(name, "kPush") || strings.HasPrefix(name, "kDamageOverTime") {
				if isHeal {
					name = schoolName + " HoT"
				} else {
					name = schoolName + " DoT"
				}
			}

			pierce, known := tickPierce(d, p.TeamID, school, ef.CasterGID)
			sources = append(sources, tickSource{school: school, pierce: pierce})
			maxRounds = max(maxRounds, rounds)
			p.ActiveDOTs = append(p.ActiveDOTs, duel.ActiveOverTime{
				UnknownPierce: !isHeal && !known,
				Name:          name, School: schoolName, IsHeal: isHeal, RoundsLeft: rounds, BasePerTick: baseTick,
			})
		}

		// Process all effects in application order before advancing a round.
		if len(sources) == 0 {
			continue
		}
		var belief *infer.TargetBelief
		if tracker != nil {
			if b, ok := tracker.Belief(TargetKey(*p)); ok {
				belief = &b
			}
		}
		target := activeTickTarget(*p, belief)
		// A second DoT can consume a duplicate trap before the first ticks again.
		for t := 1; t <= maxRounds; t++ {
			for i, source := range sources {
				dot := &p.ActiveDOTs[i]
				if t > dot.RoundsLeft {
					continue
				}
				val := dot.BasePerTick
				var consumed []string
				if !dot.IsHeal {
					val, target.Effects, consumed = combat.ResolveDamageTick(source.school, val, source.pierce, target, rules)
				} else {
					// Heal-over-time: apply incoming heal % bonus.
					scale := 1.0
					if p.Stats.UnitScale == "decimal_fraction" || p.Stats.UnitScale == "fraction" {
						scale = 100.0
					}
					inHeal := p.Stats.HealInAllPct * scale
					if inHeal != 0 {
						val = math.Trunc(val * (1.0 + inHeal/100.0))
					}
				}

				dot.TotalRemaining += val
				dot.KillsTarget = !dot.IsHeal && p.HP > 0 && dot.TotalRemaining >= float64(p.HP)
				dot.Ticks = append(dot.Ticks, duel.ActiveOverTimeTick{
					Tick: t, Damage: val, ConsumedWards: consumed, Cumulative: dot.TotalRemaining, Kills: dot.KillsTarget,
				})
				if t == 1 {
					dot.NextTickDamage = val
				}
			}
		}
		for i := range p.ActiveDOTs {
			dot := &p.ActiveDOTs[i]
			amount := int(math.Round(dot.TotalRemaining))
			dot.RemainingHP = max(0, p.HP-amount)
			if dot.IsHeal {
				dot.RemainingHP = p.HP + amount
				if p.MaxHP > 0 {
					dot.RemainingHP = min(dot.RemainingHP, p.MaxHP)
				}
			}
		}
	}
}
