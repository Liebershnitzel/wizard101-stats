package combat

// SubHitSpec describes one sub-hit in a multi-hit or multi-school spell
// (such as Minotaur or Hydra).
type SubHitSpec struct {
	Name   string  `json:"name,omitempty"`
	School School  `json:"school"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	NoCrit bool    `json:"no_crit,omitempty"`
}

// MultiHitSpec configures a sequence of sub-hits evaluated in order.
type MultiHitSpec struct {
	Hits []SubHitSpec `json:"hits"`
}

// SubHitForecast captures one sub-hit's forecast and the wards it consumed.
type SubHitForecast struct {
	Index         int      `json:"index"`
	Name          string   `json:"name,omitempty"`
	School        School   `json:"school"`
	Forecast      Forecast `json:"forecast"`
	ConsumedWards []string `json:"consumed_wards,omitempty"`
}

// MultiHitForecast aggregates sequential sub-hits with per-hit ward/prism/absorb
// consumption and exact discrete total KO probability.
type MultiHitForecast struct {
	SubHits              []SubHitForecast `json:"sub_hits"`
	NormalMin            float64          `json:"normal_min"`
	NormalMax            float64          `json:"normal_max"`
	CritMin              float64          `json:"crit_min"`
	CritMax              float64          `json:"crit_max"`
	ExpectedDamage       float64          `json:"expected_damage"`
	KillProbability      float64          `json:"kill_probability"`
	KillOnHitProbability float64          `json:"kill_on_hit_probability"`
	Confidence           string           `json:"confidence"`
	EvidenceTier         EvidenceTier     `json:"evidence_tier"`
	Notes                []string         `json:"notes,omitempty"`
}

// ForecastMultiHit evaluates each sub-hit sequentially against remaining target
// wards, prisms, and absorbs while caster charms persist across all sub-hits.
func ForecastMultiHit(sp Spell, c Caster, t Target, r Rules) (MultiHitForecast, error) {
	if sp.MultiHit == nil || len(sp.MultiHit.Hits) == 0 {
		return MultiHitForecast{}, &UnsupportedSpellTypeError{Type: SpellMultiHit, Reason: "multi-hit spec requires at least one sub-hit"}
	}
	r = r.normalized()
	acc := AccuracyChance(sp.Accuracy, schoolValue(c.AccuracyBySchool, sp.School, c.Accuracy))

	curTarget := t
	curTarget.Effects = append([]Effect(nil), t.Effects...)
	var dist map[float64]float64

	out := MultiHitForecast{
		SubHits:      make([]SubHitForecast, 0, len(sp.MultiHit.Hits)),
		EvidenceTier: TierUnvalidated,
		Confidence:   "sequential sub-hit evaluation with per-hit ward/prism/absorb consumption; exact enchant split across hits remains unvalidated",
		Notes: []string{
			"each sub-hit matches caster charms for its own school and consumes eligible target wards/prisms/absorbs sequentially",
		},
	}

	var normMin, normMax, critMin, critMax, expCond float64
	for i, hit := range sp.MultiHit.Hits {
		school := hit.School
		if school == "" {
			school = sp.School
		}
		enchant := 0.0
		if i == 0 && sp.Enchant != 0 {
			enchant = sp.Enchant
			out.Notes = append(out.Notes, "spell enchant applied to first sub-hit (multi-hit enchant split unvalidated)")
		}
		subSpell := Spell{
			Name:     hit.Name,
			School:   school,
			Min:      hit.Min,
			Max:      hit.Max,
			Accuracy: 100, // accuracy is rolled once for the parent spell
			Enchant:  enchant,
			NoCrit:   hit.NoCrit || sp.NoCrit,
		}
		rolls := BaseRolls(hit.Min, hit.Max)
		firstRoll := hit.Min
		if len(rolls) > 0 {
			firstRoll = rolls[0]
		}
		_, _, _, _, remEffects, remAbsorb := directDamageWithConsumption(firstRoll, subSpell, c, curTarget, r)
		pf := ForecastDirect(subSpell, c, curTarget, r)
		consumed := diffConsumedWards(curTarget.Effects, remEffects)
		curTarget.Effects = remEffects
		curTarget.Absorb = remAbsorb

		out.SubHits = append(out.SubHits, SubHitForecast{
			Index:         i,
			Name:          hit.Name,
			School:        school,
			Forecast:      pf,
			ConsumedWards: consumed,
		})

		outcomes := make([]pulseOutcome, 0, len(pf.Branches))
		for _, b := range pf.Branches {
			outcomes = append(outcomes, pulseOutcome{val: b.Damage, prob: b.Probability})
			expCond += b.Probability * b.Damage
		}
		dist = convolveDistribution(dist, outcomes, 2048)

		normMin += pf.NormalMin
		normMax += pf.NormalMax
		critMin += pf.CritMin
		critMax += pf.CritMax
	}

	out.NormalMin = normMin
	out.NormalMax = normMax
	out.CritMin = critMin
	out.CritMax = critMax
	out.ExpectedDamage = acc * expCond
	out.KillOnHitProbability = distKOProb(dist, t.HP)
	out.KillProbability = acc * out.KillOnHitProbability
	return out, nil
}
