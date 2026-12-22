package combat

import (
	"errors"
	"fmt"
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

// HealingSpec is the abstraction needed for a direct heal. It is intentionally
// separate from direct damage because incoming/outgoing healing boosts use a
// different modifier family, critical healing cannot be blocked, and accuracy
// semantics differ for beneficial spells.
type HealingSpec struct {
	Name     string  `json:"name"`
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Outgoing float64 `json:"outgoing"` // caster outgoing healing percent
	Incoming float64 `json:"incoming"` // target incoming healing percent
	Critical float64 `json:"critical"` // caster critical rating
	Level    int     `json:"level"`
	Accuracy float64 `json:"accuracy"` // usually irrelevant for friendly targets, retained for completeness
	Enchant  float64 `json:"enchant"`
}

// DrainSpec is the abstraction for drain spells such as Vampire: damage is
// resolved through the damage pipeline, then a fraction is converted to
// healing. Ordering between damage boosts, healing boosts, drain auras, and
// critical healing is not yet validated well enough to implement.
type DrainSpec struct {
	HealFraction float64 `json:"heal_fraction"` // commonly 0.5 or 1.0 in spell data
	Backfire     float64 `json:"backfire"`      // death accuracy drawback, if modeled by caller
}

// OverTimeSpec represents arbitrary pulse scheduling. Wizard101 over-time
// spells are not uniformly distributed among ticks (initial hits, linked
// initial hits, differing first/last pulses, and aura interactions all exist),
// so this is deliberately more general than Min/Ticks.
type OverTimeSpec struct {
	PulseMin   []float64 `json:"pulse_min"`
	PulseMax   []float64 `json:"pulse_max"`
	InitialMin float64   `json:"initial_min,omitempty"`
	InitialMax float64   `json:"initial_max,omitempty"`
	HasInitial bool      `json:"has_initial,omitempty"`
	TriggerEnd bool      `json:"trigger_end,omitempty"` // end-of-round versus start-of-round metadata
}

// ForecastSpell is the type-dispatching API. Direct damage is implemented by
// ForecastDirect. The other abstractions are exposed now so callers can model
// spell data without pretending their unresolved mechanics are supported.
func ForecastSpell(sp Spell, c Caster, t Target, r Rules) (Forecast, error) {
	typ := sp.Type
	if typ == "" {
		typ = SpellDirectDamage
	}
	switch typ {
	case SpellDirectDamage:
		return ForecastDirect(sp, c, t, r), nil
	case SpellHealing:
		return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "incoming/outgoing healing boost ordering and unblocked critical healing are not yet validated"}
	case SpellDrain:
		return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "damage-to-heal conversion ordering and death backfire interaction are not yet validated"}
	case SpellDamageOverTime, SpellHealOverTime:
		return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "per-pulse effect consumption, initialization, and tick timing are not yet validated"}
	default:
		return Forecast{}, &UnsupportedSpellTypeError{Type: typ, Reason: "unknown spell type"}
	}
}

// ValidateSpellType classifies the type without evaluating a spell. It is
// useful in decode pipelines that need to reject or quarantine unsupported
// templates early.
func ValidateSpellType(typ SpellType) error {
	if typ == "" || typ == SpellDirectDamage {
		return nil
	}
	_, err := ForecastSpell(Spell{Type: typ}, Caster{}, Target{}, DefaultRules())
	return err
}
