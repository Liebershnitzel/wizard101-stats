package combat

import (
	"fmt"
	"math"
)

// DrainBranch pairs one direct-damage outcome branch with the resulting heal
// returned to the caster.
type DrainBranch struct {
	Roll        float64      `json:"roll"`
	Damage      float64      `json:"damage"`
	Heal        float64      `json:"heal"`
	Critical    bool         `json:"critical"`
	Probability float64      `json:"probability"`
	KO          bool         `json:"ko"`
	Steps       []Step       `json:"steps,omitempty"`
	Pierce      PierceLedger `json:"pierce"`
	FinalSchool School       `json:"final_school"`
}

// DrainForecast models a steal-health / drain spell.
type DrainForecast struct {
	Damage        Forecast      `json:"damage"`
	HealFraction  float64       `json:"heal_fraction"`
	HealNormalMin float64       `json:"heal_normal_min"`
	HealNormalMax float64       `json:"heal_normal_max"`
	HealCritMin   float64       `json:"heal_crit_min"`
	HealCritMax   float64       `json:"heal_crit_max"`
	ExpectedHeal  float64       `json:"expected_heal"`
	Branches      []DrainBranch `json:"branches"`
	Confidence    string        `json:"confidence"`
	EvidenceTier  EvidenceTier  `json:"evidence_tier"`
	Notes         []string      `json:"notes,omitempty"`
}

// ForecastDrain resolves the damage portion through ForecastDirect and converts
// each outcome branch into healing returned to the caster.
func ForecastDrain(sp Spell, c Caster, t Target, r Rules) DrainForecast {
	r = r.normalized()
	spCopy := sp
	spCopy.Type = SpellDrain
	dmg := ForecastDirect(spCopy, c, t, r)

	healFrac := 0.5
	if sp.Drain != nil && sp.Drain.HealFraction > 0 {
		healFrac = sp.Drain.HealFraction
	}

	out := DrainForecast{
		Damage:       dmg,
		HealFraction: healFrac,
		Branches:     make([]DrainBranch, 0, len(dmg.Branches)),
		EvidenceTier: TierUnvalidated,
		Confidence:   "direct-damage pipeline + proportional heal return; binary verification of ProcessStealHealth @ 0x142129d70 pending",
		Notes: []string{
			fmt.Sprintf("drain converts %.4g%% of full dealt damage (including overkill) to healing", healFrac*100),
			"post-2020 mechanics: drains take 100% of Sun damage enchants and bypass all absorb shields",
			"pending binary verification: ProcessStealHealth @ 0x142129d70",
		},
	}
	if r.DrainApplyHealStats {
		out.Notes = append(out.Notes, "Rules.DrainApplyHealStats=true: caster outgoing heal stat applied to converted heal")
	} else {
		out.Notes = append(out.Notes, "Rules.DrainApplyHealStats=false: outgoing/incoming heal stats, Infection, Sanctuary, and Doom & Gloom do not affect drain return by default")
	}

	hNormMin, hNormMax := math.Inf(1), math.Inf(-1)
	hCritMin, hCritMax := math.Inf(1), math.Inf(-1)
	for _, b := range dmg.Branches {
		heal := r.Rounding.finish(b.Damage * healFrac)
		steps := cloneSteps(b.Steps)
		steps = append(steps, Step{
			Name:   "drain heal conversion",
			Factor: healFrac,
			Before: b.Damage,
			After:  heal,
			Note:   fmt.Sprintf("heal = %.4g%% of dealt damage", healFrac*100),
		})
		if r.DrainApplyHealStats && heal > 0 {
			if c.HealOut != 0 {
				before := heal
				heal = r.Rounding.finish(heal * (1 + c.HealOut/100))
				steps = append(steps, Step{Name: "drain outgoing heal", Factor: 1 + c.HealOut/100, Before: before, After: heal})
			}
		}
		if heal < 0 {
			heal = 0
		}
		out.Branches = append(out.Branches, DrainBranch{
			Roll: b.Roll, Damage: b.Damage, Heal: heal, Critical: b.Critical,
			Probability: b.Probability, KO: b.KO, Steps: steps,
			Pierce: copyLedger(b.Pierce), FinalSchool: b.FinalSchool,
		})
		out.ExpectedHeal += dmg.AccuracyChance * b.Probability * heal
		if b.Critical {
			if heal < hCritMin {
				hCritMin = heal
			}
			if heal > hCritMax {
				hCritMax = heal
			}
		} else {
			if heal < hNormMin {
				hNormMin = heal
			}
			if heal > hNormMax {
				hNormMax = heal
			}
		}
	}
	if len(dmg.Branches) == 0 {
		hNormMin, hNormMax, hCritMin, hCritMax = 0, 0, 0, 0
	}
	out.HealNormalMin = hNormMin
	out.HealNormalMax = hNormMax
	out.HealCritMin = hCritMin
	out.HealCritMax = hCritMax
	return out
}
