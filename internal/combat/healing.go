package combat

import (
	"fmt"
	"math"
	"sort"
	"strings"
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

func isLegacyHealWard(e Effect) bool {
	if e.Kind != Ward {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(e.Name))
	return strings.Contains(lower, "infection") || strings.Contains(lower, "heal")
}

func healWithConsumption(roll float64, sp Spell, c Caster, t Target, r Rules, outgoing, incoming, enchant float64) (float64, []Step, []Effect) {
	return healWithConsumptionOptions(roll, sp, c, t, r, outgoing, incoming, enchant, false)
}

func healWithConsumptionOptions(roll float64, sp Spell, c Caster, t Target, r Rules, outgoing, incoming, enchant float64, isOverTimeTick bool) (float64, []Step, []Effect) {
	return healPulse(roll, sp, c, t, r, outgoing, incoming, enchant, isOverTimeTick, nil, nil)
}

func healPulse(roll float64, sp Spell, c Caster, t Target, r Rules, outgoing, incoming, enchant float64, isOverTimeTick bool, usedCharms map[int]bool, observed *float64) (float64, []Step, []Effect) {
	r = r.normalized()
	healSchool := sp.EffectiveDamageSchool()
	st := &calcState{x: r.Rounding.f32(roll), rounding: r.Rounding}
	if enchant != 0 {
		st.add("base + enchant", enchant, "flat heal enchant added before outgoing/incoming heal modifiers")
	} else {
		st.roundStep()
	}
	if outgoing != 0 {
		st.applyPercent("outgoing heal percent", outgoing/100, fmt.Sprintf("outgoing +%.8g%%", outgoing))
	}
	if c.FlatHealOut != 0 {
		st.add("caster flat heal out", c.FlatHealOut, "flat outgoing heal added after outgoing heal percent")
	}
	if c.AuraHealOut != 0 {
		st.applyPercent("caster heal aura", c.AuraHealOut/100, "outgoing healing aura (damage auras ignored)")
	}
	var used map[string]bool
	if r.DuplicateMode != DuplicateNone {
		used = map[string]bool{}
	}
	for _, e := range orderedEffects(c.Effects, false) {
		if e.Kind != HealCharm || e.Amount == 0 {
			continue
		}
		if e.School != "" && !e.matches(healSchool) && !e.matches(SchoolLife) {
			continue
		}
		key := duplicateKey(e, r)
		if r.DuplicateMode != DuplicateNone && used[key] {
			continue
		}
		if r.DuplicateMode != DuplicateNone {
			used[key] = true
		}
		if usedCharms != nil {
			usedCharms[e.Order] = true
		}
		kind := "heal charm"
		if e.Amount < 0 {
			kind = "heal weakness"
		}
		st.applyPercent(effectName(e, kind), e.Amount/100, "caster outgoing heal charm (damage charms ignored)")
		st.clampMinZero()
	}
	if r.GlobalHealPercent != 0 {
		st.applyPercent("global heal effect", r.GlobalHealPercent/100, "battlefield heal bubble (Sanctuary / Doom & Gloom)")
	}
	if r.GlobalFactor != 1 {
		st.applyFactor("global effect", r.GlobalFactor, "battlefield/global scalar")
	}
	if observed != nil {
		st.x = *observed
	}
	if t.AuraHealIn != 0 {
		st.applyPercent("target heal aura", t.AuraHealIn/100, "incoming healing aura")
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
	absorbLeft := make(map[int]float64)
	if r.DuplicateMode != DuplicateNone {
		used = map[string]bool{}
	} else {
		used = nil
	}
	for _, item := range indexedTarget {
		e := item.e
		if e.OverTimeOnly && !isOverTimeTick {
			continue
		}
		switch {
		case e.Kind == HealWard || isLegacyHealWard(e):
			if e.Amount == 0 {
				continue
			}
			if e.School != "" && !e.matches(healSchool) && !e.matches(SchoolLife) {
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
			st.applyPercent(effectName(e, label), e.Amount/100, "target incoming heal ward consumed newest-first (damage wards ignored)")
			st.clampMinZero()
		case e.Kind == HealAbsorb:
			if e.Amount <= 0 || st.x <= 0 {
				continue
			}
			if e.School != "" && !e.matches(healSchool) && !e.matches(SchoolLife) {
				continue
			}
			absorbed := math.Min(st.x, e.Amount)
			rem := e.Amount - absorbed
			st.add(effectName(e, "heal absorb"), -absorbed, "target heal absorb consumed newest-first without duplicate suppression")
			st.clampMinZero()
			if rem <= 0 {
				consumed[item.i] = true
			} else {
				absorbLeft[item.i] = rem
			}
			if st.x <= 0 {
				goto doneTargetEffects
			}
		}
	}
doneTargetEffects:
	if t.FlatHealIn != 0 {
		st.add("target flat heal in", t.FlatHealIn, "flat incoming heal added after heal wards/absorbs")
	}
	st.clampMinZero()
	if incoming != 0 {
		st.applyPercent("incoming heal percent", incoming/100, fmt.Sprintf("incoming +%.8g%% (applies alongside outgoing for self-heals)", incoming))
	}
	st.clampMinZero()

	var remaining []Effect
	if len(t.Effects) > 0 {
		remaining = make([]Effect, 0, len(t.Effects))
		for i, e := range t.Effects {
			if consumed[i] {
				continue
			}
			if rem, ok := absorbLeft[i]; ok {
				e.Amount = rem
			}
			remaining = append(remaining, e)
		}
	}
	return st.x, st.steps, remaining
}

// ForecastHeal evaluates a direct heal spell using the canonical discrete roll
// model, isolated healing modifiers, and unblocked critical heals.
func ForecastHeal(sp Spell, c Caster, t Target, r Rules) HealForecast {
	return forecastHealWithOptions(sp, c, t, r, false)
}

func forecastHealWithOptions(sp Spell, c Caster, t Target, r Rules, isOverTimeTick bool) HealForecast {
	r = r.normalized()
	minH, maxH := sp.Min, sp.Max
	enchant := sp.Enchant
	outgoing := c.HealOut
	incoming := t.HealIn
	cardSchool := sp.School
	healSchool := sp.EffectiveDamageSchool()
	critRating := schoolValue(c.CriticalBySchool, cardSchool, c.Critical)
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
	acc := effectiveAccuracyWithBase(sp, c, r, spellAcc)

	targetLevel := t.Level
	if targetLevel <= 0 {
		targetLevel = level
	}
	blockRating := schoolValue(t.BlockBySchool, healSchool, t.Block)
	crit := CriticalProbabilityDetailed(level, targetLevel, critRating, blockRating, c.CriticalBonus+r.globalCriticalBonus(sp.School), 0, r.Critical)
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
			"healing uses only HealOut/HealIn/HealCharm/HealWard/HealAbsorb/GlobalHealPercent; damage blades, weaknesses, traps, shields, and damage auras are ignored",
			"critical heals cannot be blocked; target block attenuates only the critical-heal multiplier",
			"both outgoing and incoming healing modifiers apply to self-heals",
			"pending binary verification: ProcessHeal @ 0x142129380",
		},
	}

	normalMin, normalMax := math.Inf(1), math.Inf(-1)
	critMin, critMax := math.Inf(1), math.Inf(-1)
	for _, roll := range rolls {
		raw, steps, _ := healWithConsumptionOptions(roll, sp, c, t, r, outgoing, incoming, enchant, isOverTimeTick)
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
