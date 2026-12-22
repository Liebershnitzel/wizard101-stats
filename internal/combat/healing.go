package combat

import (
	"fmt"
	"math"
	"sort"
)

// HealBranch is one roll × critical outcome for a healing pulse.
type HealBranch struct {
	Roll        float64 `json:"roll"`
	Heal        float64 `json:"heal"`
	Critical    bool    `json:"critical"`
	Probability float64 `json:"probability"` // conditional on non-fizzle cast
	Steps       []Step  `json:"steps,omitempty"`
}

// HealForecast models a direct heal pulse with unblocked critical heals.
type HealForecast struct {
	Rolls              []float64    `json:"rolls"`
	Branches           []HealBranch `json:"branches"`
	NormalMin          float64      `json:"normal_min"`
	NormalMax          float64      `json:"normal_max"`
	CritMin            float64      `json:"crit_min"`
	CritMax            float64      `json:"crit_max"`
	Accuracy           float64      `json:"accuracy"`
	AccuracyChance     float64      `json:"accuracy_chance"`
	CriticalChance     float64      `json:"critical_chance"` // unblocked critical roll chance
	CriticalMultiplier float64      `json:"critical_multiplier"`
	ExpectedHeal       float64      `json:"expected_heal"` // unconditional, including accuracy
	EffectiveOutgoing  float64      `json:"effective_outgoing"`
	EffectiveIncoming  float64      `json:"effective_incoming"`
	Confidence         string       `json:"confidence"`
	EvidenceTier       EvidenceTier `json:"evidence_tier"`
	Notes              []string     `json:"notes,omitempty"`
}

func healWithConsumption(roll float64, sp Spell, c Caster, t Target, r Rules, outgoing, incoming, enchant float64) (float64, []Step, []Effect) {
	r = r.normalized()
	st := &calcState{x: r.Rounding.f32(roll), rounding: r.Rounding}
	if enchant != 0 {
		st.add("base + enchant", enchant, "flat heal enchant added before outgoing/incoming heal modifiers")
	} else {
		st.roundStep()
	}
	if outgoing != 0 {
		st.applyFactor("outgoing heal percent", 1+outgoing/100, fmt.Sprintf("outgoing +%.8g%%", outgoing))
	}
	if c.Aura != 0 {
		st.apply("caster aura", 1+c.Aura/100, "outgoing caster aura")
	}
	for _, e := range orderedEffects(c.Effects, false) {
		if e.Kind != Charm || e.Amount == 0 {
			continue
		}
		if e.School != "" && !e.matches(sp.School) && !e.matches(SchoolLife) {
			continue
		}
		kind := "charm"
		if e.Amount < 0 {
			kind = "weakness"
		}
		st.apply(effectName(e, kind), 1+e.Amount/100, "caster outgoing heal modifier")
	}
	if r.GlobalFactor != 1 {
		st.applyFactor("global effect", r.GlobalFactor, "battlefield/global scalar")
	}
	if incoming != 0 {
		st.applyFactor("incoming heal percent", 1+incoming/100, fmt.Sprintf("incoming +%.8g%% (applies alongside outgoing for self-heals)", incoming))
	}

	indexedTarget := make([]indexedEffect, len(t.Effects))
	for i, e := range t.Effects {
		indexedTarget[i] = indexedEffect{e: e, i: i}
	}
	sort.SliceStable(indexedTarget, func(a, b int) bool {
		x, y := indexedTarget[a], indexedTarget[b]
		if x.e.Order != y.e.Order {
			return x.e.Order > y.e.Order
		}
		return x.i > y.i
	})
	consumed := make(map[int]bool)
	used := map[string]bool{}
	for _, item := range indexedTarget {
		e := item.e
		if e.Kind != Ward || e.Amount == 0 {
			continue
		}
		if e.School != "" && !e.matches(sp.School) && !e.matches(SchoolLife) {
			continue
		}
		key := duplicateKey(e, r)
		if r.DuplicateMode != DuplicateNone && used[key] {
			continue
		}
		if r.DuplicateMode != DuplicateNone {
			used[key] = true
		}
		consumed[item.i] = true
		label := "heal ward"
		if e.Amount < 0 {
			label = "infection"
		}
		st.apply(effectName(e, label), 1+e.Amount/100, "target incoming heal ward consumed newest-first")
	}
	st.clampMinZero()

	var remaining []Effect
	if len(t.Effects) > 0 {
		remaining = make([]Effect, 0, len(t.Effects))
		for i, e := range t.Effects {
			if !consumed[i] {
				remaining = append(remaining, e)
			}
		}
	}
	return st.x, st.steps, remaining
}

// ForecastHeal evaluates a direct heal spell using the canonical discrete roll
// model, outgoing/incoming healing bonuses, and unblocked critical heals.
func ForecastHeal(sp Spell, c Caster, t Target, r Rules) HealForecast {
	r = r.normalized()
	minH, maxH := sp.Min, sp.Max
	enchant := sp.Enchant
	outgoing := c.HealOut
	incoming := t.HealIn
	critRating := schoolValue(c.CriticalBySchool, sp.School, c.Critical)
	level := c.Level
	spellAcc := sp.Accuracy

	if sp.Healing != nil {
		hs := sp.Healing
		if hs.Min != 0 || hs.Max != 0 {
			minH, maxH = hs.Min, hs.Max
		}
		if hs.Enchant != 0 {
			enchant = hs.Enchant
		}
		if hs.Outgoing != 0 {
			outgoing = hs.Outgoing
		}
		if hs.Incoming != 0 {
			incoming = hs.Incoming
		}
		if hs.Critical != 0 {
			critRating = hs.Critical
		}
		if hs.Level > 0 {
			level = hs.Level
		}
		if hs.Accuracy > 0 {
			spellAcc = hs.Accuracy
		}
	}
	if spellAcc == 0 {
		// Beneficial heals default to 100% accuracy unless specified otherwise.
		spellAcc = 100
	}

	rolls := BaseRolls(minH, maxH)
	acc := AccuracyChance(spellAcc, schoolValue(c.AccuracyBySchool, sp.School, c.Accuracy))

	targetLevel := t.Level
	if targetLevel <= 0 {
		targetLevel = level
	}
	blockRating := schoolValue(t.BlockBySchool, sp.School, t.Block)
	crit := CriticalProbabilityDetailed(level, targetLevel, critRating, blockRating, c.CriticalBonus, 0, r.Critical)
	// Critical heals cannot be blocked, though target block still attenuates
	// the critical multiplier.
	critSuccess := clamp01(crit.CriticalRollChance)
	if sp.NoCrit {
		critSuccess = 0
		crit.Multiplier = 1
	}

	rollP := 1.0
	if len(rolls) > 0 {
		rollP = 1 / float64(len(rolls))
	}
	normalP := (1 - critSuccess) * rollP
	critP := critSuccess * rollP

	out := HealForecast{
		Rolls:              rolls,
		Branches:           make([]HealBranch, 0, len(rolls)*2),
		Accuracy:           acc * 100,
		AccuracyChance:     acc,
		CriticalChance:     critSuccess,
		CriticalMultiplier: crit.Multiplier,
		EffectiveOutgoing:  outgoing,
		EffectiveIncoming:  incoming,
		EvidenceTier:       TierUnvalidated,
		Confidence:         "documented mechanics + WizGameStats::GetCritParams; binary verification of ProcessHeal @ 0x142129380 pending",
		Notes: []string{
			"critical heals cannot be blocked; target block attenuates only the critical-heal multiplier",
			"both outgoing and incoming healing modifiers apply to self-heals",
			"pending binary verification: ProcessHeal @ 0x142129380",
		},
	}

	normalMin, normalMax := math.Inf(1), math.Inf(-1)
	critMin, critMax := math.Inf(1), math.Inf(-1)
	for _, roll := range rolls {
		raw, steps, _ := healWithConsumption(roll, sp, c, t, r, outgoing, incoming, enchant)
		for _, isCrit := range []bool{false, true} {
			val, bSteps := finishBranch(raw, steps, crit.Multiplier, isCrit, r.Rounding)
			p := normalP
			if isCrit {
				p = critP
			}
			out.Branches = append(out.Branches, HealBranch{
				Roll: roll, Heal: val, Critical: isCrit, Probability: p, Steps: bSteps,
			})
			out.ExpectedHeal += acc * p * val
			if isCrit {
				if val < critMin {
					critMin = val
				}
				if val > critMax {
					critMax = val
				}
			} else {
				if val < normalMin {
					normalMin = val
				}
				if val > normalMax {
					normalMax = val
				}
			}
		}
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
