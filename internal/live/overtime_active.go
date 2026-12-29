package live

import (
	"fmt"
	"math"
	"strings"

	"wizoracle/internal/combat"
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

// An active effect lacks a caster ID. Only estimate gear pierce when
// there is one possible opposing caster.
func tickPierce(d *duel.Duel, team int, school combat.School) float64 {
	var opponent *duel.Participant
	for i := range d.Participants {
		p := &d.Participants[i]
		if p.TeamID != team {
			if opponent != nil {
				return 0
			}
			opponent = p
		}
	}
	if opponent == nil {
		return 0
	}
	c := CasterFromParticipant(*opponent, d)
	pierce, ok := c.PierceBySchool[school]
	if !ok {
		pierce = c.Pierce
	}
	if d.ScalarPierce > 0 {
		pierce *= d.ScalarPierce
	}
	return math.Max(0, pierce)
}

func wardMatchesSchool(w duel.Effect, schoolID int) bool {
	if w.DamageType <= 0 || schoolID <= 0 {
		return true
	}
	return w.DamageType == schoolID
}

func wardVariantKey(w duel.Effect) string {
	return fmt.Sprintf("%s|%s|%s|%d|%.2f|%.2f", w.Kind, w.Name, variantForEffect(w), w.DamageType, w.AmountPct, w.AmountFlat)
}

func wardDisplayName(w duel.Effect) string {
	if w.Kind == "prism" {
		if w.Name != "" {
			return w.Name
		}
		return "Prism"
	}
	if w.Kind == "absorb" {
		return fmt.Sprintf("Absorb %.0f", math.Abs(w.AmountFlat))
	}
	v := math.Round(w.AmountPct)
	base := w.Name
	if base == "" {
		if v > 0 {
			base = "Trap"
		} else {
			base = "Shield"
		}
	}
	if v > 0 {
		return fmt.Sprintf("%s +%.0f%%", base, v)
	}
	if v < 0 {
		return fmt.Sprintf("%s %.0f%%", base, v)
	}
	return base
}

func targetResistPercent(p duel.Participant, school combat.School, tracker *infer.Tracker) float64 {
	// Prefer decoded WizGameStats resist when present.
	scale := 1.0
	if p.Stats.UnitScale == "decimal_fraction" || p.Stats.UnitScale == "fraction" {
		scale = 100.0
	}
	total := p.Stats.ResistAllPct * scale
	if idx, ok := PositionalVectorIndex(school); ok && p.Stats.ResistByIndex.Valid && idx < len(p.Stats.ResistByIndex.Values) {
		total += p.Stats.ResistByIndex.Values[idx] * scale
	}
	if total == 0 && p.Stats.StatResist != 0 {
		total = p.Stats.StatResist * scale
	}
	// If decoded resist is 0 and tracker has an inferred resist midpoint for this target, use it.
	if total == 0 && tracker != nil && school != "" {
		if b, ok := tracker.Belief(TargetKey(p)); ok {
			if sb, ok := b.Schools[school]; ok && sb.Resist.Informative && len(sb.Resist.Ranges) > 0 {
				r := sb.Resist.Ranges[0]
				total = (r.Min + r.Max) / 2
			}
		}
	}
	return total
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

		// Build target-side consumable ward pool in newest-first order (reverse of list order).
		var wardPool []duel.Effect
		for i := len(p.Effects) - 1; i >= 0; i-- {
			ef := p.Effects[i]
			if ef.Kind == "ward" || ef.Kind == "prism" || ef.Kind == "absorb" {
				wardPool = append(wardPool, ef)
			}
		}

		type tickSource struct {
			schoolID  int
			pierce    float64
			target    combat.Target
			remainder float64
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

			target, _, _ := TargetFromParticipant(*p, school, nil)
			source := tickSource{schoolID: ef.DamageType, pierce: tickPierce(d, p.TeamID, school), target: target}
			if ef.EffectType == 76 && ef.ParamPerRound == 0 && ef.RoundsLeft == rounds && ef.AmountPct > 0 {
				source.remainder = ef.AmountPct - baseTick*float64(rounds)
			}
			sources = append(sources, source)
			maxRounds = max(maxRounds, rounds)
			p.ActiveDOTs = append(p.ActiveDOTs, duel.ActiveOverTime{
				Name: name, School: schoolName, IsHeal: isHeal, RoundsLeft: rounds, BasePerTick: baseTick,
			})
		}

		// Process all effects in application order before advancing a round.
		// A second DoT can consume a duplicate trap before the first ticks again.
		for t := 1; t <= maxRounds; t++ {
			for i, source := range sources {
				dot := &p.ActiveDOTs[i]
				if t > dot.RoundsLeft {
					continue
				}
				val := dot.BasePerTick
				if t == dot.RoundsLeft {
					val += source.remainder
				}
				curSchoolID := source.schoolID
				school := SchoolFromID(curSchoolID)
				curSchool := school
				var consumed []string

				if !dot.IsHeal {
					pierce := source.pierce
					if rules.GlobalPierceSchool == "" || rules.GlobalPierceSchool == school {
						pierce += rules.GlobalPierce
					}
					target := source.target
					aura := target.AuraResist + target.AuraResistBySchool[school]
					spent := math.Min(pierce, math.Max(0, aura))
					pierce -= spent
					val = math.Trunc(val * (1 - (aura-spent)/100))
					// Newest-first ward consumption for this tick, deduplicated by variant per tick.
					usedVariants := map[string]bool{}
					var nextPool []duel.Effect
					for _, w := range wardPool {
						if val <= 0 || !wardMatchesSchool(w, curSchoolID) {
							nextPool = append(nextPool, w)
							continue
						}
						vk := wardVariantKey(w)
						if usedVariants[vk] {
							// Identical duplicate ward stays for the next tick!
							nextPool = append(nextPool, w)
							continue
						}
						usedVariants[vk] = true
						consumed = append(consumed, wardDisplayName(w))
						switch w.Kind {
						case "ward":
							spent := math.Min(pierce, math.Max(0, -w.AmountPct))
							pierce -= spent
							val = math.Trunc(val * (1.0 + (w.AmountPct+spent)/100.0))
						case "absorb":
							abs := math.Abs(w.AmountFlat)
							if abs > 0 {
								if abs >= val {
									rem := abs - val
									val = 0
									if rem > 0 {
										w.AmountFlat = rem
										nextPool = append(nextPool, w)
									}
								} else {
									val -= abs
								}
							}
						case "prism":
							if w.ConvertTo != 0 {
								curSchoolID = w.ConvertTo
								curSchool = SchoolFromID(curSchoolID)
							}
						}
					}
					wardPool = nextPool

					flat, ok := target.FlatResistBySchool[curSchool]
					if !ok {
						flat = target.FlatResist
					}
					val = math.Max(0, val-flat)
					resPct := targetResistPercent(*p, curSchool, tracker)
					resPct -= math.Min(pierce, math.Max(0, resPct))
					if resPct != 0 {
						val = math.Trunc(val * (1.0 - resPct/100.0))
					}
					// The hanging amount already includes the caster's outgoing
					// modifiers. Apply the battlefield ceiling after defenses.
					val = math.Max(0, val)
					if rules.GlobalHitCap > 0 {
						val = math.Min(val, rules.GlobalHitCap)
					}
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
