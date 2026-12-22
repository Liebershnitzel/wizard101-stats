package infer

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"wizoracle/internal/combat"
)

const rangeEpsilon = 1e-9

// Range is an inclusive floating-point interval in raw stat units: percent
// points for resist/block ratings and damage units for flat resist.
type Range struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

func (r Range) valid() bool {
	return !math.IsNaN(r.Min) && !math.IsNaN(r.Max) &&
		!math.IsInf(r.Min, 0) && !math.IsInf(r.Max, 0) && r.Min <= r.Max
}

func (r Range) width() float64 {
	if !r.valid() {
		return 0
	}
	return r.Max - r.Min
}

func (r Range) contains(x float64) bool {
	return x >= r.Min-rangeEpsilon && x <= r.Max+rangeEpsilon
}

func (r Range) clamp(domain Range) (Range, bool) {
	out := Range{Min: math.Max(r.Min, domain.Min), Max: math.Min(r.Max, domain.Max)}
	if !out.valid() {
		return Range{}, false
	}
	return out, true
}

func mergeTouching(a, b Range) bool {
	scale := math.Max(1, math.Max(math.Abs(a.Max), math.Abs(b.Min)))
	return b.Min <= a.Max+rangeEpsilon*scale
}

// NormalizeRanges clamps, sorts, and merges overlapping/touching intervals.
func NormalizeRanges(domain Range, ranges []Range) []Range {
	if !domain.valid() {
		return nil
	}
	out := make([]Range, 0, len(ranges))
	for _, r := range ranges {
		if clamped, ok := r.clamp(domain); ok {
			out = append(out, clamped)
		}
	}
	if len(out) == 0 {
		return nil
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Min == out[j].Min {
			return out[i].Max < out[j].Max
		}
		return out[i].Min < out[j].Min
	})
	merged := []Range{out[0]}
	for _, r := range out[1:] {
		last := &merged[len(merged)-1]
		if mergeTouching(*last, r) {
			if r.Max > last.Max {
				last.Max = r.Max
			}
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

// UnionRanges returns the normalized union of two interval lists.
func UnionRanges(domain Range, a, b []Range) []Range {
	combined := make([]Range, 0, len(a)+len(b))
	combined = append(combined, a...)
	combined = append(combined, b...)
	return NormalizeRanges(domain, combined)
}

// IntersectRanges returns the normalized pairwise intersection of two
// interval unions.  It is the core constraint-propagation operation.
func IntersectRanges(domain Range, a, b []Range) []Range {
	out := []Range{}
	for _, x := range a {
		for _, y := range b {
			lo := math.Max(x.Min, y.Min)
			hi := math.Min(x.Max, y.Max)
			scale := math.Max(1, math.Max(math.Abs(lo), math.Abs(hi)))
			tolerance := rangeEpsilon * scale
			if lo <= hi+tolerance {
				// Binary inverse boundaries are numerical approximations.  Two
				// mathematically identical endpoint constraints may differ by a
				// few ulps; retain a point rather than manufacturing a false conflict.
				if lo > hi {
					mid := (lo + hi) / 2
					lo, hi = mid, mid
				}
				out = append(out, Range{Min: lo, Max: hi})
			}
		}
	}
	return NormalizeRanges(domain, out)
}

func rangesWidth(ranges []Range) float64 {
	var out float64
	for _, r := range ranges {
		out += r.width()
	}
	return out
}

func rangesContain(ranges []Range, x float64) bool {
	for _, r := range ranges {
		if r.contains(x) {
			return true
		}
	}
	return false
}

func rangesEqualApprox(a, b []Range) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i].Min-b[i].Min) > rangeEpsilon || math.Abs(a[i].Max-b[i].Max) > rangeEpsilon {
			return false
		}
	}
	return true
}

func formatRanges(ranges []Range) string {
	if len(ranges) == 0 {
		return "∅"
	}
	parts := make([]string, len(ranges))
	for i, r := range ranges {
		parts[i] = fmt.Sprintf("[%.6g,%.6g]", r.Min, r.Max)
	}
	return strings.Join(parts, " ∪ ")
}

// Candidate is the propagated state of one hidden stat.  Domain is the
// configured search bound, not a claim about the game.  Ranges is a normalized
// union.  Constrained means at least one observation has been incorporated;
// Informative means the union is narrower than Domain.  Conflict means the
// intersection became empty and the target/model assumptions need review.
type Candidate struct {
	Stat               HiddenStat    `json:"stat"`
	School             combat.School `json:"school,omitempty"`
	Domain             Range         `json:"domain"`
	Ranges             []Range       `json:"ranges"`
	Constrained        bool          `json:"constrained"`
	Informative        bool          `json:"informative"`
	Conflict           bool          `json:"conflict,omitempty"`
	Evidence           Evidence      `json:"evidence"`
	SourceObservations []string      `json:"source_observations,omitempty"`
}

// NewCandidate returns an unconstrained candidate over domain.
func NewCandidate(stat HiddenStat, school combat.School, domain Range) Candidate {
	ranges := []Range{}
	if domain.valid() {
		ranges = []Range{domain}
	}
	return Candidate{
		Stat:   stat,
		School: school,
		Domain: domain,
		Ranges: ranges,
		Evidence: Evidence{
			Label:      EvidenceAssumed,
			Confidence: ConfidenceLow,
			Detail:     "unconstrained configured search domain",
		},
	}
}

func (c Candidate) normalized() Candidate {
	out := cloneCandidate(c)
	if len(out.Ranges) == 0 && !out.Constrained && out.Domain.valid() {
		out.Ranges = []Range{out.Domain}
	}
	out.Ranges = NormalizeRanges(out.Domain, out.Ranges)
	out.Informative = len(out.Ranges) > 0 && !rangesEqualApprox(out.Ranges, []Range{out.Domain})
	if len(out.Ranges) == 0 && out.Constrained {
		out.Conflict = true
		out.Informative = false
	}
	return out
}

// Contains reports whether x is inside any candidate interval.
func (c Candidate) Contains(x float64) bool { return rangesContain(c.Ranges, x) }

// Width is the total measure of all candidate intervals.
func (c Candidate) Width() float64 { return rangesWidth(c.Ranges) }

// Estimate returns the midpoint of a single contiguous remaining interval.
// It deliberately refuses disjoint roll-ambiguity unions: choosing the widest
// branch would be an arbitrary modeling decision, not evidence.  Even for one
// interval this is a deterministic prediction placeholder, not a statistical
// best estimate.
func (c Candidate) Estimate() (float64, bool) {
	if c.Conflict || !c.Informative || len(c.Ranges) != 1 {
		return 0, false
	}
	r := c.Ranges[0]
	return r.Min + r.width()/2, true
}

func appendUniqueString(in []string, value string) []string {
	if value == "" {
		return append([]string(nil), in...)
	}
	for _, existing := range in {
		if existing == value {
			return append([]string(nil), in...)
		}
	}
	out := append([]string(nil), in...)
	return append(out, value)
}

// Propagate intersects a prior candidate with a new measurement candidate.
// The operation is commutative for the ranges themselves.  Provenance is the
// union of source observation IDs, while confidence is the least confident of
// the contributing evidence.  An empty intersection is retained as an explicit
// conflict rather than silently broadening or discarding evidence.
func Propagate(prior, measurement Candidate) Candidate {
	prior = prior.normalized()
	measurement = measurement.normalized()
	out := cloneCandidate(prior)
	if out.Stat == "" {
		out.Stat = measurement.Stat
	}
	if out.School == "" {
		out.School = measurement.School
	}
	if !out.Domain.valid() {
		out.Domain = measurement.Domain
	}
	if prior.Stat != "" && measurement.Stat != "" && prior.Stat != measurement.Stat {
		out.Conflict = true
		out.Constrained = true
		out.Ranges = nil
		out.Evidence = Evidence{Label: EvidenceConflict, Confidence: ConfidenceLow, Detail: fmt.Sprintf("cannot propagate %s evidence into %s candidate", measurement.Stat, prior.Stat)}
		return out.normalized()
	}
	if prior.School != "" && measurement.School != "" && prior.School != measurement.School {
		out.Conflict = true
		out.Constrained = true
		out.Ranges = nil
		out.Evidence = Evidence{Label: EvidenceConflict, Confidence: ConfidenceLow, Detail: fmt.Sprintf("cannot propagate %s evidence into %s candidate", measurement.School, prior.School)}
		return out.normalized()
	}

	if prior.Conflict {
		// Once inconsistent, later observations do not erase the conflict.  A
		// caller must reset or re-run with corrected snapshots/model assumptions.
		for _, id := range measurement.SourceObservations {
			out.SourceObservations = appendUniqueString(out.SourceObservations, id)
		}
		return out.normalized()
	}
	if !measurement.Informative && len(measurement.Ranges) > 0 {
		// A full-domain measurement is a consistency check, not new information.
		// It must not mark an unconstrained candidate as constrained or dilute
		// an existing informative candidate merely because a hit was insensitive
		// to the stat (normal hits are the common block example).
		out = cloneCandidate(prior)
		for _, id := range measurement.SourceObservations {
			out.SourceObservations = appendUniqueString(out.SourceObservations, id)
		}
		return out.normalized()
	}
	if !prior.Constrained {
		out = cloneCandidate(measurement)
		return out.normalized()
	}

	out.Ranges = IntersectRanges(out.Domain, prior.Ranges, measurement.Ranges)
	out.Constrained = true
	out.Informative = len(out.Ranges) > 0 && !rangesEqualApprox(out.Ranges, []Range{out.Domain})
	for _, id := range measurement.SourceObservations {
		out.SourceObservations = appendUniqueString(out.SourceObservations, id)
	}
	confidence := worstConfidence(prior.Evidence.Confidence, measurement.Evidence.Confidence)
	if len(out.Ranges) == 0 {
		out.Conflict = true
		out.Evidence = Evidence{
			Label:      EvidenceConflict,
			Confidence: ConfidenceLow,
			Detail:     fmt.Sprintf("prior %s and measurement %s have empty intersection", formatRanges(prior.Ranges), formatRanges(measurement.Ranges)),
		}
	} else {
		out.Evidence = Evidence{
			Label:      EvidenceDerived,
			Confidence: confidence,
			Detail:     "intersection of prior candidate and new direct-hit measurement",
		}
	}
	return out.normalized()
}
