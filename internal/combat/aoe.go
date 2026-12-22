package combat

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
	acc := AccuracyChance(sp.Accuracy, schoolValue(c.AccuracyBySchool, sp.School, c.Accuracy))
	out := AOEForecast{
		Spell:          sp,
		AccuracyChance: acc,
		Targets:        make([]AOETargetForecast, 0, len(targets)),
		Notes: []string{
			"both independent-roll and shared-base-roll all-KO probabilities are reported pending live validation of AoE roll sharing",
		},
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
		f, err := ForecastSpell(sp, c, tg, r)
		if err != nil {
			tf.Err = err.Error()
			allKOIndep = 0
			allDirect = false
		} else {
			tf.Forecast = f
			out.TotalExpectedDamage += f.ExpectedDamage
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
