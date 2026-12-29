package combat

import (
	"fmt"
	"math"
	"sort"
)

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
	AllCriticalChance    float64          `json:"all_critical_chance"`
	NoneCriticalChance   float64          `json:"none_critical_chance"`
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
// Card school governs caster gear stats, pierce, accuracy, and crit rating;
// each sub-hit's damage school governs charms, globals, wards, resist, and block.
// Caster rolls critical once (U ~ Uniform(0,1)) while target block rolls
// independently per sub-hit.
func ForecastMultiHit(sp Spell, c Caster, t Target, r Rules) (MultiHitForecast, error) {
	if sp.MultiHit == nil || len(sp.MultiHit.Hits) == 0 {
		return MultiHitForecast{}, &UnsupportedSpellTypeError{Type: SpellMultiHit, Reason: "multi-hit spec requires at least one sub-hit"}
	}
	r = r.normalized()
	acc := EffectiveAccuracyChance(sp, c, r)

	curTarget := t
	curTarget.Effects = append([]Effect(nil), t.Effects...)

	nHits := len(sp.MultiHit.Hits)
	perHitEnchant := math.Trunc(sp.Enchant / float64(nHits))

	out := MultiHitForecast{
		SubHits:      make([]SubHitForecast, 0, nHits),
		EvidenceTier: TierUnvalidated,
		Confidence:   "sequential sub-hit evaluation with card-vs-damage school split, per-hit ward consumption, and coupled caster crit / independent block",
		Notes: []string{
			"card school governs caster gear damage/flat/pierce/accuracy/crit; each sub-hit damage school governs charms/globals/wards/resist/block",
			"caster rolls critical once for the spell while target rolls block independently per sub-hit",
		},
	}
	if sp.Enchant != 0 {
		out.Notes = append(out.Notes, fmt.Sprintf("spell enchant %.4g split evenly across %d sub-hits (%.4g each)", sp.Enchant, nHits, perHitEnchant))
	}

	type hitCritData struct {
		pf       Forecast
		critRoll float64
		block    float64
	}
	hitData := make([]hitCritData, 0, nHits)
	breakpoints := []float64{0, 1}

	var normMin, normMax, critMin, critMax, expCond float64
	for i, hit := range sp.MultiHit.Hits {
		dmgSchool := hit.School
		if dmgSchool == "" {
			dmgSchool = sp.School
		}
		subSpell := Spell{
			Name:         hit.Name,
			School:       sp.School,
			DamageSchool: dmgSchool,
			Min:          hit.Min,
			Max:          hit.Max,
			Accuracy:     100, // accuracy is rolled once for the parent spell
			Enchant:      perHitEnchant,
			NoCrit:       hit.NoCrit || sp.NoCrit,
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
			School:        dmgSchool,
			Forecast:      pf,
			ConsumedWards: consumed,
		})

		critRoll := clamp01(pf.CriticalRollChance)
		if subSpell.NoCrit {
			critRoll = 0
		}
		block := clamp01(pf.BlockChance)
		hitData = append(hitData, hitCritData{pf: pf, critRoll: critRoll, block: block})
		if critRoll > 0 && critRoll < 1 {
			breakpoints = append(breakpoints, critRoll)
		}

		for _, b := range pf.Branches {
			expCond += b.Probability * b.Damage
		}
		normMin += pf.NormalMin
		normMax += pf.NormalMax
		critMin += pf.CritMin
		critMax += pf.CritMax
	}

	// Partition [0,1] at sorted unique critRoll thresholds to combine the single
	// shared caster crit roll U with independent per-hit block rolls exactly.
	sort.Float64s(breakpoints)
	uniq := breakpoints[:0]
	for _, bp := range breakpoints {
		if len(uniq) == 0 || math.Abs(bp-uniq[len(uniq)-1]) > 1e-12 {
			uniq = append(uniq, bp)
		}
	}
	dist := map[float64]float64{}
	for k := 0; k+1 < len(uniq); k++ {
		w := uniq[k+1] - uniq[k]
		if w <= 0 {
			continue
		}
		mid := (uniq[k] + uniq[k+1]) / 2
		var intervalDist map[float64]float64
		all, none := 1.0, 1.0
		for _, hd := range hitData {
			pCrit := 0.0
			if mid < hd.critRoll {
				pCrit = 1 - hd.block
			}
			all *= pCrit
			none *= 1 - pCrit
			rollP := 1.0
			if len(hd.pf.Rolls) > 0 {
				rollP = 1.0 / float64(len(hd.pf.Rolls))
			}
			outcomes := make([]pulseOutcome, 0, len(hd.pf.Branches))
			for _, b := range hd.pf.Branches {
				if b.Critical {
					if pCrit > 0 {
						outcomes = append(outcomes, pulseOutcome{val: b.Damage, prob: pCrit * rollP})
					}
				} else {
					if 1-pCrit > 0 {
						outcomes = append(outcomes, pulseOutcome{val: b.Damage, prob: (1 - pCrit) * rollP})
					}
				}
			}
			intervalDist = convolveDistribution(intervalDist, outcomes, 4096)
		}
		out.AllCriticalChance += w * all
		out.NoneCriticalChance += w * none
		for v, p := range intervalDist {
			dist[v] += w * p
		}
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
