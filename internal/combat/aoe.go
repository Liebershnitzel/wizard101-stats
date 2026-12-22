package combat

import (
	"fmt"
	"math"
)

// AOETargetForecast is one target's forecast inside an AoE cast.
type AOETargetForecast struct {
	TargetIndex int      `json:"target_index"`
	TargetID    string   `json:"target_id,omitempty"`
	Forecast    Forecast `json:"forecast"`
	Err         string   `json:"err,omitempty"`
}

// AOEForecast aggregates per-target forecasts for an AoE spell, reporting both
// independent-roll and shared-base-roll all-KO probabilities.
type AOEForecast struct {
	Spell                       Spell               `json:"spell"`
	AccuracyChance              float64             `json:"accuracy_chance"`
	Targets                     []AOETargetForecast `json:"targets"`
	TotalExpectedDamage         float64             `json:"total_expected_damage"`
	TotalExpectedHeal           float64             `json:"total_expected_heal,omitempty"`
	TotalHealNormalMin          float64             `json:"total_heal_normal_min,omitempty"`
	TotalHealNormalMax          float64             `json:"total_heal_normal_max,omitempty"`
	TotalHealCritMin            float64             `json:"total_heal_crit_min,omitempty"`
	TotalHealCritMax            float64             `json:"total_heal_crit_max,omitempty"`
	AllKOProbabilityIndependent float64             `json:"all_ko_probability_independent"`
	AllKOProbabilitySharedRoll  float64             `json:"all_ko_probability_shared_roll"`
	Notes                       []string            `json:"notes,omitempty"`
}

// ForecastAOE evaluates sp against every target in targets. Caster charms and
// outgoing stats are shared; target wards, resist, flat resist, and block are
// evaluated independently per target.
func ForecastAOE(sp Spell, c Caster, targets []Target, r Rules) (AOEForecast, error) {
	return ForecastAOEWithIDs(sp, c, targets, nil, r)
}

// ForecastAOEWithIDs is like ForecastAOE but attaches caller-provided target IDs.
func ForecastAOEWithIDs(sp Spell, c Caster, targets []Target, ids []string, r Rules) (AOEForecast, error) {
	r = r.normalized()
	adj := sp
	splitNote := ""
	if n := len(targets); n > 1 {
		switch sp.TargetSplitMode {
		case SplitDivide:
			nf := float64(n)
			adj.Min = math.Trunc(sp.Min / nf)
			adj.Max = math.Trunc(sp.Max / nf)
			adj.Enchant = math.Trunc(sp.Enchant / nf)
			splitNote = fmt.Sprintf("SplitDivide: base damage and enchant divided across %d targets", n)
		case SplitSelectTarget:
			mult := math.Pow(0.75, float64(n-1))
			if len(sp.SelectTargetValues) >= n && sp.SelectTargetValues[n-1] > 0 {
				mult = sp.SelectTargetValues[n-1]
			}
			adj.Min = math.Trunc(sp.Min * mult)
			adj.Max = math.Trunc(sp.Max * mult)
			adj.Enchant = math.Trunc(sp.Enchant * mult)
			splitNote = fmt.Sprintf("SplitSelectTarget: base damage and enchant scaled by %.4g× for %d targets", mult, n)
		}
	}

	var acc float64
	if (adj.Type == SpellHealing || adj.Type == SpellHealOverTime) && adj.Accuracy == 0 {
		acc = effectiveAccuracyWithBase(adj, c, r, 100)
	} else {
		acc = EffectiveAccuracyChance(adj, c, r)
	}
	out := AOEForecast{
		Spell:          adj,
		AccuracyChance: acc,
		Targets:        make([]AOETargetForecast, 0, len(targets)),
		Notes: []string{
			"post-2020 AoE mechanics: critical and block roll independently per target; AoE drains sum healing across all hit targets",
			"both independent-roll and shared-base-roll all-KO probabilities are reported",
		},
	}
	if splitNote != "" {
		out.Notes = append(out.Notes, splitNote)
	}
	if len(targets) == 0 {
		return out, nil
	}

	allKOIndep := 1.0
	allDirect := true
	for i, tg := range targets {
		tf := AOETargetForecast{TargetIndex: i}
		if i < len(ids) {
			tf.TargetID = ids[i]
		}
		f, err := ForecastSpell(adj, c, tg, r)
		if err != nil {
			tf.Err = err.Error()
			allKOIndep = 0
			allDirect = false
		} else {
			tf.Forecast = f
			out.TotalExpectedDamage += f.ExpectedDamage
			if f.SpellType == SpellDrain && f.Drain != nil {
				out.TotalExpectedHeal += f.Drain.ExpectedHeal
				out.TotalHealNormalMin += f.Drain.HealNormalMin
				out.TotalHealNormalMax += f.Drain.HealNormalMax
				out.TotalHealCritMin += f.Drain.HealCritMin
				out.TotalHealCritMax += f.Drain.HealCritMax
			}
			allKOIndep *= f.KillOnHitProbability
			if f.SpellType != SpellDirectDamage && f.SpellType != SpellPerPip && f.SpellType != SpellDrain {
				allDirect = false
			}
			if len(f.Rolls) == 0 || len(f.Branches) == 0 {
				allDirect = false
			}
		}
		out.Targets = append(out.Targets, tf)
	}
	out.AllKOProbabilityIndependent = acc * allKOIndep

	if allDirect {
		rolls := out.Targets[0].Forecast.Rolls
		sharedSum := 0.0
		for _, roll := range rolls {
			prod := 1.0
			for _, tf := range out.Targets {
				var koProb, rollProb float64
				for _, b := range tf.Forecast.Branches {
					if b.Roll == roll {
						rollProb += b.Probability
						if b.KO {
							koProb += b.Probability
						}
					}
				}
				if rollProb > 0 {
					prod *= koProb / rollProb
				} else {
					prod = 0
				}
			}
			sharedSum += prod
		}
		if len(rolls) > 0 {
			out.AllKOProbabilitySharedRoll = acc * (sharedSum / float64(len(rolls)))
		}
	}
	return out, nil
}
