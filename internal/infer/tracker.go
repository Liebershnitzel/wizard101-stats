package infer

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"wizoracle/internal/combat"
)

// SchoolBelief is the propagated hidden defensive state for one final damage
// school.  Final school matters because prisms change which target gear is
// evaluated in combat's pipeline.
type SchoolBelief struct {
	School     combat.School `json:"school"`
	Resist     Candidate     `json:"resist"`
	FlatResist Candidate     `json:"flat_resist"`
}

// TargetBelief is the propagated evidence state for one target identity.
// Block is target-wide, while percent and flat resist are school-indexed.
type TargetBelief struct {
	TargetID       string                         `json:"target_id"`
	Schools        map[combat.School]SchoolBelief `json:"schools,omitempty"`
	Block          Candidate                      `json:"block"`
	Evidence       Evidence                       `json:"evidence"`
	ObservationIDs []string                       `json:"observation_ids,omitempty"`
	Notes          []string                       `json:"notes,omitempty"`
}

func newSchoolBelief(school combat.School, bounds SearchBounds) SchoolBelief {
	return SchoolBelief{
		School:     school,
		Resist:     NewCandidate(HiddenResist, school, bounds.Resist),
		FlatResist: NewCandidate(HiddenFlatResist, school, bounds.FlatResist),
	}
}

func newTargetBelief(targetID string, bounds SearchBounds) TargetBelief {
	return TargetBelief{
		TargetID: targetID,
		Schools:  map[combat.School]SchoolBelief{},
		Block:    NewCandidate(HiddenBlock, "", bounds.Block),
		Evidence: Evidence{Label: EvidenceAssumed, Confidence: ConfidenceLow, Detail: "no direct-hit evidence recorded yet"},
	}
}

// Candidate returns a defensive copy of one propagated candidate.  School is
// required for resist and flat resist and ignored for target-wide block.
func (b TargetBelief) Candidate(stat HiddenStat, school combat.School) (Candidate, bool) {
	switch stat {
	case HiddenBlock:
		if b.Block.Stat == "" {
			return Candidate{}, false
		}
		return cloneCandidate(b.Block), true
	case HiddenResist:
		if belief, ok := b.Schools[school]; ok {
			return cloneCandidate(belief.Resist), true
		}
	case HiddenFlatResist:
		if belief, ok := b.Schools[school]; ok {
			return cloneCandidate(belief.FlatResist), true
		}
	}
	return Candidate{}, false
}

// Tracker is an inference ledger.  It is intentionally independent of server
// and memory packages: live integrations only need to translate their capture
// into Observation, call Record, and consume exported beliefs.
type Tracker struct {
	mu           sync.RWMutex
	opts         Options
	observations []Observation
	beliefs      map[string]*TargetBelief
}

// TrackerOption customizes a Tracker at construction.
type TrackerOption func(*Options)

// WithSearchBounds replaces the finite reverse-solver domains.
func WithSearchBounds(bounds SearchBounds) TrackerOption {
	return func(o *Options) { o.SearchBounds = bounds.normalized() }
}

// WithDamageTolerance sets fallback damage tolerance in damage units.  An
// explicit per-outcome Outcome.Tolerance takes precedence.
func WithDamageTolerance(tolerance float64) TrackerOption {
	return func(o *Options) {
		if tolerance >= 0 {
			o.DamageTolerance = tolerance
		}
	}
}

// WithBeliefEstimates controls whether hidden fields not currently being
// inverted are seeded from informative propagated candidates.  Disable it for
// strictly conditional analysis against only the values in each snapshot.
func WithBeliefEstimates(enabled bool) TrackerOption {
	return func(o *Options) { o.UseBeliefEstimates = enabled }
}

// WithOptions replaces all tracker options.
func WithOptions(options Options) TrackerOption {
	return func(o *Options) { *o = options.normalized() }
}

// NewTracker creates an empty inference ledger.
func NewTracker(options ...TrackerOption) *Tracker {
	opts := DefaultOptions()
	for _, apply := range options {
		apply(&opts)
	}
	opts = opts.normalized()
	return &Tracker{
		opts:    opts,
		beliefs: map[string]*TargetBelief{},
	}
}

func targetKey(id string) string { return strings.TrimSpace(id) }

func validateTargetForRecord(o Observation) error {
	if targetKey(o.State.Target.ParticipantID) == "" {
		return &ValidationError{Problems: []string{"state.target.participant_id is required when recording propagated evidence"}}
	}
	return nil
}

// applyBeliefEstimatesLocked seeds hidden placeholder values from informative
// posterior candidates.  The stat being numerically varied is overwritten by
// the reverse solver, so this primarily affects coupled unknowns (notably
// flat resist while solving percent resist, and vice versa).  The concrete
// values are visible in Prediction.Assumptions, making the order dependence
// auditable rather than implicit.
func (t *Tracker) applyBeliefEstimatesLocked(o Observation) Observation {
	out := cloneObservation(o)
	if !t.opts.UseBeliefEstimates {
		return out
	}
	belief, ok := t.beliefs[targetKey(out.State.Target.ParticipantID)]
	if !ok || belief == nil {
		return out
	}
	sp, c, target, rules := out.State.CombatInput()
	preliminary := combat.ForecastDirect(sp, c, target, rules)
	school := canonicalSchool(preliminary.FinalSchool)
	if school == "" {
		school = canonicalSchool(sp.School)
	}
	hidden := out.hiddenSet()
	applied := false
	if hidden[HiddenResist] {
		if schoolBelief, ok := belief.Schools[school]; ok {
			if estimate, ok := schoolBelief.Resist.Estimate(); ok {
				setHiddenStat(&target, HiddenResist, school, estimate)
				applied = true
			}
		}
	}
	if hidden[HiddenFlatResist] {
		if schoolBelief, ok := belief.Schools[school]; ok {
			if estimate, ok := schoolBelief.FlatResist.Estimate(); ok {
				setHiddenStat(&target, HiddenFlatResist, school, estimate)
				applied = true
			}
		}
	}
	if hidden[HiddenBlock] {
		if estimate, ok := belief.Block.Estimate(); ok {
			setHiddenStat(&target, HiddenBlock, school, estimate)
			applied = true
		}
	}
	if applied {
		out.State.Target.Target = target
		out.Notes = appendNote(out.Notes, "hidden assumptions seeded from current propagated beliefs; see prediction.assumptions")
	}
	return out
}

// Evaluate analyzes an observation in the context of current tracker beliefs
// but does not store it or propagate its constraints.
func (t *Tracker) Evaluate(observation Observation) (InferenceResult, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	normalized := normalizeObservation(observation)
	if err := ValidateObservation(normalized); err != nil {
		return InferenceResult{}, err
	}
	seeded := t.applyBeliefEstimatesLocked(normalized)
	return analyzeObservation(seeded, t.opts)
}

// Record analyzes, stores, and propagates one observation.  The result includes
// measurement-only candidates plus prior/posterior propagation ledgers.  The
// stored observation is a deep copy with its regenerated prediction; later
// caller-side mutation cannot rewrite history.
func (t *Tracker) Record(observation Observation) (InferenceResult, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	normalized := normalizeObservation(observation)
	if err := ValidateObservation(normalized); err != nil {
		return InferenceResult{}, err
	}
	if err := validateTargetForRecord(normalized); err != nil {
		return InferenceResult{}, err
	}
	seeded := t.applyBeliefEstimatesLocked(normalized)
	result, err := analyzeObservation(seeded, t.opts)
	if err != nil {
		return InferenceResult{}, err
	}
	result = cloneInferenceResult(result)
	t.observations = append(t.observations, cloneObservation(result.Observation))
	if result.Observation.Outcome.Hit {
		t.propagateLocked(&result)
	}
	return result, nil
}

func (t *Tracker) propagateLocked(result *InferenceResult) {
	targetID := targetKey(result.Observation.State.Target.ParticipantID)
	belief, ok := t.beliefs[targetID]
	if !ok || belief == nil {
		newBelief := newTargetBelief(targetID, t.opts.SearchBounds)
		belief = &newBelief
		t.beliefs[targetID] = belief
	}
	if belief.Schools == nil {
		belief.Schools = map[combat.School]SchoolBelief{}
	}
	belief.ObservationIDs = appendUniqueString(belief.ObservationIDs, result.Observation.ID)
	confidences := []Confidence{result.Evidence.Confidence}
	hasConflict := false

	for i := range result.Candidates {
		stat := &result.Candidates[i]
		measurement := cloneCandidate(stat.Measurement)
		var prior Candidate
		var posterior Candidate
		switch stat.Stat {
		case HiddenResist, HiddenFlatResist:
			school := stat.School
			schoolBelief, ok := belief.Schools[school]
			if !ok {
				schoolBelief = newSchoolBelief(school, t.opts.SearchBounds)
			}
			if stat.Stat == HiddenResist {
				prior = cloneCandidate(schoolBelief.Resist)
				posterior = Propagate(prior, measurement)
				schoolBelief.Resist = cloneCandidate(posterior)
			} else {
				prior = cloneCandidate(schoolBelief.FlatResist)
				posterior = Propagate(prior, measurement)
				schoolBelief.FlatResist = cloneCandidate(posterior)
			}
			belief.Schools[school] = schoolBelief
		case HiddenBlock:
			prior = cloneCandidate(belief.Block)
			posterior = Propagate(prior, measurement)
			belief.Block = cloneCandidate(posterior)
		default:
			continue
		}
		priorCopy := cloneCandidate(prior)
		posteriorCopy := cloneCandidate(posterior)
		stat.Prior = &priorCopy
		stat.Posterior = &posteriorCopy
		confidences = append(confidences, posterior.Evidence.Confidence)
		if posterior.Conflict {
			hasConflict = true
			belief.Notes = appendNote(belief.Notes, fmt.Sprintf("%s candidate conflict after observation %s", stat.Stat, result.Observation.ID))
		}
	}

	label := EvidenceDerived
	if hasConflict {
		label = EvidenceConflict
	}
	belief.Evidence = Evidence{
		Label:      label,
		Confidence: worstConfidence(confidences...),
		Detail:     "propagated direct-hit hidden-stat evidence",
	}
}

// Belief returns a deep copy of one target belief.
func (t *Tracker) Belief(targetID string) (TargetBelief, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	belief, ok := t.beliefs[targetKey(targetID)]
	if !ok || belief == nil {
		return TargetBelief{}, false
	}
	return cloneTargetBelief(*belief), true
}

// Beliefs returns all propagated target beliefs in deterministic target-ID order.
func (t *Tracker) Beliefs() []TargetBelief {
	t.mu.RLock()
	defer t.mu.RUnlock()
	keys := make([]string, 0, len(t.beliefs))
	for key := range t.beliefs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]TargetBelief, 0, len(keys))
	for _, key := range keys {
		out = append(out, cloneTargetBelief(*t.beliefs[key]))
	}
	return out
}

// Observations returns deep copies in insertion order.
func (t *Tracker) Observations() []Observation {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]Observation, len(t.observations))
	for i, observation := range t.observations {
		out[i] = cloneObservation(observation)
	}
	return out
}

// ResetTarget removes one target's propagated candidates but leaves the
// immutable observation ledger intact.
func (t *Tracker) ResetTarget(targetID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.beliefs, targetKey(targetID))
}

// Reset removes all propagated candidates while leaving observations intact.
func (t *Tracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.beliefs = map[string]*TargetBelief{}
}

// Options returns a copy of the tracker configuration.
func (t *Tracker) Options() Options {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.opts
}
