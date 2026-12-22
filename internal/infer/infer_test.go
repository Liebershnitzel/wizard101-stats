package infer

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"

	"wizoracle/internal/combat"
)

func boolPtr(v bool) *bool        { return &v }
func floatPtr(v float64) *float64 { return &v }
func fixedTestSpell(base float64) combat.Spell {
	return combat.Spell{Name: "test bolt", School: combat.SchoolFire, Min: base, Max: base, Accuracy: 100}
}

func testObservation(id string, sp combat.Spell, caster combat.Caster, target combat.Target, outcome Outcome, hidden ...HiddenStat) Observation {
	return Observation{
		ID: id,
		State: StateSnapshot{
			Spell:  SpellSnapshot{Spell: sp},
			Caster: CasterSnapshot{Caster: caster, ParticipantID: "caster-1"},
			Target: TargetSnapshot{Target: target, ParticipantID: "target-1"},
			Rules:  combat.DefaultRules(),
		},
		Hidden:  hidden,
		Outcome: outcome,
	}
}

func hitOutcome(damage float64, critical bool) Outcome {
	return Outcome{Hit: true, Damage: damage, Critical: boolPtr(critical)}
}

func branchDamageForTest(sp combat.Spell, c combat.Caster, target combat.Target, roll float64, critical bool) float64 {
	forecast := combat.ForecastDirect(sp, c, target, combat.DefaultRules())
	for _, branch := range forecast.Branches {
		if branch.Critical == critical && math.Abs(branch.Roll-roll) < 1e-9 {
			return branch.Damage
		}
	}
	return math.NaN()
}

func statCandidateForTest(t *testing.T, result InferenceResult, stat HiddenStat) StatCandidate {
	t.Helper()
	for _, candidate := range result.Candidates {
		if candidate.Stat == stat {
			return candidate
		}
	}
	t.Fatalf("stat candidate %s missing from %+v", stat, result.Candidates)
	return StatCandidate{}
}

func TestAnalyzeFixedHitReverseSolvesResist(t *testing.T) {
	sp := fixedTestSpell(100)
	actual := combat.Target{Resist: 40}
	damage := branchDamageForTest(sp, combat.Caster{}, actual, 100, false)
	if damage != 60 {
		t.Fatalf("test setup damage = %.9g, want 60", damage)
	}
	obs := testObservation("resist-fixed", sp, combat.Caster{}, combat.Target{}, hitOutcome(damage, false), HiddenResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenResist)
	if len(candidate.Hypotheses) != 1 {
		t.Fatalf("got %d hypotheses, want one fixed-roll non-critical hypothesis: %+v", len(candidate.Hypotheses), candidate.Hypotheses)
	}
	if !candidate.Measurement.Contains(40) {
		t.Fatalf("candidate ranges %s do not contain actual resist 40", formatRanges(candidate.Measurement.Ranges))
	}
	if width := candidate.Measurement.Width(); width > 1.01 {
		t.Fatalf("fixed integer hit should localize resist to about one stat point, width %.12g ranges %s", width, formatRanges(candidate.Measurement.Ranges))
	}
	if candidate.Measurement.Evidence.Label != EvidenceDerived {
		t.Fatalf("evidence label %q", candidate.Measurement.Evidence.Label)
	}
	if result.Observation.Prediction.Model != ModelDirectV1 {
		t.Fatalf("prediction was not linked/regenerated: %+v", result.Observation.Prediction)
	}
}

func TestAnalyzeFixedHitReverseSolvesFlatResist(t *testing.T) {
	sp := fixedTestSpell(100)
	actual := combat.Target{FlatResist: 10}
	damage := branchDamageForTest(sp, combat.Caster{}, actual, 100, false)
	if damage != 90 {
		t.Fatalf("test setup damage = %.9g, want 90", damage)
	}
	obs := testObservation("flat-fixed", sp, combat.Caster{}, combat.Target{}, hitOutcome(damage, false), HiddenFlatResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenFlatResist)
	if !candidate.Measurement.Contains(10) {
		t.Fatalf("candidate ranges %s do not contain actual flat resist 10", formatRanges(candidate.Measurement.Ranges))
	}
	if width := candidate.Measurement.Width(); width > 1.01 {
		t.Fatalf("fixed integer hit should localize flat resist to about one damage point, width %.12g ranges %s", width, formatRanges(candidate.Measurement.Ranges))
	}
}

func TestAnalyzeCriticalHitReverseSolvesBlock(t *testing.T) {
	sp := fixedTestSpell(100)
	caster := combat.Caster{Level: 100, Critical: 300}
	actual := combat.Target{Level: 100, Block: 100}
	damage := branchDamageForTest(sp, caster, actual, 100, true)
	if damage != 150 {
		t.Fatalf("test setup critical damage = %.9g, want 150", damage)
	}
	obs := testObservation("block-critical", sp, caster, combat.Target{Level: 100}, hitOutcome(damage, true), HiddenBlock)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenBlock)
	if candidate.Measurement.School != "" {
		t.Fatalf("block candidate should be target-wide, got school %q", candidate.Measurement.School)
	}
	if !candidate.Measurement.Contains(100) {
		t.Fatalf("candidate ranges %s do not contain actual block 100", formatRanges(candidate.Measurement.Ranges))
	}
	if width := candidate.Measurement.Width(); width > 5 {
		t.Fatalf("critical fixed hit should narrowly constrain block, width %.12g ranges %s", width, formatRanges(candidate.Measurement.Ranges))
	}
}

func TestVariableRollProducesUnionOfHypotheses(t *testing.T) {
	sp := combat.Spell{Name: "variable", School: combat.SchoolFire, Min: 100, Max: 200, Accuracy: 100}
	actual := combat.Target{Resist: 30}
	damage := branchDamageForTest(sp, combat.Caster{}, actual, 150, false)
	if damage != 105 {
		t.Fatalf("test setup damage = %.9g, want 105", damage)
	}
	obs := testObservation("resist-variable", sp, combat.Caster{}, combat.Target{}, hitOutcome(damage, false), HiddenResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenResist)
	if len(candidate.Hypotheses) < 2 {
		t.Fatalf("variable roll should produce multiple inverse hypotheses: %+v", candidate.Hypotheses)
	}
	if !candidate.Measurement.Contains(30) {
		t.Fatalf("union %s does not contain actual resist 30", formatRanges(candidate.Measurement.Ranges))
	}
	if candidate.Measurement.Evidence.Confidence != ConfidenceMedium {
		t.Fatalf("roll ambiguity evidence confidence %q, want medium", candidate.Measurement.Evidence.Confidence)
	}
}

func TestRecordPropagatesIntersectingConstraints(t *testing.T) {
	sp := combat.Spell{Name: "variable", School: combat.SchoolFire, Min: 100, Max: 200, Accuracy: 100}
	actual := combat.Target{Resist: 30}
	unknownDamage := branchDamageForTest(sp, combat.Caster{}, actual, 150, false)
	first := testObservation("propagate-wide", sp, combat.Caster{}, combat.Target{}, hitOutcome(unknownDamage, false), HiddenResist)
	tracker := NewTracker()
	firstResult, err := tracker.Record(first)
	if err != nil {
		t.Fatalf("Record first: %v", err)
	}
	firstWidth := statCandidateForTest(t, firstResult, HiddenResist).Posterior.Width()

	knownRoll := 150.0
	secondOutcome := hitOutcome(unknownDamage, false)
	secondOutcome.Roll = &knownRoll
	second := testObservation("propagate-roll-known", sp, combat.Caster{}, combat.Target{}, secondOutcome, HiddenResist)
	secondResult, err := tracker.Record(second)
	if err != nil {
		t.Fatalf("Record second: %v", err)
	}
	posterior := statCandidateForTest(t, secondResult, HiddenResist).Posterior
	if posterior == nil || !posterior.Contains(30) {
		t.Fatalf("posterior does not contain actual resist: %+v", posterior)
	}
	if posterior.Width() >= firstWidth {
		t.Fatalf("known-roll evidence did not narrow union: first %.12g second %.12g", firstWidth, posterior.Width())
	}
	belief, ok := tracker.Belief("target-1")
	if !ok {
		t.Fatal("target belief missing")
	}
	fire := belief.Schools[combat.SchoolFire]
	if !fire.Resist.Contains(30) {
		t.Fatalf("belief resist %s does not contain 30", formatRanges(fire.Resist.Ranges))
	}
	if len(fire.Resist.SourceObservations) != 2 {
		t.Fatalf("source observations = %+v, want two", fire.Resist.SourceObservations)
	}
}

func TestRecordRetainsExplicitConflict(t *testing.T) {
	sp := fixedTestSpell(100)
	tracker := NewTracker()
	high := testObservation("conflict-low-resist", sp, combat.Caster{}, combat.Target{}, hitOutcome(90, false), HiddenResist)
	low := testObservation("conflict-high-resist", sp, combat.Caster{}, combat.Target{}, hitOutcome(10, false), HiddenResist)
	if _, err := tracker.Record(high); err != nil {
		t.Fatalf("Record high-damage observation: %v", err)
	}
	result, err := tracker.Record(low)
	if err != nil {
		t.Fatalf("Record conflicting observation: %v", err)
	}
	posterior := statCandidateForTest(t, result, HiddenResist).Posterior
	if posterior == nil || !posterior.Conflict {
		t.Fatalf("posterior should be explicit conflict: %+v", posterior)
	}
	if len(posterior.Ranges) != 0 {
		t.Fatalf("conflicting posterior should have empty ranges: %+v", posterior.Ranges)
	}
	belief, _ := tracker.Belief("target-1")
	if belief.Evidence.Label != EvidenceConflict {
		t.Fatalf("belief evidence label %q, want conflict", belief.Evidence.Label)
	}
}

func TestCoupledResistAndFlatAreLabelledLowConfidence(t *testing.T) {
	sp := fixedTestSpell(100)
	actual := combat.Target{Resist: 40}
	damage := branchDamageForTest(sp, combat.Caster{}, actual, 100, false)
	obs := testObservation("joint-ambiguity", sp, combat.Caster{}, combat.Target{}, hitOutcome(damage, false), HiddenResist, HiddenFlatResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	resist := statCandidateForTest(t, result, HiddenResist)
	flat := statCandidateForTest(t, result, HiddenFlatResist)
	if !resist.Measurement.Contains(40) || !flat.Measurement.Contains(40) {
		t.Fatalf("marginal inverse ranges unexpected resist=%s flat=%s", formatRanges(resist.Measurement.Ranges), formatRanges(flat.Measurement.Ranges))
	}
	if resist.Evidence.Confidence != ConfidenceLow || flat.Evidence.Confidence != ConfidenceLow {
		t.Fatalf("coupled stats should be low confidence resist=%q flat=%q", resist.Evidence.Confidence, flat.Evidence.Confidence)
	}
	joined := strings.Join(result.Notes, "\n")
	if !strings.Contains(joined, "not a joint two-dimensional solution") {
		t.Fatalf("missing joint non-identifiability note: %s", joined)
	}
}

func TestFizzleIsRecordedButNotReverseSolved(t *testing.T) {
	sp := fixedTestSpell(100)
	obs := testObservation("fizzle", sp, combat.Caster{}, combat.Target{}, Outcome{Hit: false}, HiddenResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Candidates) != 0 {
		t.Fatalf("fizzle unexpectedly produced candidates: %+v", result.Candidates)
	}
	if result.Evidence.Label != EvidenceObserved {
		t.Fatalf("fizzle evidence label %q", result.Evidence.Label)
	}
}

func TestPrismAssignsInferenceToFinalSchool(t *testing.T) {
	sp := fixedTestSpell(100)
	prism := combat.Effect{Name: "fire prism", Kind: combat.Prism, School: combat.SchoolFire, ConvertTo: combat.SchoolIce}
	actual := combat.Target{
		Effects:        []combat.Effect{prism},
		ResistBySchool: map[combat.School]float64{combat.SchoolIce: 50},
	}
	damage := branchDamageForTest(sp, combat.Caster{}, actual, 100, false)
	hiddenTarget := combat.Target{Effects: []combat.Effect{prism}}
	obs := testObservation("prism-final-school", sp, combat.Caster{}, hiddenTarget, hitOutcome(damage, false), HiddenResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.FinalSchool != combat.SchoolIce {
		t.Fatalf("final school %q, want Ice", result.FinalSchool)
	}
	candidate := statCandidateForTest(t, result, HiddenResist)
	if candidate.Measurement.School != combat.SchoolIce || !candidate.Measurement.Contains(50) {
		t.Fatalf("bad prism candidate school=%q ranges=%s", candidate.Measurement.School, formatRanges(candidate.Measurement.Ranges))
	}
	effects := obs.State.Effects()
	if len(effects.Target) != 1 || effects.Target[0].ConvertTo != combat.SchoolIce {
		t.Fatalf("effect snapshot accessor did not preserve prism: %+v", effects)
	}
}

func TestValidationErrors(t *testing.T) {
	obs := testObservation("", fixedTestSpell(100), combat.Caster{}, combat.Target{}, hitOutcome(-1, false), HiddenResist)
	err := ValidateObservation(obs)
	if err == nil || !errors.Is(err, ErrInvalidObservation) {
		t.Fatalf("ValidateObservation error = %v", err)
	}
	var validation *ValidationError
	if !errors.As(err, &validation) || len(validation.Problems) < 2 {
		t.Fatalf("expected collected validation problems, got %+v", err)
	}

	obs.ID = "bad-type"
	obs.Outcome.Damage = 1
	obs.State.Spell.Type = combat.SpellDrain
	if err := ValidateObservation(obs); err == nil || !strings.Contains(err.Error(), "direct damage") {
		t.Fatalf("unsupported spell type was not rejected: %v", err)
	}
}

func TestNormalHitDoesNotNarrowBlock(t *testing.T) {
	sp := fixedTestSpell(100)
	caster := combat.Caster{Level: 100, Critical: 300}
	obs := testObservation("normal-block", sp, caster, combat.Target{Level: 100}, hitOutcome(100, false), HiddenBlock)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenBlock)
	if candidate.Measurement.Informative {
		t.Fatalf("normal hit should not narrow block: %+v", candidate.Measurement)
	}
	if candidate.Measurement.Evidence.Label != EvidenceAssumed || candidate.Measurement.Evidence.Confidence != ConfidenceLow {
		t.Fatalf("uninformative block evidence = %+v", candidate.Measurement.Evidence)
	}
}

func TestPierceCreatesPlateauInResistPreimage(t *testing.T) {
	sp := fixedTestSpell(100)
	caster := combat.Caster{Pierce: 50}
	actual := combat.Target{Resist: 20}
	damage := branchDamageForTest(sp, caster, actual, 100, false)
	if damage != 100 {
		t.Fatalf("fully pierced resist test setup damage = %.9g, want 100", damage)
	}
	obs := testObservation("pierce-plateau", sp, caster, combat.Target{}, hitOutcome(damage, false), HiddenResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenResist)
	if !candidate.Measurement.Contains(20) || !candidate.Measurement.Contains(50) {
		t.Fatalf("pierce plateau %s should include raw resist 20 through 50", formatRanges(candidate.Measurement.Ranges))
	}
	if candidate.Measurement.Width() < 40 {
		t.Fatalf("pierce plateau should be broad, got width %.12g ranges %s", candidate.Measurement.Width(), formatRanges(candidate.Measurement.Ranges))
	}
	if candidate.Measurement.Evidence.Confidence == ConfidenceHigh {
		t.Fatalf("broad plateau should not be high confidence: %+v", candidate.Measurement.Evidence)
	}
}

func TestNegativeResistReverseSolvesVulnerability(t *testing.T) {
	sp := fixedTestSpell(100)
	actual := combat.Target{Resist: -25}
	damage := branchDamageForTest(sp, combat.Caster{}, actual, 100, false)
	if damage != 125 {
		t.Fatalf("negative resist test setup damage = %.9g, want 125", damage)
	}
	obs := testObservation("negative-resist", sp, combat.Caster{}, combat.Target{}, hitOutcome(damage, false), HiddenResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenResist)
	if !candidate.Measurement.Contains(-25) {
		t.Fatalf("negative-resist candidate %s does not contain -25", formatRanges(candidate.Measurement.Ranges))
	}
}

func TestCustomSearchBoundsCanExposeOutOfDomainConflict(t *testing.T) {
	sp := fixedTestSpell(100)
	obs := testObservation("narrow-domain", sp, combat.Caster{}, combat.Target{}, hitOutcome(60, false), HiddenResist)
	options := DefaultOptions()
	options.SearchBounds.Resist = Range{Min: 0, Max: 20}
	result, err := AnalyzeWithOptions(obs, options)
	if err != nil {
		t.Fatalf("AnalyzeWithOptions: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenResist)
	if !candidate.Measurement.Conflict || len(candidate.Measurement.Ranges) != 0 {
		t.Fatalf("out-of-domain observation should conflict: %+v", candidate.Measurement)
	}
}

func TestUninformativeNormalHitDoesNotDiluteLaterBlockEvidence(t *testing.T) {
	sp := fixedTestSpell(100)
	caster := combat.Caster{Level: 100, Critical: 300}
	target := combat.Target{Level: 100}
	tracker := NewTracker()
	normalObs := testObservation("block-normal-first", sp, caster, target, hitOutcome(100, false), HiddenBlock)
	if _, err := tracker.Record(normalObs); err != nil {
		t.Fatalf("Record normal: %v", err)
	}
	criticalObs := testObservation("block-critical-second", sp, caster, target, hitOutcome(150, true), HiddenBlock)
	result, err := tracker.Record(criticalObs)
	if err != nil {
		t.Fatalf("Record critical: %v", err)
	}
	posterior := statCandidateForTest(t, result, HiddenBlock).Posterior
	if posterior == nil || !posterior.Contains(100) {
		t.Fatalf("posterior does not contain expected block 100: %+v", posterior)
	}
	// The fixture-style inputs are unlabelled and therefore medium, but they
	// must not become low merely because the first normal hit was insensitive.
	if posterior.Evidence.Confidence != ConfidenceMedium {
		t.Fatalf("posterior confidence %q, want medium", posterior.Evidence.Confidence)
	}
}

func TestTargetBeliefCandidateAccessor(t *testing.T) {
	sp := fixedTestSpell(100)
	tracker := NewTracker()
	obs := testObservation("accessor-hit", sp, combat.Caster{}, combat.Target{}, hitOutcome(60, false), HiddenResist)
	if _, err := tracker.Record(obs); err != nil {
		t.Fatalf("Record: %v", err)
	}
	belief, ok := tracker.Belief("target-1")
	if !ok {
		t.Fatal("belief missing")
	}
	candidate, ok := belief.Candidate(HiddenResist, combat.SchoolFire)
	if !ok || !candidate.Contains(40) {
		t.Fatalf("Candidate accessor = %+v, %v", candidate, ok)
	}
	candidate.Ranges[0].Min = -999
	again, _ := belief.Candidate(HiddenResist, combat.SchoolFire)
	if again.Ranges[0].Min == -999 {
		t.Fatal("Candidate accessor returned aliased ranges")
	}
}

func TestOptInBeliefEstimatesAreVisibleInPredictionAssumptions(t *testing.T) {
	sp := fixedTestSpell(100)
	caster := combat.Caster{Level: 100, Critical: 300}
	target := combat.Target{Level: 100}
	tracker := NewTracker(WithBeliefEstimates(true))
	first := testObservation("seed-block-first", sp, caster, target, hitOutcome(150, true), HiddenBlock)
	if _, err := tracker.Record(first); err != nil {
		t.Fatalf("Record first: %v", err)
	}
	second := testObservation("seed-block-second", sp, caster, target, hitOutcome(150, true), HiddenBlock)
	result, err := tracker.Evaluate(second)
	if err != nil {
		t.Fatalf("Evaluate second: %v", err)
	}
	assumed := result.Observation.Prediction.Assumptions.Block
	if assumed < 90 || assumed > 110 {
		t.Fatalf("block assumption %.12g was not seeded near inferred value 100", assumed)
	}
	if !strings.Contains(strings.Join(result.Observation.Notes, "\n"), "seeded from current propagated beliefs") {
		t.Fatalf("seeded assumption was not audited in notes: %+v", result.Observation.Notes)
	}
}

func TestContinuousRoundingModeIntersectsNarrowInverseIntervals(t *testing.T) {
	rules := combat.DefaultRules()
	rules.Rounding = combat.RoundingPolicy{Mode: combat.RoundNone, Quantum: 1, EachStep: false}
	tracker := NewTracker()
	for i, base := range []float64{100, 200} {
		sp := fixedTestSpell(base)
		actual := combat.Target{Resist: 40}
		damage := branchDamageForTest(sp, combat.Caster{}, actual, base, false)
		// branchDamageForTest intentionally uses default rules only for simple
		// fixtures, so calculate this continuous-rules value directly here.
		forecast := combat.ForecastDirect(sp, combat.Caster{}, actual, rules)
		for _, branch := range forecast.Branches {
			if !branch.Critical {
				damage = branch.Damage
			}
		}
		obs := testObservation(fmt.Sprintf("continuous-%d", i), sp, combat.Caster{}, combat.Target{}, hitOutcome(damage, false), HiddenResist)
		obs.State.Rules = rules
		result, err := tracker.Record(obs)
		if err != nil {
			t.Fatalf("Record continuous observation %d: %v", i, err)
		}
		posterior := statCandidateForTest(t, result, HiddenResist).Posterior
		if posterior == nil || posterior.Conflict || !posterior.Contains(40) {
			t.Fatalf("continuous posterior after observation %d: %+v", i, posterior)
		}
	}
}

func TestSchoolBeliefsRemainIndependentAndSchoolNamesAreCanonical(t *testing.T) {
	tracker := NewTracker()
	for _, tc := range []struct {
		id     string
		school combat.School
		resist float64
		damage float64
	}{
		{id: "fire-hit", school: combat.SchoolFire, resist: 40, damage: 60},
		{id: "ice-hit", school: combat.SchoolIce, resist: 60, damage: 40},
	} {
		sp := combat.Spell{Name: tc.id, School: tc.school, Min: 100, Max: 100, Accuracy: 100}
		obs := testObservation(tc.id, sp, combat.Caster{}, combat.Target{}, hitOutcome(tc.damage, false), HiddenResist)
		if _, err := tracker.Record(obs); err != nil {
			t.Fatalf("Record %s: %v", tc.id, err)
		}
	}
	belief, ok := tracker.Belief("target-1")
	if !ok {
		t.Fatal("belief missing")
	}
	if !belief.Schools[combat.SchoolFire].Resist.Contains(40) || !belief.Schools[combat.SchoolIce].Resist.Contains(60) {
		t.Fatalf("school beliefs incorrect: %+v", belief.Schools)
	}

	// A lower-case fire spelling uses the same canonical Fire bucket rather
	// than splitting evidence into a separate school key.
	sp := combat.Spell{Name: "lowercase", School: " fire ", Min: 100, Max: 100, Accuracy: 100}
	obs := testObservation("fire-lowercase", sp, combat.Caster{}, combat.Target{}, hitOutcome(60, false), HiddenResist)
	result, err := tracker.Record(obs)
	if err != nil {
		t.Fatalf("Record lowercase: %v", err)
	}
	if result.FinalSchool != combat.SchoolFire {
		t.Fatalf("canonical final school %q", result.FinalSchool)
	}
	belief, _ = tracker.Belief("target-1")
	if len(belief.Schools) != 2 {
		t.Fatalf("lowercase school split belief buckets: %+v", belief.Schools)
	}
}

func TestRangeUnionIntersectionAndPropagateAPI(t *testing.T) {
	domain := Range{Min: 0, Max: 100}
	union := UnionRanges(domain,
		[]Range{{Min: 10, Max: 20}, {Min: 50, Max: 60}},
		[]Range{{Min: 18, Max: 30}, {Min: 70, Max: 80}},
	)
	if len(union) != 3 || union[0] != (Range{Min: 10, Max: 30}) {
		t.Fatalf("bad union %+v", union)
	}
	intersection := IntersectRanges(domain, union, []Range{{Min: 15, Max: 55}})
	if len(intersection) != 2 || intersection[0] != (Range{Min: 15, Max: 30}) || intersection[1] != (Range{Min: 50, Max: 55}) {
		t.Fatalf("bad intersection %+v", intersection)
	}

	prior := NewCandidate(HiddenResist, combat.SchoolFire, domain)
	measurement := NewCandidate(HiddenResist, combat.SchoolFire, domain)
	measurement.Ranges = []Range{{Min: 10, Max: 30}}
	measurement.Constrained = true
	measurement.Informative = true
	posterior := Propagate(prior, measurement)
	if !posterior.Contains(20) || posterior.Contains(40) {
		t.Fatalf("bad propagated posterior %+v", posterior)
	}
	mismatch := measurement
	mismatch.Stat = HiddenFlatResist
	conflict := Propagate(posterior, mismatch)
	if !conflict.Conflict || conflict.Evidence.Label != EvidenceConflict || len(conflict.Ranges) != 0 {
		t.Fatalf("stat mismatch should be explicit conflict: %+v", conflict)
	}
}

func TestTrackerConcurrentRecords(t *testing.T) {
	tracker := NewTracker()
	const count = 8
	var wg sync.WaitGroup
	errs := make(chan error, count)
	for i := 0; i < count; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			sp := fixedTestSpell(100)
			obs := testObservation(fmt.Sprintf("concurrent-%d", i), sp, combat.Caster{}, combat.Target{}, hitOutcome(60, false), HiddenResist)
			obs.State.Target.ParticipantID = fmt.Sprintf("target-%d", i)
			_, err := tracker.Record(obs)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Record: %v", err)
		}
	}
	if got := len(tracker.Observations()); got != count {
		t.Fatalf("observations len %d, want %d", got, count)
	}
	if got := len(tracker.Beliefs()); got != count {
		t.Fatalf("beliefs len %d, want %d", got, count)
	}
}

func TestReverseSolverUsesFullModifierPipeline(t *testing.T) {
	sp := fixedTestSpell(200)
	caster := combat.Caster{
		Damage: 30, FlatDamage: 15, Pierce: 10, Aura: 10,
		Effects: []combat.Effect{{Name: "blade", Kind: combat.Charm, Amount: 40, Order: 1, Variant: "blade"}},
	}
	wards := []combat.Effect{
		{Name: "old trap", Kind: combat.Ward, Amount: 25, Order: 1, Variant: "trap"},
		{Name: "new shield", Kind: combat.Ward, Amount: -50, Order: 2, Variant: "shield"},
	}
	actual := combat.Target{Resist: 35, FlatResist: 12, AuraResist: 5, Effects: wards}
	damage := branchDamageForTest(sp, caster, actual, 200, false)
	if math.IsNaN(damage) || damage <= 0 {
		t.Fatalf("bad full-pipeline setup damage %.9g", damage)
	}

	resistKnownFlat := combat.Target{FlatResist: 12, AuraResist: 5, Effects: wards}
	obs := testObservation("full-pipeline-resist", sp, caster, resistKnownFlat, hitOutcome(damage, false), HiddenResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze resist: %v", err)
	}
	if !statCandidateForTest(t, result, HiddenResist).Measurement.Contains(35) {
		r := statCandidateForTest(t, result, HiddenResist).Measurement
		t.Fatalf("full-pipeline resist ranges %s do not contain 35 (damage %.9g)", formatRanges(r.Ranges), damage)
	}

	flatKnownResist := combat.Target{Resist: 35, AuraResist: 5, Effects: wards}
	obs = testObservation("full-pipeline-flat", sp, caster, flatKnownResist, hitOutcome(damage, false), HiddenFlatResist)
	result, err = Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze flat: %v", err)
	}
	if !statCandidateForTest(t, result, HiddenFlatResist).Measurement.Contains(12) {
		r := statCandidateForTest(t, result, HiddenFlatResist).Measurement
		t.Fatalf("full-pipeline flat ranges %s do not contain 12 (damage %.9g)", formatRanges(r.Ranges), damage)
	}
}
