package combat

import "math"

func finishBranch(raw float64, steps []Step, multiplier float64, critical bool, policy RoundingPolicy) (float64, []Step) {
	out := cloneSteps(steps)
	x := policy.f32(raw)
	if critical {
		before := x
		multiplier = policy.f32(multiplier)
		if binaryIntegerPipeline(policy) {
			// ProcessCriticalHitEffect multiplies the integer effect parameter by a
			// float32 multiplier and stores cvttss2si truncation (VA 0x142107d42).
			x = binaryFactorStep(x, multiplier, policy.UseSinglePrecision)
		} else {
			x = x * multiplier
			if policy.enabledForStep() {
				x = policy.quantize(x)
			} else {
				x = policy.f32(x)
			}
		}
		out = append(out, Step{Name: "critical hit", Factor: multiplier, Before: before, After: x, Note: "critical is last in the direct-damage pipeline"})
	}
	final := policy.finish(x)
	if final != x {
		out = append(out, Step{Name: "final rounding", Before: x, After: final, Note: string(policy.Mode)})
	}
	return final, out
}

func copyAllocations(in []PierceAllocation) []PierceAllocation {
	return append([]PierceAllocation(nil), in...)
}

// ForecastDirect enumerates the finite base-roll distribution and both final
// critical outcomes for every roll. It does not sample continuous random
// damage. Branch probabilities are conditional on the hit not fizzling. The
// normal branch intentionally aggregates both normal outcomes (the critical
// roll failed, or it succeeded but was blocked) because their damage is the
// same; CriticalChance exposes the final joint critical-success probability.
func ForecastDirect(sp Spell, c Caster, t Target, r Rules) Forecast {
	return forecastDirectWithOptions(sp, c, t, r, pipelineOptions{
		ignoreAbsorb: sp.Type == SpellDrain,
	})
}

func forecastDirectWithOptions(sp Spell, c Caster, t Target, r Rules, opts pipelineOptions) Forecast {
	r = r.normalized()
	rolls := BaseRolls(sp.Min, sp.Max)
	acc := EffectiveAccuracyChance(sp, c, r)
	rawDmg := schoolValue(c.DamageBySchool, sp.School, c.Damage)

	type rolled struct {
		raw    float64
		steps  []Step
		ledger PierceLedger
		school School
	}
	base := make([]rolled, len(rolls))
	finalSchool := sp.EffectiveDamageSchool()
	var firstLedger PierceLedger
	var effectiveResist float64
	for i, roll := range rolls {
		d, steps, ledger, fSchool, _, _ := directDamageWithOptions(roll, sp, c, t, r, opts)
		base[i] = rolled{raw: d, steps: steps, ledger: ledger, school: fSchool}
		if i == 0 {
			firstLedger = copyLedger(ledger)
			finalSchool = fSchool
			rawRes := schoolValue(t.ResistBySchool, fSchool, t.Resist)
			resStat := rawRes - ledger.Resist
			effectiveResist = r.ResistCurve.Transform(resStat) * 100
		}
	}

	// Caster critical rating uses the printed card school; target block rating
	// uses the post-prism final damage school.
	c.CriticalBonus += r.globalCriticalBonus(sp.School)
	crit := criticalProbabilityForSchools(c, t, r.Critical, sp.School, finalSchool)
	if sp.NoCrit {
		crit.CriticalRollChance = 0
		crit.SuccessfulChance = 0
		crit.Multiplier = 1
	}
	critSuccess := clamp01(crit.SuccessfulChance)
	rollP := 1.0
	if len(rolls) > 0 {
		rollP = 1 / float64(len(rolls))
	}
	normalP := (1 - critSuccess) * rollP
	critP := critSuccess * rollP

	out := Forecast{
		Rolls:              rolls,
		Accuracy:           acc * 100,
		AccuracyChance:     acc,
		CriticalChance:     critSuccess,
		CriticalRollChance: crit.CriticalRollChance,
		BlockChance:        crit.BlockChance,
		CriticalMultiplier: crit.Multiplier,
		EffectiveDamage:    r.DamageCurve.Transform(rawDmg) * 100,
		EffectiveResist:    effectiveResist,
		FinalSchool:        finalSchool,
		Pierce:             firstLedger,
		SpellType:          SpellDirectDamage,
		EvidenceTier:       TierUnvalidated,
		Confidence:         "documented plus client-resolver approximation; ordering, stat curves, pierce, and critical structure validated, exact rounding and PvP/accuracy parameters uncertain",
		Notes: []string{
			"outgoing percent gear precedes flat damage; incoming flat resist precedes percent resist",
			"caster charms and prism blades are oldest-first; target wards/prisms/absorbs are newest-first",
			"prisms alter school only for subsequently checked effects; card school governs gear damage/flat/pierce/accuracy/crit",
			"pierce consumes positive target aura, shields, then positive raw resist; absorbs and flat resist are unpierceable",
		},
	}
	if sp.NoCrit {
		out.Notes = append(out.Notes, "kDamageNoCrit: critical roll disabled for this spell")
	}
	if sp.Type == SpellDrain {
		out.Notes = append(out.Notes, "drains ignore damage absorb shields")
	}

	branchCount := len(rolls) * 2
	out.Branches = make([]Branch, 0, branchCount)
	normalMin, normalMax := math.Inf(1), math.Inf(-1)
	critMin, critMax := math.Inf(1), math.Inf(-1)

	critTarget := t
	if opts.critTarget != nil {
		critTarget = *opts.critTarget
	}
	appendBranch := func(rb rolled, critical bool, p float64, roll float64) {
		if critical && opts.dotRounds > 0 {
			critOpts := opts
			critOpts.dotCrit = crit.Multiplier
			var effects []Effect
			var absorb float64
			rb.raw, rb.steps, rb.ledger, rb.school, effects, absorb = directDamageWithOptions(roll, sp, c, critTarget, r, critOpts)
			if opts.critTarget != nil && roll == rolls[0] {
				opts.critTarget.Effects, opts.critTarget.Absorb = effects, absorb
			}
		}
		d, branchSteps := finishBranch(rb.raw, rb.steps, crit.Multiplier, critical && opts.dotRounds == 0, r.Rounding)
		if r.GlobalHitCap > 0 && d > r.GlobalHitCap {
			branchSteps = append(branchSteps, Step{Name: "battlefield damage cap", Before: d, After: r.GlobalHitCap})
			d = r.GlobalHitCap
		}
		ko := d > 0 && t.HP > 0 && d >= t.HP
		out.Branches = append(out.Branches, Branch{
			Roll: roll, Damage: d, Critical: critical,
			Probability: p, KO: ko, Steps: branchSteps,
			Pierce: copyLedger(rb.ledger), FinalSchool: rb.school,
		})
		unconditional := acc * p
		out.ExpectedDamage += unconditional * d
		if ko {
			out.KillProbability += unconditional
			out.KillOnHitProbability += p
		}
		if critical {
			if d < critMin {
				critMin = d
			}
			if d > critMax {
				critMax = d
			}
		} else {
			if d < normalMin {
				normalMin = d
			}
			if d > normalMax {
				normalMax = d
			}
		}
	}

	// Preserve the original API ordering: for each roll, emit the normal branch
	// immediately followed by its critical branch. Every branch receives deep
	// copies of the deterministic calculation and pierce ledgers.
	for i, rb := range base {
		appendBranch(rb, false, normalP, rolls[i])
		appendBranch(rb, true, critP, rolls[i])
	}

	if len(rolls) == 0 {
		normalMin, normalMax, critMin, critMax = 0, 0, 0, 0
	}
	out.NormalMin = normalMin
	out.NormalMax = normalMax
	out.CritMin = critMin
	out.CritMax = critMax
	return out
}
