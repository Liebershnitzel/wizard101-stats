package infer

import (
	"fmt"
	"math"
)

// SearchBounds defines the finite numeric domains searched by the reverse
// solver.  Bounds are explicit because JSON cannot represent infinities and
// because unbounded numeric inversion is not meaningful for a quantized game
// pipeline.  They are search assumptions, not inferred facts.
type SearchBounds struct {
	Resist     Range `json:"resist"`
	FlatResist Range `json:"flat_resist"`
	Block      Range `json:"block"`
}

// DefaultSearchBounds are intentionally broad enough for normal PvE mob
// investigation, including negative vulnerability/incoming-boost values.  Live
// integrations can widen them when a boss falls outside these assumptions.
func DefaultSearchBounds() SearchBounds {
	return SearchBounds{
		Resist:     Range{Min: -100, Max: 200},
		FlatResist: Range{Min: -500, Max: 500},
		Block:      Range{Min: 0, Max: 1000},
	}
}

func (b SearchBounds) validate() error {
	problems := []string{}
	for name, r := range map[string]Range{"resist": b.Resist, "flat_resist": b.FlatResist, "block": b.Block} {
		if !r.valid() {
			problems = append(problems, name+" search domain must be finite and have min <= max")
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid inference search bounds: %v", problems)
	}
	return nil
}

func (b SearchBounds) forStat(stat HiddenStat) (Range, bool) {
	switch stat {
	case HiddenResist:
		return b.Resist, true
	case HiddenFlatResist:
		return b.FlatResist, true
	case HiddenBlock:
		return b.Block, true
	default:
		return Range{}, false
	}
}

func (b SearchBounds) normalized() SearchBounds {
	if b == (SearchBounds{}) {
		return DefaultSearchBounds()
	}
	return b
}

// Options controls inference without changing the immutable observation.
type Options struct {
	SearchBounds SearchBounds `json:"search_bounds"`
	// DamageTolerance is used only when Outcome.Tolerance is zero.  The default
	// is exact matching (apart from numerical epsilon) because combat's canonical
	// pipeline already models integer quantization explicitly.
	DamageTolerance float64 `json:"damage_tolerance,omitempty"`
	// UseBeliefEstimates controls Tracker behavior.  When true, hidden fields not
	// currently being inverted are seeded from informative propagated candidates
	// before prediction/inversion.  This is useful in live operation but makes
	// those marginal constraints explicitly conditional and order-dependent.
	UseBeliefEstimates bool `json:"use_belief_estimates,omitempty"`
}

// DefaultOptions returns conservative package defaults.  Belief-estimate
// seeding is opt-in because percent/flat resist are coupled; coordinate-wise
// seeding can be order-dependent when both are unknown.
func DefaultOptions() Options {
	return Options{
		SearchBounds:       DefaultSearchBounds(),
		DamageTolerance:    0,
		UseBeliefEstimates: false,
	}
}

func (o Options) normalized() Options {
	if o == (Options{}) {
		return DefaultOptions()
	}
	out := o
	out.SearchBounds = out.SearchBounds.normalized()
	if out.DamageTolerance < 0 || math.IsNaN(out.DamageTolerance) || math.IsInf(out.DamageTolerance, 0) {
		out.DamageTolerance = 0
	}
	return out
}
