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
	r = r.normalized()
	rolls := BaseRolls(sp.Min, sp.Max)
	casterAcc := schoolValue(c.AccuracyBySchool, sp.School, c.Accuracy)
	acc := AccuracyChance(sp.Accuracy, casterAcc)
	crit := criticalProbabilityForSchool(c, t, r.Critical, sp.School)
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
	rawDmg := schoolValue(c.DamageBySchool, sp.School, c.Damage)

	out := Forecast{
		Rolls:              rolls,
		Accuracy:           acc * 100,
		AccuracyChance:     acc,
		CriticalChance:     critSuccess,
		CriticalRollChance: crit.CriticalRollChance,
		BlockChance:        crit.BlockChance,
		CriticalMultiplier: crit.Multiplier,
		EffectiveDamage:    r.DamageCurve.Transform(rawDmg) * 100,
		SpellType:          SpellDirectDamage,
		EvidenceTier:       TierUnvalidated,
		Confidence:         "documented plus client-resolver approximation; ordering, stat curves, pierce, and critical structure validated, exact rounding and PvP/accuracy parameters uncertain",
		Notes: []string{
			"outgoing percent gear precedes flat damage; incoming flat resist precedes percent resist",
			"caster charms are oldest-first; target wards/prisms are newest-first",
			"prisms alter school only for subsequently checked target-side effects",
			"pierce consumes positive target aura, shields, then positive raw resist; excess pierce does not boost damage",
		},
	}
	if sp.NoCrit {
		out.Notes = append(out.Notes, "kDamageNoCrit: critical roll disabled for this spell")
	}

	type rolled struct {
		raw    float64
		steps  []Step
		ledger PierceLedger
		school School
	}
	base := make([]rolled, len(rolls))
	for i, roll := range rolls {
		d, steps, ledger, finalSchool := directDamage(roll, sp, c, t, r)
		base[i] = rolled{raw: d, steps: steps, ledger: ledger, school: finalSchool}
		if i == 0 {
			out.Pierce = copyLedger(ledger)
			out.FinalSchool = finalSchool
			rawRes := schoolValue(t.ResistBySchool, finalSchool, t.Resist)
			resStat := rawRes - ledger.Resist
			out.EffectiveResist = r.ResistCurve.Transform(resStat) * 100
		}
	}

	branchCount := len(rolls) * 2
	out.Branches = make([]Branch, 0, branchCount)
	normalMin, normalMax := math.Inf(1), math.Inf(-1)
	critMin, critMax := math.Inf(1), math.Inf(-1)

	appendBranch := func(rb rolled, critical bool, p float64, roll float64) {
		d, branchSteps := finishBranch(rb.raw, rb.steps, crit.Multiplier, critical, r.Rounding)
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
