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

func diffConsumedWards(before, after []Effect) []string {
	if len(before) == len(after) {
		return nil
	}
	counts := map[string]int{}
	for _, e := range before {
		if e.Kind == Ward || e.Kind == Prism || e.Kind == Absorb {
			counts[effectName(e, string(e.Kind))]++
		}
	}
	for _, e := range after {
		if e.Kind == Ward || e.Kind == Prism || e.Kind == Absorb {
			counts[effectName(e, string(e.Kind))]--
		}
	}
	var out []string
	for _, e := range before {
		if e.Kind != Ward && e.Kind != Prism && e.Kind != Absorb {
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

func buildPulseSchedule(spec *OverTimeSpec) (mins, maxs []float64, notes []string, err error) {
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

// ForecastOverTime evaluates a DoT or HoT spell across its initial hit (if any)
// and each periodic tick. Caster charms persist across all pulses; target
// wards, prisms, and absorbs are consumed per pulse.
func ForecastOverTime(sp Spell, c Caster, t Target, r Rules) (OverTimeForecast, error) {
	r = r.normalized()
	spec := sp.OverTime
	isHeal := sp.Type == SpellHealOverTime || (spec != nil && spec.IsHeal)
	mins, maxs, schedNotes, err := buildPulseSchedule(spec)
	if err != nil {
		if isHeal {
			if u, ok := err.(*UnsupportedSpellTypeError); ok {
				u.Type = SpellHealOverTime
			}
		}
		return OverTimeForecast{}, err
	}

	acc := AccuracyChance(sp.Accuracy, schoolValue(c.AccuracyBySchool, sp.School, c.Accuracy))
	if isHeal && sp.Accuracy == 0 {
		acc = 1
	}

	out := OverTimeForecast{
		IsHeal:       isHeal,
		EvidenceTier: TierUnvalidated,
		Confidence:   "per-tick ward consumption + persistent charms; binary verification of ProcessDamage @ 0x142128b80 (kDamageOverTime=76) pending",
		Notes: append([]string{
			"caster charms persist across all pulses; target wards/prisms/absorbs consume per pulse",
			"pending binary verification: ProcessDamage @ 0x142128b80 (kDamageOverTime=76)",
		}, schedNotes...),
	}
	if spec.HasInitial {
		out.Notes = append(out.Notes, "initial hit executes before periodic pulses and consumes eligible target wards first")
	}

	curTarget := t
	curTarget.Effects = append([]Effect(nil), t.Effects...)
	var dist map[float64]float64
	var cumNormMin, cumNormMax, cumCritMin, cumCritMax, cumExp float64

	evalPulse := func(round int, isInitial bool, pMin, pMax float64) TickForecast {
		pulseSpell := sp
		pulseSpell.Min = pMin
		pulseSpell.Max = pMax
		pulseSpell.OverTime = nil
		// Enchant flat damage applies only to the initial hit when present,
		// otherwise split across ticks? Keep simple and transparent: apply to
		// initial hit or first tick only if no initial hit exists.
		if !isInitial && (spec.HasInitial || round > 1) {
			pulseSpell.Enchant = 0
		}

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
			_, _, remEffects := healWithConsumption(pMin, pulseSpell, c, curTarget, r, outgoing, incoming, pulseSpell.Enchant)
			hf := ForecastHeal(pulseSpell, c, curTarget, r)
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
			// Compute consumption using the first roll (deterministic for which
			// wards/prisms match, and representative for absorb pool).
			rolls := BaseRolls(pMin, pMax)
			firstRoll := pMin
			if len(rolls) > 0 {
				firstRoll = rolls[0]
			}
			_, _, _, _, remEffects, remAbsorb := directDamageWithConsumption(firstRoll, pulseSpell, c, curTarget, r)
			pf := ForecastDirect(pulseSpell, c, curTarget, r)
			tf.ConsumedWards = diffConsumedWards(curTarget.Effects, remEffects)
			curTarget.Effects = remEffects
			curTarget.Absorb = remAbsorb
			tf.Forecast = pf

			outcomes := make([]pulseOutcome, 0, len(pf.Branches))
			for _, b := range pf.Branches {
				outcomes = append(outcomes, pulseOutcome{val: b.Damage, prob: b.Probability})
			}
			dist = convolveDistribution(dist, outcomes, 2048)

			cumNormMin += pf.NormalMin
			cumNormMax += pf.NormalMax
			cumCritMin += pf.CritMin
			cumCritMax += pf.CritMax
			var condExp float64
			for _, b := range pf.Branches {
				condExp += b.Probability * b.Damage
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
		initTick := evalPulse(0, true, initMin, initMax)
		out.Initial = &initTick
	}
	for i := range mins {
		tf := evalPulse(i+1, false, mins[i], maxs[i])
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
