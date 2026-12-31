package combat

import (
	"fmt"
	"math"
)

// TickForecast records one initial hit or periodic pulse of a DoT/HoT spell.
type TickForecast struct {
	Round                 int           `json:"round"`
	IsInitial             bool          `json:"is_initial,omitempty"`
	Forecast              Forecast      `json:"forecast"`
	Heal                  *HealForecast `json:"heal,omitempty"`
	ConsumedWards         []string      `json:"consumed_wards,omitempty"`
	CritConsumedWards     []string      `json:"crit_consumed_wards,omitempty"`
	CumulativeNormalMin   float64       `json:"cumulative_normal_min"`
	CumulativeNormalMax   float64       `json:"cumulative_normal_max"`
	CumulativeCritMin     float64       `json:"cumulative_crit_min"`
	CumulativeCritMax     float64       `json:"cumulative_crit_max"`
	CumulativeExpected    float64       `json:"cumulative_expected"`
	CumulativeKOProb      float64       `json:"cumulative_ko_prob"`
	CumulativeKOOnHitProb float64       `json:"cumulative_ko_on_hit_prob"`
}

// OverTimeForecast models a full DoT or HoT pulse schedule with per-tick ward
// consumption and cumulative KO probability via discrete distribution convolution.
type OverTimeForecast struct {
	Initial              *TickForecast  `json:"initial,omitempty"`
	Ticks                []TickForecast `json:"ticks"`
	IsHeal               bool           `json:"is_heal,omitempty"`
	NormalMin            float64        `json:"normal_min"`
	NormalMax            float64        `json:"normal_max"`
	CritMin              float64        `json:"crit_min"`
	CritMax              float64        `json:"crit_max"`
	ExpectedTotal        float64        `json:"expected_total"`
	KillProbability      float64        `json:"kill_probability"`
	KillOnHitProbability float64        `json:"kill_on_hit_probability"`
	Confidence           string         `json:"confidence"`
	EvidenceTier         EvidenceTier   `json:"evidence_tier"`
	Notes                []string       `json:"notes,omitempty"`
}

type pulseOutcome struct {
	val  float64
	prob float64
}

// convolveDistribution combines an existing discrete damage PMF with a new
// pulse's conditional PMF. It caps state count at maxStates using integer-unit
// rounding/binning only if the state space ever exceeds maxStates.
func convolveDistribution(dist map[float64]float64, pulse []pulseOutcome, maxStates int) map[float64]float64 {
	if len(dist) == 0 {
		out := make(map[float64]float64, len(pulse))
		for _, p := range pulse {
			out[p.val] += p.prob
		}
		return out
	}
	next := make(map[float64]float64, len(dist)*len(pulse))
	for baseVal, baseProb := range dist {
		for _, p := range pulse {
			next[baseVal+p.val] += baseProb * p.prob
		}
	}
	if maxStates > 0 && len(next) > maxStates {
		binned := make(map[float64]float64, maxStates)
		for v, p := range next {
			binned[math.Round(v)] += p
		}
		return binned
	}
	return next
}

func distKOProb(dist map[float64]float64, hp float64) float64 {
	if hp <= 0 {
		return 0
	}
	var sum float64
	for v, p := range dist {
		if v > 0 && v >= hp {
			sum += p
		}
	}
	return clamp01(sum)
}

func isConsumableTargetEffect(kind EffectKind) bool {
	return kind == Ward || kind == Prism || kind == Absorb || kind == HealWard || kind == HealAbsorb
}

func diffConsumedWards(before, after []Effect) []string {
	if len(before) == len(after) {
		return nil
	}
	counts := map[string]int{}
	for _, e := range before {
		if isConsumableTargetEffect(e.Kind) {
			counts[effectName(e, string(e.Kind))]++
		}
	}
	for _, e := range after {
		if isConsumableTargetEffect(e.Kind) {
			counts[effectName(e, string(e.Kind))]--
		}
	}
	var out []string
	for _, e := range before {
		if !isConsumableTargetEffect(e.Kind) {
			continue
		}
		name := effectName(e, string(e.Kind))
		if counts[name] > 0 {
			out = append(out, name)
			counts[name]--
		}
	}
	return out
}

func buildPulseSchedule(spec *OverTimeSpec, isHeal bool) (mins, maxs []float64, notes []string, err error) {
	if spec == nil {
		return nil, nil, nil, &UnsupportedSpellTypeError{Type: SpellDamageOverTime, Reason: "missing over-time specification"}
	}
	if len(spec.PulseMax) > 0 {
		if len(spec.PulseMin) > 0 && len(spec.PulseMin) != len(spec.PulseMax) {
			return nil, nil, nil, &UnsupportedSpellTypeError{Type: SpellDamageOverTime, Reason: "pulse_min and pulse_max lengths differ"}
		}
		mins = make([]float64, len(spec.PulseMax))
		maxs = make([]float64, len(spec.PulseMax))
		for i := range spec.PulseMax {
			if len(spec.PulseMin) > 0 {
				mins[i] = spec.PulseMin[i]
			} else {
				mins[i] = spec.PulseMax[i]
			}
			maxs[i] = spec.PulseMax[i]
		}
		return mins, maxs, notes, nil
	}
	if spec.NumRounds <= 0 || spec.TotalMax <= 0 {
		return nil, nil, nil, &UnsupportedSpellTypeError{Type: SpellDamageOverTime, Reason: "over-time spec requires pulse_max or positive total_max and num_rounds"}
	}
	tMin := spec.TotalMin
	if tMin <= 0 {
		tMin = spec.TotalMax
	}
	if !isHeal {
		// Keep the entire DoT together through outgoing modifiers. The
		// damage pipeline divides the hanging amount before each tick.
		for i := 0; i < spec.NumRounds; i++ {
			mins = append(mins, tMin)
			maxs = append(maxs, spec.TotalMax)
		}
		return mins, maxs, notes, nil
	}
	baseMin := math.Trunc(tMin / float64(spec.NumRounds))
	baseMax := math.Trunc(spec.TotalMax / float64(spec.NumRounds))
	remMin := tMin - baseMin*float64(spec.NumRounds)
	remMax := spec.TotalMax - baseMax*float64(spec.NumRounds)
	mins = make([]float64, spec.NumRounds)
	maxs = make([]float64, spec.NumRounds)
	for i := 0; i < spec.NumRounds; i++ {
		mins[i] = baseMin
		maxs[i] = baseMax
	}
	if remMin != 0 || remMax != 0 {
		// Distribute integer remainder onto the final pulse and note it transparently.
		mins[spec.NumRounds-1] += remMin
		maxs[spec.NumRounds-1] += remMax
		notes = append(notes, fmt.Sprintf("total over-time split evenly across %d rounds; remainder (%.4g/%.4g) placed on final pulse", spec.NumRounds, remMin, remMax))
	}
	return mins, maxs, notes, nil
}

func distributeOverTimeEnchant(total float64, numTicks int, hasInitial, aggregateDOT bool) (initEnch float64, tickEnch []float64, note string) {
	tickEnch = make([]float64, numTicks)
	if total == 0 {
		return 0, tickEnch, ""
	}
	dotTotal := total
	if hasInitial {
		initEnch = math.Trunc(total / 2)
		dotTotal = total - initEnch
	}
	if aggregateDOT {
		for i := range tickEnch {
			tickEnch[i] = dotTotal
		}
		return initEnch, tickEnch, fmt.Sprintf("enchant adds %.4g to the initial hit and %.4g to the full DoT", initEnch, dotTotal)
	}
	if numTicks > 0 {
		base := math.Trunc(dotTotal / float64(numTicks))
		rem := dotTotal - base*float64(numTicks)
		for i := 0; i < numTicks; i++ {
			tickEnch[i] = base
		}
		tickEnch[numTicks-1] += rem
	}
	if hasInitial {
		return initEnch, tickEnch, fmt.Sprintf("hybrid DoT/HoT enchant %.4g split 50/50: %.4g on initial hit, %.4g across %d tick(s)", total, initEnch, dotTotal, numTicks)
	}
	return 0, tickEnch, fmt.Sprintf("pure DoT/HoT enchant %.4g split evenly across %d tick(s) (remainder on final tick)", total, numTicks)
}

func combineBimodalDist(normalDist, critDist map[float64]float64, pCrit float64) map[float64]float64 {
	pCrit = clamp01(pCrit)
	pNorm := 1 - pCrit
	out := make(map[float64]float64, len(normalDist)+len(critDist))
	if pNorm > 0 {
		for v, p := range normalDist {
			out[v] += pNorm * p
		}
	}
	if pCrit > 0 {
		for v, p := range critDist {
			out[v] += pCrit * p
		}
	}
	return out
}

// ForecastOverTime evaluates a DoT or HoT spell across its initial hit (if any)
// and each periodic tick. Caster charms persist across all pulses; target
// wards, prisms, and absorbs are consumed per pulse; critical and block roll
// once per target at cast time unless spec.IndependentCrit is set.
func ForecastOverTime(sp Spell, c Caster, t Target, r Rules) (OverTimeForecast, error) {
	r = r.normalized()
	spec := sp.OverTime
	isHeal := sp.Type == SpellHealOverTime || (spec != nil && spec.IsHeal)
	mins, maxs, schedNotes, err := buildPulseSchedule(spec, isHeal)
	if err != nil {
		if isHeal {
			if u, ok := err.(*UnsupportedSpellTypeError); ok {
				u.Type = SpellHealOverTime
			}
		}
		return OverTimeForecast{}, err
	}

	var acc float64
	if isHeal {
		baseAcc := sp.Accuracy
		if baseAcc == 0 {
			baseAcc = 100
		}
		acc = effectiveAccuracyWithBase(sp, c, r, baseAcc)
	} else {
		acc = EffectiveAccuracyChance(sp, c, r)
	}

	sharedCrit := !spec.IndependentCrit
	aggregateDOT := !isHeal && len(spec.PulseMax) == 0
	initEnch, tickEnch, enchNote := distributeOverTimeEnchant(sp.Enchant, len(mins), spec.HasInitial, aggregateDOT)

	out := OverTimeForecast{
		IsHeal:       isHeal,
		EvidenceTier: TierUnvalidated,
		Confidence:   "per-tick target defenses using current effects",
		Notes: append([]string{
			"caster charms persist across all pulses; target wards/prisms/absorbs consume per pulse",
		}, schedNotes...),
	}
	if aggregateDOT {
		out.Notes = append(out.Notes, "apply damage bonuses and critical to the full DoT, then divide into equal whole-number ticks before defenses")
	}
	if sharedCrit {
		out.Notes = append(out.Notes, "critical and block roll once per target at cast time (shared across all pulses)")
	} else {
		out.Notes = append(out.Notes, "IndependentCrit=true: each pulse rolls critical/block independently")
	}
	if enchNote != "" {
		out.Notes = append(out.Notes, enchNote)
	}
	if spec.HasInitial {
		out.Notes = append(out.Notes, "initial hit executes before periodic pulses and consumes eligible target wards first")
	}

	curTarget := t
	curTarget.Effects = append([]Effect(nil), t.Effects...)
	critTarget := t
	var dist map[float64]float64
	var distNormal map[float64]float64
	var distCrit map[float64]float64
	var sharedCritProb float64
	sharedCritCaptured := false
	var cumNormMin, cumNormMax, cumCritMin, cumCritMax, cumExp float64

	evalPulse := func(round int, isInitial bool, pMin, pMax, pEnch float64) TickForecast {
		pulseSpell := sp
		pulseSpell.Min = pMin
		pulseSpell.Max = pMax
		pulseSpell.Enchant = pEnch
		pulseSpell.OverTime = nil
		isOTTick := !isInitial

		var tf TickForecast
		tf.Round = round
		tf.IsInitial = isInitial

		if isHeal {
			pulseSpell.Type = SpellHealing
			pulseSpell.Healing = nil
			outgoing := c.HealOut
			incoming := curTarget.HealIn
			if sp.Healing != nil {
				if sp.Healing.Outgoing != 0 {
					outgoing = sp.Healing.Outgoing
				}
				if sp.Healing.Incoming != 0 {
					incoming = sp.Healing.Incoming
				}
			}
			_, _, remEffects := healWithConsumptionOptions(pMin, pulseSpell, c, curTarget, r, outgoing, incoming, pulseSpell.Enchant, isOTTick)
			hf := forecastHealWithOptions(pulseSpell, c, curTarget, r, isOTTick)
			tf.ConsumedWards = diffConsumedWards(curTarget.Effects, remEffects)
			curTarget.Effects = remEffects
			tf.Heal = &hf
			tf.Forecast = Forecast{
				Rolls:              hf.Rolls,
				NormalMin:          hf.NormalMin,
				NormalMax:          hf.NormalMax,
				CritMin:            hf.CritMin,
				CritMax:            hf.CritMax,
				Accuracy:           hf.Accuracy,
				AccuracyChance:     hf.AccuracyChance,
				CriticalChance:     hf.CriticalChance,
				CriticalMultiplier: hf.CriticalMultiplier,
				ExpectedDamage:     hf.ExpectedHeal,
				SpellType:          SpellHealOverTime,
				EvidenceTier:       TierUnvalidated,
			}
			cumNormMin += hf.NormalMin
			cumNormMax += hf.NormalMax
			cumCritMin += hf.CritMin
			cumCritMax += hf.CritMax
			cumExp += hf.ExpectedHeal
		} else {
			pulseSpell.Type = SpellDirectDamage
			opts := pipelineOptions{isOverTimeTick: isOTTick}
			if isOTTick && aggregateDOT {
				opts.dotRounds = spec.NumRounds
				if sharedCrit {
					// Critical ticks can exhaust an absorb before normal ticks do.
					opts.critTarget = &critTarget
				}
			}
			// Compute consumption using the first roll (deterministic for which
			// wards/prisms match, and representative for absorb pool).
			rolls := BaseRolls(pMin, pMax)
			firstRoll := pMin
			if len(rolls) > 0 {
				firstRoll = rolls[0]
			}
			_, _, _, _, remEffects, remAbsorb := directDamageWithOptions(firstRoll, pulseSpell, c, curTarget, r, opts)
			critEffects := critTarget.Effects
			pf := forecastDirectWithOptions(pulseSpell, c, curTarget, r, opts)
			tf.ConsumedWards = diffConsumedWards(curTarget.Effects, remEffects)
			tf.CritConsumedWards = tf.ConsumedWards
			if opts.critTarget != nil {
				tf.CritConsumedWards = diffConsumedWards(critEffects, critTarget.Effects)
			}
			curTarget.Effects = remEffects
			curTarget.Absorb = remAbsorb
			if isInitial {
				critTarget = curTarget
			}
			tf.Forecast = pf

			if sharedCrit {
				if !sharedCritCaptured {
					sharedCritProb = clamp01(pf.CriticalChance)
					sharedCritCaptured = true
				}
				rollP := 1.0
				if len(pf.Rolls) > 0 {
					rollP = 1.0 / float64(len(pf.Rolls))
				}
				normalOutcomes := make([]pulseOutcome, 0, len(pf.Rolls))
				critOutcomes := make([]pulseOutcome, 0, len(pf.Rolls))
				for _, b := range pf.Branches {
					if b.Critical {
						critOutcomes = append(critOutcomes, pulseOutcome{val: b.Damage, prob: rollP})
					} else {
						normalOutcomes = append(normalOutcomes, pulseOutcome{val: b.Damage, prob: rollP})
					}
				}
				distNormal = convolveDistribution(distNormal, normalOutcomes, 2048)
				distCrit = convolveDistribution(distCrit, critOutcomes, 2048)
				dist = combineBimodalDist(distNormal, distCrit, sharedCritProb)
			} else {
				outcomes := make([]pulseOutcome, 0, len(pf.Branches))
				for _, b := range pf.Branches {
					outcomes = append(outcomes, pulseOutcome{val: b.Damage, prob: b.Probability})
				}
				dist = convolveDistribution(dist, outcomes, 2048)
			}

			cumNormMin += pf.NormalMin
			cumNormMax += pf.NormalMax
			cumCritMin += pf.CritMin
			cumCritMax += pf.CritMax
			var condExp float64
			if sharedCrit {
				rollP := 1.0
				if len(pf.Rolls) > 0 {
					rollP = 1.0 / float64(len(pf.Rolls))
				}
				for _, b := range pf.Branches {
					if b.Critical {
						condExp += sharedCritProb * rollP * b.Damage
					} else {
						condExp += (1 - sharedCritProb) * rollP * b.Damage
					}
				}
			} else {
				for _, b := range pf.Branches {
					condExp += b.Probability * b.Damage
				}
			}
			cumExp += acc * condExp
		}

		tf.CumulativeNormalMin = cumNormMin
		tf.CumulativeNormalMax = cumNormMax
		tf.CumulativeCritMin = cumCritMin
		tf.CumulativeCritMax = cumCritMax
		tf.CumulativeExpected = cumExp
		if !isHeal {
			koOnHit := distKOProb(dist, t.HP)
			tf.CumulativeKOOnHitProb = koOnHit
			tf.CumulativeKOProb = acc * koOnHit
		}
		return tf
	}

	if spec.HasInitial {
		initMin := spec.InitialMin
		initMax := spec.InitialMax
		if initMin == 0 && initMax == 0 {
			initMin, initMax = sp.Min, sp.Max
		}
		initTick := evalPulse(0, true, initMin, initMax, initEnch)
		out.Initial = &initTick
	}
	for i := range mins {
		tf := evalPulse(i+1, false, mins[i], maxs[i], tickEnch[i])
		out.Ticks = append(out.Ticks, tf)
	}
	out.NormalMin = cumNormMin
	out.NormalMax = cumNormMax
	out.CritMin = cumCritMin
	out.CritMax = cumCritMax
	out.ExpectedTotal = cumExp
	if !isHeal {
		out.KillOnHitProbability = distKOProb(dist, t.HP)
		out.KillProbability = acc * out.KillOnHitProbability
	}
	return out, nil
}
