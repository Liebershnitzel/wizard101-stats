package combat

import (
	"errors"
	"fmt"
	"math"
)

// SpellType identifies the mechanical family of a spell effect. Empty means
// direct damage for compatibility with the original package.
type SpellType string

const (
	SpellDirectDamage   SpellType = "direct_damage"
	SpellHealing        SpellType = "healing"
	SpellDrain          SpellType = "drain"
	SpellDamageOverTime SpellType = "damage_over_time"
	SpellHealOverTime   SpellType = "heal_over_time"
	SpellPerPip         SpellType = "per_pip"
	SpellMultiHit       SpellType = "multi_hit"
	SpellGambit         SpellType = "gambit"
	SpellShadowPact     SpellType = "shadow_pact"
	SpellFusion         SpellType = "fusion"
)

// ErrUnsupportedSpellType is a sentinel matched by errors.Is for every
// UnsupportedSpellTypeError.
var ErrUnsupportedSpellType = errors.New("unsupported combat spell type")

// UnsupportedSpellTypeError is returned when callers ask the probabilistic
// dispatcher to evaluate a family whose full game mechanics are not yet
// reverse-engineered in this package.
type UnsupportedSpellTypeError struct {
	Type   SpellType
	Reason string
}

func (e *UnsupportedSpellTypeError) Error() string {
	if e.Reason == "" {
		return fmt.Sprintf("combat spell type %q is not supported", e.Type)
	}
	return fmt.Sprintf("combat spell type %q is not supported: %s", e.Type, e.Reason)
}

// Is allows errors.Is(err, ErrUnsupportedSpellType).
func (e *UnsupportedSpellTypeError) Is(target error) bool {
	return target == ErrUnsupportedSpellType
}

// IsUnsupportedSpellType reports whether err contains an unsupported-type
// error, and if so returns its type.
func IsUnsupportedSpellType(err error) (SpellType, bool) {
	var target *UnsupportedSpellTypeError
	if errors.As(err, &target) {
		return target.Type, true
	}
	return "", false
}

// HealingSpec is the abstraction needed for a direct heal. Incoming/outgoing
// healing boosts use a separate modifier family, critical healing cannot be
// blocked, and target block still attenuates the critical-heal multiplier.
type HealingSpec struct {
	Name     string  `json:"name,omitempty"`
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Outgoing float64 `json:"outgoing,omitempty"` // caster outgoing healing percent
	Incoming float64 `json:"incoming,omitempty"` // target incoming healing percent
	Critical float64 `json:"critical,omitempty"` // caster critical rating
	Level    int     `json:"level,omitempty"`
	Accuracy float64 `json:"accuracy,omitempty"`
	Enchant  float64 `json:"enchant,omitempty"`
}

// DrainSpec is the abstraction for drain spells such as Vampire: damage is
// resolved through the damage pipeline, then a fraction is converted to
// healing.
type DrainSpec struct {
	HealFraction float64 `json:"heal_fraction"`      // commonly 0.5 or 1.0 in spell data
	Backfire     float64 `json:"backfire,omitempty"` // optional death accuracy drawback
}

// OverTimeSpec represents arbitrary pulse scheduling. Wizard101 over-time
// spells are not uniformly distributed among ticks (initial hits, differing
// first/last pulses, and ward consumption all exist), so callers may supply
// explicit PulseMin/PulseMax slices or TotalMin/TotalMax + NumRounds.
type OverTimeSpec struct {
	PulseMin        []float64 `json:"pulse_min,omitempty"`
	PulseMax        []float64 `json:"pulse_max,omitempty"`
	TotalMin        float64   `json:"total_min,omitempty"`
	TotalMax        float64   `json:"total_max,omitempty"`
	NumRounds       int       `json:"num_rounds,omitempty"`
	InitialMin      float64   `json:"initial_min,omitempty"`
	InitialMax      float64   `json:"initial_max,omitempty"`
	HasInitial      bool      `json:"has_initial,omitempty"`
	TriggerEnd      bool      `json:"trigger_end,omitempty"` // end-of-round versus start-of-round metadata
	IsHeal          bool      `json:"is_heal,omitempty"`
	SharedCrit      bool      `json:"shared_crit,omitempty"`
	IndependentCrit bool      `json:"independent_crit,omitempty"`
}

// GambitSpec captures OT Gambit metadata (not yet evaluated probabilistically).
type GambitSpec struct {
	Condition string `json:"condition,omitempty"`
	MaxCount  int    `json:"max_count,omitempty"`
}

// ShadowPactSpec captures Shadow Pact / backlash metadata (not yet evaluated).
type ShadowPactSpec struct {
	Contract string `json:"contract,omitempty"`
	Backlash int    `json:"backlash,omitempty"`
}

// ShadowPactBacklash computes the official November 2026 Darkmoor Shadow Pact
// backlash percent and truncated HP damage. Contract level starts at 1 and
// grows +1/round up to level 4 if unpaid:
//   - Natural expiry: (level - 1) * 10% (0%, 10%, 20%, 30%)
//   - Early replace / combat end: ((level - 1) + roundsRemaining) * 10%
func ShadowPactBacklash(level, roundsRemaining int, earlyReplace bool, maxHP float64) (pct, damage float64) {
	if level < 1 {
		level = 1
	} else if level > 4 {
		level = 4
	}
	if roundsRemaining < 0 {
		roundsRemaining = 0
	}
	steps := level - 1
	if earlyReplace {
		steps += roundsRemaining
	}
	pct = float64(steps) * 10
	if maxHP < 0 {
		maxHP = 0
	}
	damage = math.Trunc(maxHP * pct / 100)
	return pct, damage
}

// ForecastSpell is the unified type-dispatching API covering direct damage,
// healing, drain, DoT/HoT, per-pip, and multi-hit families. Empty specs or
// unmodeled modern mechanics (Gambits, Shadow Pacts, Fusions) return a typed
// UnsupportedSpellTypeError rather than fabricating pseudo-exact numbers.
func ForecastSpell(sp Spell, c Caster, t Target, r Rules) (Forecast, error) {
	typ := sp.Type
	if typ == "" {
		typ = SpellDirectDamage
	}
	switch typ {
	case SpellDirectDamage:
		return ForecastDirect(sp, c, t, r), nil
	case SpellHealing:
		if sp.Healing == nil && sp.Max <= 0 {
			return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "healing spec or positive spell max is required"}
		}
		hf := ForecastHeal(sp, c, t, r)
		return Forecast{
			Rolls:              hf.Rolls,
			NormalMin:          hf.NormalMin,
			NormalMax:          hf.NormalMax,
			CritMin:            hf.CritMin,
			CritMax:            hf.CritMax,
			Accuracy:           hf.Accuracy,
			AccuracyChance:     hf.AccuracyChance,
			CriticalChance:     hf.CriticalChance,
			CriticalRollChance: hf.CriticalChance,
			CriticalMultiplier: hf.CriticalMultiplier,
			ExpectedDamage:     hf.ExpectedHeal,
			EffectiveDamage:    hf.EffectiveOutgoing,
			EffectiveResist:    hf.EffectiveIncoming,
			FinalSchool:        sp.School,
			Confidence:         hf.Confidence,
			EvidenceTier:       hf.EvidenceTier,
			Notes:              hf.Notes,
			SpellType:          SpellHealing,
			Heal:               &hf,
		}, nil
	case SpellDrain:
		if sp.Drain == nil && sp.Max <= 0 {
			return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "drain spec or positive spell max is required"}
		}
		df := ForecastDrain(sp, c, t, r)
		out := df.Damage
		out.SpellType = SpellDrain
		out.EvidenceTier = df.EvidenceTier
		out.Confidence = df.Confidence
		out.Notes = append(append([]string(nil), df.Notes...), out.Notes...)
		out.Drain = &df
		return out, nil
	case SpellDamageOverTime, SpellHealOverTime:
		if sp.OverTime == nil {
			return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "over-time pulse schedule is required"}
		}
		otf, err := ForecastOverTime(sp, c, t, r)
		if err != nil {
			return Forecast{}, err
		}
		var acc float64
		if typ == SpellHealOverTime || sp.OverTime.IsHeal {
			baseAcc := sp.Accuracy
			if baseAcc == 0 {
				baseAcc = 100
			}
			acc = effectiveAccuracyWithBase(sp, c, r, baseAcc)
		} else {
			acc = EffectiveAccuracyChance(sp, c, r)
		}
		first := otf.Initial
		if first == nil {
			first = &otf.Ticks[0]
		}
		pulse := first.Forecast
		return Forecast{
			CriticalChance:       pulse.CriticalChance,
			CriticalRollChance:   pulse.CriticalRollChance,
			CriticalMultiplier:   pulse.CriticalMultiplier,
			BlockChance:          pulse.BlockChance,
			Pierce:               pulse.Pierce,
			NormalMin:            otf.NormalMin,
			NormalMax:            otf.NormalMax,
			CritMin:              otf.CritMin,
			CritMax:              otf.CritMax,
			Accuracy:             acc * 100,
			AccuracyChance:       acc,
			ExpectedDamage:       otf.ExpectedTotal,
			KillProbability:      otf.KillProbability,
			KillOnHitProbability: otf.KillOnHitProbability,
			FinalSchool:          sp.EffectiveDamageSchool(),
			Confidence:           otf.Confidence,
			EvidenceTier:         otf.EvidenceTier,
			Notes:                otf.Notes,
			SpellType:            typ,
			OverTime:             &otf,
		}, nil
	case SpellPerPip:
		if sp.PerPip == nil || sp.PerPip.PipsSpent <= 0 {
			return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "per-pip spec with pips_spent > 0 is required (or call ForecastPerPip with a PipPool)"}
		}
		return ForecastPerPip(sp, PipPool{}, c, t, r)
	case SpellMultiHit:
		if sp.MultiHit == nil || len(sp.MultiHit.Hits) == 0 {
			return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "multi-hit spec with at least one sub-hit is required"}
		}
		mhf, err := ForecastMultiHit(sp, c, t, r)
		if err != nil {
			return Forecast{}, err
		}
		acc := EffectiveAccuracyChance(sp, c, r)
		first := mhf.SubHits[0].Forecast
		return Forecast{
			CriticalChance:       mhf.AllCriticalChance,
			CriticalRollChance:   first.CriticalRollChance,
			NormalMin:            mhf.NormalMin,
			NormalMax:            mhf.NormalMax,
			CritMin:              mhf.CritMin,
			CritMax:              mhf.CritMax,
			Accuracy:             acc * 100,
			AccuracyChance:       acc,
			ExpectedDamage:       mhf.ExpectedDamage,
			KillProbability:      mhf.KillProbability,
			KillOnHitProbability: mhf.KillOnHitProbability,
			FinalSchool:          sp.School,
			Pierce:               first.Pierce,
			Confidence:           mhf.Confidence,
			EvidenceTier:         mhf.EvidenceTier,
			Notes:                mhf.Notes,
			SpellType:            SpellMultiHit,
			MultiHit:             &mhf,
		}, nil
	case SpellGambit:
		return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "OT gambit condition evaluation requires runtime over-time state validation"}
	case SpellShadowPact:
		return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "shadow pact contract and backlash semantics are not yet validated"}
	case SpellFusion:
		return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "spell fusion combined-effect semantics are not yet validated"}
	default:
		return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "unknown spell type"}
	}
}

// ValidateSpellType classifies whether a spell family is implemented when
// given a valid specification. Empty-spec validation still rejects families
// that require structured payloads (over-time, per-pip, multi-hit, etc.).
func ValidateSpellType(typ SpellType) error {
	switch typ {
	case "", SpellDirectDamage, SpellHealing, SpellDrain, SpellDamageOverTime, SpellHealOverTime, SpellPerPip, SpellMultiHit:
		return nil
	default:
		_, err := ForecastSpell(Spell{Type: typ}, Caster{}, Target{}, DefaultRules())
		return err
	}
}
