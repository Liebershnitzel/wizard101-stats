package infer

import (
	"fmt"
	"math"
	"strings"

	"wizoracle/internal/combat"
)

// ReverseHypothesis is one roll×critical explanation for an observed hit.  A
// variable-damage spell normally has several mutually exclusive hypotheses;
// their ranges are unioned for that observation rather than averaged.
type ReverseHypothesis struct {
	RollIndex        int     `json:"roll_index"`
	Roll             float64 `json:"roll"`
	Critical         bool    `json:"critical"`
	Range            Range   `json:"range"`
	DamageAtRangeMid float64 `json:"damage_at_range_mid"`
}

// StatCandidate is the inverse evidence for one hidden stat.  Measurement is
// the constraint from the current observation alone.  Prior and Posterior are
// populated by Tracker.Record when constraint propagation is applied.
type StatCandidate struct {
	Stat        HiddenStat          `json:"stat"`
	School      combat.School       `json:"school,omitempty"`
	Measurement Candidate           `json:"measurement"`
	Prior       *Candidate          `json:"prior,omitempty"`
	Posterior   *Candidate          `json:"posterior,omitempty"`
	Hypotheses  []ReverseHypothesis `json:"hypotheses,omitempty"`
	Evidence    Evidence            `json:"evidence"`
	Notes       []string            `json:"notes,omitempty"`
}

// InferenceResult is the complete, explainable output for one observation.
type InferenceResult struct {
	Observation Observation     `json:"observation"`
	FinalSchool combat.School   `json:"final_school"`
	Candidates  []StatCandidate `json:"candidates,omitempty"`
	Evidence    Evidence        `json:"evidence"`
	Notes       []string        `json:"notes,omitempty"`
}

type branchHypothesis struct {
	rollIndex int
	roll      float64
	critical  bool
}

func sameFloat(a, b float64) bool {
	scale := math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
	return math.Abs(a-b) <= 1e-7*scale
}

func lookupSchoolValue(values map[combat.School]float64, school combat.School, fallback float64) float64 {
	if len(values) == 0 {
		return fallback
	}
	if v, ok := values[school]; ok {
		return v
	}
	for k, v := range values {
		if strings.EqualFold(strings.TrimSpace(string(k)), strings.TrimSpace(string(school))) {
			return v
		}
	}
	return 0
}

func hiddenStatValue(t combat.Target, stat HiddenStat, school combat.School) float64 {
	switch stat {
	case HiddenResist:
		return lookupSchoolValue(t.ResistBySchool, school, t.Resist)
	case HiddenFlatResist:
		return lookupSchoolValue(t.FlatResistBySchool, school, t.FlatResist)
	case HiddenBlock:
		return t.Block
	default:
		return 0
	}
}

// setHiddenStat writes a school-specific defensive stat without changing the
// other schools.  Even when the input uses the compatibility scalar, inference
// writes the BySchool map because the scalar means "already selected value" in
// combat and cannot represent distinct beliefs for multiple schools.
func setHiddenStat(t *combat.Target, stat HiddenStat, school combat.School, x float64) {
	switch stat {
	case HiddenResist:
		if t.ResistBySchool == nil {
			t.ResistBySchool = map[combat.School]float64{}
		}
		t.ResistBySchool[school] = x
	case HiddenFlatResist:
		if t.FlatResistBySchool == nil {
			t.FlatResistBySchool = map[combat.School]float64{}
		}
		t.FlatResistBySchool[school] = x
	case HiddenBlock:
		t.Block = x
		if len(t.BlockBySchool) > 0 {
			t.BlockBySchool[school] = x
		}
	}
}

func hiddenPoint(t combat.Target, school combat.School) HiddenPoint {
	return HiddenPoint{
		School:     school,
		Resist:     hiddenStatValue(t, HiddenResist, school),
		FlatResist: hiddenStatValue(t, HiddenFlatResist, school),
		Block:      hiddenStatValue(t, HiddenBlock, school),
	}
}

// PrepareObservation returns a deep copy with a freshly generated direct-hit
// prediction.  The prediction is derived data; regenerating it prevents a JSON
// fixture or caller from accidentally linking a forecast to the wrong state.
func PrepareObservation(o Observation) (Observation, error) {
	out := normalizeObservation(o)
	if err := ValidateObservation(out); err != nil {
		return Observation{}, err
	}
	sp, c, t, rules := out.State.CombatInput()
	forecast := combat.ForecastDirect(sp, c, t, rules)
	school := canonicalSchool(forecast.FinalSchool)
	if school == "" {
		school = canonicalSchool(sp.School)
	}
	out.Prediction = Prediction{
		Model:       ModelDirectV1,
		Forecast:    cloneForecast(forecast),
		Assumptions: hiddenPoint(t, school),
		Evidence: Evidence{
			Label:      EvidenceDerived,
			Confidence: ConfidenceMedium,
			Detail:     "regenerated from immutable observation state with combat.ForecastDirect",
		},
	}
	return out, nil
}

func buildHypotheses(o Observation) []branchHypothesis {
	rolls := combat.BaseRolls(o.State.Spell.Min, o.State.Spell.Max)
	out := make([]branchHypothesis, 0, len(rolls)*2)
	for i, roll := range rolls {
		if o.Outcome.Roll != nil && !sameFloat(*o.Outcome.Roll, roll) {
			continue
		}
		for _, critical := range []bool{false, true} {
			if o.Outcome.Critical != nil && critical != *o.Outcome.Critical {
				continue
			}
			out = append(out, branchHypothesis{rollIndex: i, roll: roll, critical: critical})
		}
	}
	return out
}

func branchDamage(sp combat.Spell, c combat.Caster, target combat.Target, rules combat.Rules, hyp branchHypothesis) float64 {
	forecast := combat.ForecastDirect(sp, c, target, rules)
	for _, branch := range forecast.Branches {
		if branch.Critical == hyp.critical && sameFloat(branch.Roll, hyp.roll) {
			return branch.Damage
		}
	}
	return math.NaN()
}

func damageAtHidden(sp combat.Spell, c combat.Caster, target combat.Target, rules combat.Rules, school combat.School, stat HiddenStat, x float64, hyp branchHypothesis) float64 {
	t := cloneTarget(target)
	setHiddenStat(&t, stat, school, x)
	return branchDamage(sp, c, t, rules, hyp)
}

// invertMonotone finds the inclusive preimage of target±tolerance for a
// monotonically non-increasing scalar damage function.  The forward function
// is intentionally the complete combat forecast rather than a simplified
// algebraic subset, so aura/ward/prism/pierce ordering stays in one place.
func invertMonotone(fn func(float64) float64, domain Range, target, tolerance float64) (Range, bool) {
	if !domain.valid() || math.IsNaN(target) || math.IsInf(target, 0) {
		return Range{}, false
	}
	tolerance = math.Max(0, tolerance) + 1e-7
	lowTarget := target - tolerance
	highTarget := target + tolerance
	atMin := fn(domain.Min)
	atMax := fn(domain.Max)
	if math.IsNaN(atMin) || math.IsNaN(atMax) || math.IsInf(atMin, 0) || math.IsInf(atMax, 0) {
		return Range{}, false
	}
	// For a non-increasing function, atMin is the maximum output and atMax is
	// the minimum output.  If the entire domain lies outside the measurement
	// band, no inverse exists.
	if atMin < lowTarget || atMax > highTarget {
		return Range{}, false
	}

	lower := domain.Min
	if atMin > highTarget {
		lo, hi := domain.Min, domain.Max
		for i := 0; i < 64; i++ {
			mid := lo + (hi-lo)/2
			if fn(mid) <= highTarget {
				hi = mid
			} else {
				lo = mid
			}
		}
		lower = hi
	}

	upper := domain.Max
	if atMax < lowTarget {
		lo, hi := domain.Min, domain.Max
		for i := 0; i < 64; i++ {
			mid := lo + (hi-lo)/2
			if fn(mid) >= lowTarget {
				lo = mid
			} else {
				hi = mid
			}
		}
		upper = lo
	}

	if lower > upper {
		return Range{}, false
	}
	accepts := func(x float64) bool {
		v := fn(x)
		return !math.IsNaN(v) && v >= lowTarget && v <= highTarget
	}
	width := upper - lower
	probes := []float64{lower + width/2}
	if width > 0 {
		probes = append(probes,
			lower+width/4,
			lower+3*width/4,
			lower+width*1e-6,
			upper-width*1e-6,
		)
	}
	for _, probe := range probes {
		if probe >= lower && probe <= upper && accepts(probe) {
			return Range{Min: lower, Max: upper}, true
		}
	}
	return Range{}, false
}

func appendNote(notes []string, note string) []string {
	for _, existing := range notes {
		if existing == note {
			return notes
		}
	}
	return append(notes, note)
}

func measurementEvidence(o Observation, stat HiddenStat, measurement Candidate, hypothesisCount int, input Evidence) Evidence {
	if len(measurement.Ranges) == 0 {
		return Evidence{
			Label:      EvidenceConflict,
			Confidence: ConfidenceLow,
			Detail:     "no configured hidden-stat value reproduces the observed direct hit",
		}
	}
	if !measurement.Informative {
		return Evidence{
			Label:      EvidenceAssumed,
			Confidence: ConfidenceLow,
			Detail:     "observation does not deterministically narrow this stat",
		}
	}

	confidence := ConfidenceHigh
	detail := "single direct-hit inverse constraint"
	if hypothesisCount > 1 {
		confidence = ConfidenceMedium
		detail = "inverse constraint is a union over finite roll/critical hypotheses"
	}
	if domainWidth := measurement.Domain.width(); domainWidth > 0 {
		coverage := measurement.Width() / domainWidth
		if coverage > 0.5 {
			confidence = ConfidenceLow
			detail = "inverse constraint is broad relative to the configured search domain"
		} else if coverage > 0.15 && confidenceRank(confidence) > confidenceRank(ConfidenceMedium) {
			confidence = ConfidenceMedium
			detail = "inverse constraint is correct but only moderately precise relative to the configured search domain"
		}
	}
	hidden := o.hiddenSet()
	if hidden[HiddenResist] && hidden[HiddenFlatResist] && (stat == HiddenResist || stat == HiddenFlatResist) {
		confidence = ConfidenceLow
		detail = "marginal inverse constraint; percent and flat resist are not jointly identifiable from one hit"
	}
	if stat == HiddenBlock && (hidden[HiddenResist] || hidden[HiddenFlatResist]) {
		confidence = ConfidenceLow
		detail = "block inversion is conditional on hidden percent/flat defensive assumptions"
	}
	criticalBranchPossible := o.Outcome.Critical == nil || *o.Outcome.Critical
	if (stat == HiddenResist || stat == HiddenFlatResist) && hidden[HiddenBlock] && criticalBranchPossible {
		confidence = ConfidenceLow
		detail = "defensive inversion is conditional on hidden block for critical-branch hypotheses"
	}
	if o.Outcome.Damage <= math.Max(o.Outcome.Tolerance, 0) {
		confidence = ConfidenceLow
		detail = "zero/near-zero damage is weak evidence because pipeline clamps create a broad preimage"
	}
	if stat == HiddenBlock && (o.Outcome.Critical == nil || !*o.Outcome.Critical) {
		confidence = ConfidenceLow
		detail = "block is not deterministically constrained by a non-critical/normal damage value"
	}
	if stat == HiddenBlock && o.Outcome.Critical != nil && *o.Outcome.Critical && o.State.Caster.Critical <= 0 {
		confidence = ConfidenceLow
		detail = "critical block inversion is questionable because the caster snapshot has zero critical rating"
	}
	if confidenceRank(input.Confidence) < confidenceRank(confidence) {
		confidence = input.Confidence
	}
	return Evidence{Label: EvidenceDerived, Confidence: confidence, Detail: detail}
}

func analyzeStat(o Observation, stat HiddenStat, school combat.School, hypotheses []branchHypothesis, opts Options, input Evidence) StatCandidate {
	sp, c, target, rules := o.State.CombatInput()
	domain, _ := opts.SearchBounds.forStat(stat)
	candidateSchool := school
	if stat == HiddenBlock {
		// Block rating is target-wide even when the evidence came from one
		// particular damage school.
		candidateSchool = ""
	}
	measurement := NewCandidate(stat, candidateSchool, domain)
	measurement.Ranges = nil
	measurement.Constrained = true
	measurement.SourceObservations = []string{o.ID}

	out := StatCandidate{Stat: stat, School: candidateSchool}
	tolerance := o.Outcome.Tolerance
	if tolerance == 0 {
		tolerance = opts.DamageTolerance
	}
	for _, hyp := range hypotheses {
		fn := func(x float64) float64 {
			return damageAtHidden(sp, c, target, rules, school, stat, x, hyp)
		}
		r, ok := invertMonotone(fn, domain, o.Outcome.Damage, tolerance)
		if !ok {
			continue
		}
		measurement.Ranges = UnionRanges(domain, measurement.Ranges, []Range{r})
		mid := r.Min + r.width()/2
		out.Hypotheses = append(out.Hypotheses, ReverseHypothesis{
			RollIndex:        hyp.rollIndex,
			Roll:             hyp.roll,
			Critical:         hyp.critical,
			Range:            r,
			DamageAtRangeMid: damageAtHidden(sp, c, target, rules, school, stat, mid, hyp),
		})
	}
	measurement = measurement.normalized()
	if len(measurement.Ranges) == 0 {
		measurement.Conflict = true
	}
	measurement.Evidence = measurementEvidence(o, stat, measurement, len(out.Hypotheses), input)
	out.Measurement = measurement
	out.Evidence = measurement.Evidence

	if len(out.Hypotheses) == 0 {
		out.Notes = appendNote(out.Notes, "measurement is inconsistent with the combat model, snapshots, or configured search bounds")
	}
	if !measurement.Informative && len(measurement.Ranges) > 0 {
		out.Notes = appendNote(out.Notes, "measurement covers the full configured domain")
	}
	return out
}

func analyzePreparedObservation(o Observation, opts Options) InferenceResult {
	input := inputEvidence(o)
	school := canonicalSchool(o.Prediction.Forecast.FinalSchool)
	if school == "" {
		school = canonicalSchool(o.State.Spell.School)
	}
	result := InferenceResult{
		Observation: cloneObservation(o),
		FinalSchool: school,
		Evidence: Evidence{
			Label:      EvidenceDerived,
			Confidence: input.Confidence,
			Detail:     "direct-hit inverse analysis",
		},
	}
	if o.Outcome.FinalSchool != "" && canonicalSchool(o.Outcome.FinalSchool) != school {
		result.Notes = appendNote(result.Notes, fmt.Sprintf("witnessed final school %s differs from model final school %s", o.Outcome.FinalSchool, school))
		result.Evidence.Confidence = worstConfidence(result.Evidence.Confidence, ConfidenceLow)
	}
	if !o.Outcome.Hit {
		result.Evidence = Evidence{
			Label:      EvidenceObserved,
			Confidence: input.Confidence,
			Detail:     "fizzle/miss carries no direct-damage constraint",
		}
		result.Notes = appendNote(result.Notes, "non-hit outcomes are recorded but not reverse-solved")
		return result
	}

	hypotheses := buildHypotheses(o)
	if len(hypotheses) == 0 {
		for _, stat := range o.HiddenStats() {
			domain, _ := opts.SearchBounds.forStat(stat)
			measurement := NewCandidate(stat, school, domain)
			measurement.Ranges = nil
			measurement.Constrained = true
			measurement.Conflict = true
			measurement.SourceObservations = []string{o.ID}
			measurement.Evidence = Evidence{Label: EvidenceConflict, Confidence: ConfidenceLow, Detail: "outcome roll/critical filters do not match any finite direct-damage branch"}
			result.Candidates = append(result.Candidates, StatCandidate{
				Stat: stat, School: school, Measurement: measurement,
				Evidence: measurement.Evidence,
				Notes:    []string{"check optional outcome.roll; it must be one of the spell's finite base rolls"},
			})
		}
		result.Evidence = Evidence{Label: EvidenceConflict, Confidence: ConfidenceLow, Detail: "no finite branch hypothesis remains"}
		return result
	}

	if o.Outcome.Roll == nil && len(combat.BaseRolls(o.State.Spell.Min, o.State.Spell.Max)) > 1 {
		result.Notes = appendNote(result.Notes, "base roll was not witnessed; candidate is a union over the finite roll lattice")
	}
	if o.Outcome.Critical == nil {
		result.Notes = appendNote(result.Notes, "critical outcome was not witnessed; normal and critical branches are both considered")
	}
	if o.Outcome.Damage == 0 {
		result.Notes = appendNote(result.Notes, "zero damage can be produced by defensive clamps and usually yields only tail constraints")
	}
	hidden := o.hiddenSet()
	if hidden[HiddenResist] && hidden[HiddenFlatResist] {
		result.Notes = appendNote(result.Notes, "percent resist and flat resist are coupled; reported ranges are marginal conditional constraints, not a joint two-dimensional solution")
	}

	confidences := []Confidence{input.Confidence}
	label := EvidenceDerived
	for _, stat := range o.HiddenStats() {
		candidate := analyzeStat(o, stat, school, hypotheses, opts, input)
		result.Candidates = append(result.Candidates, candidate)
		confidences = append(confidences, candidate.Evidence.Confidence)
		if candidate.Evidence.Label == EvidenceConflict {
			label = EvidenceConflict
		}
		for _, note := range candidate.Notes {
			result.Notes = appendNote(result.Notes, note)
		}
	}
	result.Evidence = Evidence{
		Label:      label,
		Confidence: worstConfidence(confidences...),
		Detail:     "least confident inverse candidate in this observation",
	}
	return result
}

func analyzeObservation(observation Observation, opts Options) (InferenceResult, error) {
	opts = opts.normalized()
	if err := opts.SearchBounds.validate(); err != nil {
		return InferenceResult{}, err
	}
	prepared, err := PrepareObservation(observation)
	if err != nil {
		return InferenceResult{}, err
	}
	return analyzePreparedObservation(prepared, opts), nil
}

// Analyze reverse-solves one observation without retaining or propagating any
// state.  It uses exactly the target values in the snapshot as assumptions for
// hidden fields other than the one currently being inverted.
func Analyze(observation Observation) (InferenceResult, error) {
	return analyzeObservation(observation, DefaultOptions())
}

// AnalyzeWithOptions is the pure/stateless form of analysis with explicit
// search bounds and damage tolerance.  UseBeliefEstimates is intentionally
// irrelevant here because no prior tracker belief is available.
func AnalyzeWithOptions(observation Observation, options Options) (InferenceResult, error) {
	return analyzeObservation(observation, options.normalized())
}
