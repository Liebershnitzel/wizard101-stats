package combat

import (
	"fmt"
	"sort"
)

// PipPool represents a caster's available pips for X-pip / per-pip resolution.
type PipPool struct {
	Regular int            `json:"regular"`
	Power   int            `json:"power"`
	Shadow  int            `json:"shadow,omitempty"`
	School  map[School]int `json:"school,omitempty"`
	Mastery []School       `json:"mastery,omitempty"`
}

// PipBand encodes an exact damage range at a given pip count (for example from
// combatdb VariableSpellEffect rows).
type PipBand struct {
	Pips int     `json:"pips"`
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
}

// PerPipSpec configures X-pip or pip-scaling spells such as Tempest or Judgement.
type PerPipSpec struct {
	DamagePerPipMin float64   `json:"damage_per_pip_min,omitempty"`
	DamagePerPipMax float64   `json:"damage_per_pip_max,omitempty"`
	Bands           []PipBand `json:"bands,omitempty"`
	PipsSpent       int       `json:"pips_spent,omitempty"` // explicit override; 0 means compute from PipPool
	MaxPips         int       `json:"max_pips,omitempty"`   // defaults to 14
	OverTimeRounds  int       `json:"over_time_rounds,omitempty"`
}

func hasMastery(mastery []School, school School) bool {
	for _, m := range mastery {
		if sameSchool(m, school) {
			return true
		}
	}
	return false
}

// AvailablePipsForSchool computes total pip value available to cast a spell of
// spellSchool given the caster's primary school and mastery schools.
func AvailablePipsForSchool(pool PipPool, casterSchool, spellSchool School) int {
	total := pool.Regular
	if pool.Power > 0 {
		if sameSchool(casterSchool, spellSchool) || hasMastery(pool.Mastery, spellSchool) {
			total += pool.Power * 2
		} else {
			total += pool.Power
		}
	}
	for s, count := range pool.School {
		if count <= 0 {
			continue
		}
		if sameSchool(s, spellSchool) || sameSchool(s, casterSchool) || hasMastery(pool.Mastery, spellSchool) {
			total += count * 2
		} else {
			total += count
		}
	}
	return total
}

// ForecastPerPip resolves an X-pip or pip-scaling spell against a concrete pip
// count or PipPool. Enchant flat damage is applied once to the total scaled
// base damage before gear percent.
func ForecastPerPip(sp Spell, pool PipPool, c Caster, t Target, r Rules) (Forecast, error) {
	if sp.PerPip == nil {
		return Forecast{}, &UnsupportedSpellTypeError{Type: SpellPerPip, Reason: "missing per-pip specification"}
	}
	spec := sp.PerPip
	maxPips := spec.MaxPips
	if maxPips <= 0 {
		maxPips = 14
	}
	pipsSpent := spec.PipsSpent
	if pipsSpent <= 0 {
		pipsSpent = AvailablePipsForSchool(pool, c.School, sp.School)
	}
	if pipsSpent <= 0 {
		return Forecast{}, &UnsupportedSpellTypeError{Type: SpellPerPip, Reason: "no pips spent or available to evaluate per-pip scaling"}
	}
	if pipsSpent > maxPips {
		pipsSpent = maxPips
	}

	var minDmg, maxDmg float64
	methodNote := ""
	if len(spec.Bands) > 0 {
		bands := append([]PipBand(nil), spec.Bands...)
		sort.Slice(bands, func(i, j int) bool { return bands[i].Pips < bands[j].Pips })
		matched := false
		for _, b := range bands {
			if b.Pips == pipsSpent {
				minDmg, maxDmg = b.Min, b.Max
				methodNote = fmt.Sprintf("matched exact pip band for %d pips (%g-%g)", pipsSpent, minDmg, maxDmg)
				matched = true
				break
			}
		}
		if !matched {
			// If only a 1-pip unit row exists, scale linearly by pipsSpent.
			if len(bands) == 1 && bands[0].Pips == 1 {
				minDmg = bands[0].Min * float64(pipsSpent)
				maxDmg = bands[0].Max * float64(pipsSpent)
				methodNote = fmt.Sprintf("scaled 1-pip base (%g-%g) × %d pips", bands[0].Min, bands[0].Max, pipsSpent)
			} else {
				return Forecast{}, &UnsupportedSpellTypeError{
					Type:   SpellPerPip,
					Reason: fmt.Sprintf("no exact pip band for %d pips in %d band rows", pipsSpent, len(bands)),
				}
			}
		}
	} else if spec.DamagePerPipMax > 0 {
		minDmg = spec.DamagePerPipMin * float64(pipsSpent)
		maxDmg = spec.DamagePerPipMax * float64(pipsSpent)
		methodNote = fmt.Sprintf("scaled per-pip base (%g-%g) × %d pips", spec.DamagePerPipMin, spec.DamagePerPipMax, pipsSpent)
	} else {
		return Forecast{}, &UnsupportedSpellTypeError{Type: SpellPerPip, Reason: "per-pip spec has neither bands nor positive damage_per_pip_max"}
	}

	resolved := sp
	resolved.Min = minDmg
	resolved.Max = maxDmg
	resolved.PerPip = nil

	if spec.OverTimeRounds > 0 {
		resolved.Type = SpellDamageOverTime
		resolved.OverTime = &OverTimeSpec{
			TotalMin:  minDmg,
			TotalMax:  maxDmg,
			NumRounds: spec.OverTimeRounds,
		}
		otf, err := ForecastOverTime(resolved, c, t, r)
		if err != nil {
			return Forecast{}, err
		}
		acc := AccuracyChance(resolved.Accuracy, schoolValue(c.AccuracyBySchool, resolved.School, c.Accuracy))
		notes := append([]string{
			methodNote,
			"pending binary verification: ProcessDamagePerPipPower @ 0x142128e00",
		}, otf.Notes...)
		return Forecast{
			NormalMin:            otf.NormalMin,
			NormalMax:            otf.NormalMax,
			CritMin:              otf.CritMin,
			CritMax:              otf.CritMax,
			Accuracy:             acc * 100,
			AccuracyChance:       acc,
			ExpectedDamage:       otf.ExpectedTotal,
			KillProbability:      otf.KillProbability,
			KillOnHitProbability: otf.KillOnHitProbability,
			FinalSchool:          resolved.School,
			Confidence:           otf.Confidence,
			EvidenceTier:         TierUnvalidated,
			Notes:                notes,
			SpellType:            SpellPerPip,
			OverTime:             &otf,
		}, nil
	}

	resolved.Type = SpellDirectDamage
	out := ForecastDirect(resolved, c, t, r)
	out.SpellType = SpellPerPip
	out.Notes = append([]string{
		methodNote,
		"pending binary verification: ProcessDamagePerPipPower @ 0x142128e00",
	}, out.Notes...)
	return out, nil
}
