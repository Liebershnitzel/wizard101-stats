package combat

import "math"

// Transform implements the documented piecewise stat-limit function. x is the
// raw stat in percent points; the result is a decimal percent contribution.
// Negative x intentionally remains linear and negative. That is how incoming
// boost (negative resist) is represented; it is not a positive-stat curve and
// must not be silently clamped to zero.
func (c Curve) Transform(x float64) float64 {
	intersection := c.K0 + c.N0
	if x <= intersection {
		return x / 100
	}
	if c.Limit <= 0 {
		return x / 100
	}
	l100 := 100 * c.Limit
	if intersection >= l100 || c.K0 >= l100 {
		return c.Limit
	}
	k := 0.0
	if c.K0 != 0 {
		k = math.Log(l100/(l100-c.K0)) / c.K0
	} else {
		k = 1 / l100
	}
	n := math.Log(1-intersection/l100) + k*intersection
	return c.Limit - c.Limit/math.Exp(k*x-n)
}

// RoundingMode controls quantization of damage values.
type RoundingMode string

const (
	RoundTruncate RoundingMode = "truncate" // toward zero; canonical integer pipeline
	RoundFloor    RoundingMode = "floor"
	RoundCeil     RoundingMode = "ceil"
	RoundNearest  RoundingMode = "nearest" // half away from zero
	RoundNone     RoundingMode = "none"
)

// RoundingPolicy makes the historically uncertain rounding behavior explicit.
// Canonical Wizard101 observations and the client resolver's integer conversion
// are best approximated by truncation toward zero to whole damage points after
// every multiplicative/additive stage. Community test data is inconsistent,
// however, so callers can select final-only truncation, nearest-integer steps,
// a custom quantum, or no quantization.
//
// Quantum is expressed in damage units. The zero value means one damage point;
// 1.0/256 is available for experiments with the community's fixed-point
// hypothesis. UseSinglePrecision additionally rounds each input, factor, and
// running value through IEEE float32, matching the client binary's scalar type
// more closely than Go's default float64 arithmetic.
type RoundingPolicy struct {
	Mode               RoundingMode `json:"mode,omitempty"`
	Quantum            float64      `json:"quantum,omitempty"`
	EachStep           bool         `json:"each_step,omitempty"`
	UseSinglePrecision bool         `json:"use_single_precision,omitempty"`
}

// DuplicateMode controls how repeated hanging-effect copies are suppressed.
type DuplicateMode string

const (
	// DuplicateVariant is canonical for this package: Variant is authoritative
	// when supplied; otherwise name+kind+school+amount+conversion is used.
	DuplicateVariant DuplicateMode = "variant"
	// DuplicateLegacy reproduces the original package key: name, kind, amount,
	// and variant. It is useful for compatibility comparisons only.
	DuplicateLegacy DuplicateMode = "legacy"
	// DuplicateNone disables duplicate suppression. This is not canonical
	// Wizard101 behavior but is useful for what-if calculations.
	DuplicateNone DuplicateMode = "none"
)

// CriticalConfig mirrors the dashboard constants consumed by the client's
// WizGameStats critical calculation. The divisors are in rating/level units;
// medians are decimal probability clamps. In current PvE data both scalar
// divisors are 3 and both level divisors are 100, which reduces to the
// familiar 3*c/(3*c+b) family of formulas.
type CriticalConfig struct {
	CriticalLevelDivisor  float64 `json:"critical_level_divisor"`
	BlockLevelDivisor     float64 `json:"block_level_divisor"`
	CriticalScalarDivisor float64 `json:"critical_scalar_divisor"`
	BlockScalarDivisor    float64 `json:"block_scalar_divisor"`
	CriticalMin           float64 `json:"critical_min"`
	CriticalMax           float64 `json:"critical_max"`
	BlockMin              float64 `json:"block_min"`
	BlockMax              float64 `json:"block_max"`
}

// DefaultCriticalConfig returns the current public PvE values inferred from
// the shared client/server resolver and the published simplified formulas.
func DefaultCriticalConfig() CriticalConfig {
	return CriticalConfig{
		CriticalLevelDivisor:  100,
		BlockLevelDivisor:     100,
		CriticalScalarDivisor: 3,
		BlockScalarDivisor:    3,
		CriticalMin:           0,
		CriticalMax:           .95,
		BlockMin:              0,
		BlockMax:              .95,
	}
}

// Rules contains environment/dashboard values and configurable semantics.
type Rules struct {
	DamageCurve          Curve          `json:"damage_curve"`
	ResistCurve          Curve          `json:"resist_curve"`
	GlobalFactor         float64        `json:"global_factor"`
	GlobalSchool         School         `json:"global_school,omitempty"`
	GlobalPercent        float64        `json:"global_percent,omitempty"`
	GlobalHealPercent    float64        `json:"global_heal_percent,omitempty"`
	GlobalPierce         float64        `json:"global_pierce,omitempty"`
	GlobalPierceSchool   School         `json:"global_pierce_school,omitempty"`
	GlobalCritical       float64        `json:"global_critical,omitempty"`
	GlobalCriticalSchool School         `json:"global_critical_school,omitempty"`
	GlobalHitCap         float64        `json:"global_hit_cap,omitempty"`
	GlobalConvertFrom    School         `json:"global_convert_from,omitempty"`
	GlobalConvertTo      School         `json:"global_convert_to,omitempty"`
	GlobalAccuracy       float64        `json:"global_accuracy,omitempty"`
	ScalarPierce         float64        `json:"scalar_pierce"`
	DamageLimit          float64        `json:"damage_limit"`
	TruncateEachStep     bool           `json:"truncate_each_step"` // legacy compatibility knob
	Rounding             RoundingPolicy `json:"rounding,omitempty"`
	DuplicateMode        DuplicateMode  `json:"duplicate_mode,omitempty"`
	// Critical contains the dashboard-style constants used by the client
	// resolver. The zero value is replaced by DefaultCriticalConfig in
	// normalized rules.
	Critical CriticalConfig `json:"critical,omitempty"`
	// DrainApplyHealStats controls whether outgoing/incoming heal stats modify
	// the heal portion of drain spells. Defaults to false per standard mechanics
	// (pending binary verification of ProcessStealHealth @ 0x142129d70).
	DrainApplyHealStats bool `json:"drain_apply_heal_stats,omitempty"`
	// ConstantsSource documents whether curve/crit constants came from static
	// PvE/PvP defaults or a live decoded Duel object.
	ConstantsSource string `json:"constants_source,omitempty"`
}

func (r Rules) globalCriticalBonus(school School) float64 {
	if r.GlobalCriticalSchool != "" && !sameSchool(r.GlobalCriticalSchool, school) {
		return 0
	}
	return r.GlobalCritical
}

// DefaultRules returns the modern 2026 Darkmoor PvE dashboard values and
// canonical compatibility behavior: integer truncation after every pipeline
// operation. Live Duel memory overrides replace these curves automatically.
func DefaultRules() Rules {
	return Rules{
		DamageCurve:      Curve{Limit: 2.77, K0: 276, N0: -1},  // 2026 Darkmoor PvE: linear through 275%, 276% at 309 raw
		ResistCurve:      Curve{Limit: 1.25, K0: 120, N0: -20}, // PvE intersection 100
		GlobalFactor:     1,
		ScalarPierce:     1,
		TruncateEachStep: true,
		Rounding: RoundingPolicy{
			Mode:     RoundTruncate,
			Quantum:  1,
			EachStep: true,
		},
		DuplicateMode:   DuplicateVariant,
		Critical:        DefaultCriticalConfig(),
		ConstantsSource: "static_2026_pve_defaults",
	}
}

// Legacy2021PvERules returns the Spring 2021 published PvE stat curves
// (damage intersection 150%, asymptote 200%).
func Legacy2021PvERules() Rules {
	r := DefaultRules()
	r.DamageCurve = Curve{Limit: 2, K0: 190, N0: -40}    // PvE intersection 150
	r.ResistCurve = Curve{Limit: 1.25, K0: 120, N0: -20} // PvE intersection 100
	r.ConstantsSource = "static_2021_pve_defaults"
	return r
}

// PvPRules returns the publicly documented PvP stat curves and level/185
// critical divisor from KingsIsle's Karamelle PvP dev diary.
func PvPRules() Rules {
	r := DefaultRules()
	r.DamageCurve = Curve{Limit: 2, K0: 140, N0: -40}  // intersection 100
	r.ResistCurve = Curve{Limit: .70, K0: 65, N0: -15} // intersection 50
	r.Critical.CriticalLevelDivisor = 185
	r.ConstantsSource = "static_pvp_defaults"
	return r
}

func (r Rules) normalized() Rules {
	if r.GlobalFactor == 0 {
		r.GlobalFactor = 1
	}
	if r.ScalarPierce == 0 {
		r.ScalarPierce = 1
	}
	if r.DuplicateMode == "" {
		r.DuplicateMode = DuplicateVariant
	}
	if r.Critical == (CriticalConfig{}) {
		r.Critical = DefaultCriticalConfig()
	}
	// The legacy boolean predates RoundingPolicy. Preserve the important
	// compatibility case in which a caller starts with DefaultRules and flips
	// only TruncateEachStep. Once any policy field differs from the canonical
	// default, the explicit policy takes precedence.
	canonicalRounding := RoundingPolicy{Mode: RoundTruncate, Quantum: 1, EachStep: true}
	if r.Rounding == canonicalRounding && !r.TruncateEachStep {
		r.Rounding.EachStep = false
	}
	// If the policy itself is completely unspecified, derive it from the legacy
	// boolean; otherwise fill only missing scalar fields.
	if r.Rounding == (RoundingPolicy{}) {
		r.Rounding.Mode = RoundTruncate
		r.Rounding.Quantum = 1
		r.Rounding.EachStep = r.TruncateEachStep
	} else {
		if r.Rounding.Mode == "" {
			r.Rounding.Mode = RoundTruncate
		}
		if r.Rounding.Quantum == 0 {
			r.Rounding.Quantum = 1
		}
	}
	return r
}

func (p RoundingPolicy) enabledForStep() bool {
	return p.Mode != RoundNone && p.EachStep
}

func (p RoundingPolicy) quantum() float64 {
	if p.Quantum == 0 {
		return 1
	}
	return math.Abs(p.Quantum)
}

func (p RoundingPolicy) f32(v float64) float64 {
	if p.UseSinglePrecision {
		return float64(float32(v))
	}
	return v
}

func (p RoundingPolicy) quantize(v float64) float64 {
	v = p.f32(v)
	if p.Mode == RoundNone {
		return v
	}
	q := p.quantum()
	switch p.Mode {
	case RoundTruncate:
		return math.Trunc(v/q) * q
	case RoundFloor:
		return math.Floor(v/q) * q
	case RoundCeil:
		return math.Ceil(v/q) * q
	case RoundNearest:
		return math.Round(v/q) * q
	default:
		return math.Trunc(v/q) * q
	}
}

func (p RoundingPolicy) finish(v float64) float64 {
	return p.quantize(v)
}
