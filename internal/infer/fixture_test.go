package infer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wizoracle/internal/combat"
)

func TestLoadFixtureAndRecord(t *testing.T) {
	fixture, err := LoadFixture(filepath.Join("testdata", "direct_hit_fixture.json"))
	if err != nil {
		t.Fatalf("LoadFixture: %v", err)
	}
	if fixture.Version != SchemaVersion || fixture.Name == "" || len(fixture.Observations) != 1 {
		t.Fatalf("bad fixture envelope: %+v", fixture)
	}
	tracker := NewTracker(WithOptions(fixture.Options))
	result, err := tracker.Record(fixture.Observations[0])
	if err != nil {
		t.Fatalf("Record fixture observation: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenResist)
	if !candidate.Measurement.Contains(40) {
		t.Fatalf("fixture candidate %s does not contain expected resist 40", formatRanges(candidate.Measurement.Ranges))
	}
	if candidate.Measurement.Evidence.Confidence != ConfidenceHigh {
		t.Fatalf("controlled high-confidence fixture confidence = %q", candidate.Measurement.Evidence.Confidence)
	}
	if result.Observation.Prediction.Model != ModelDirectV1 || len(result.Observation.Prediction.Forecast.Branches) == 0 {
		t.Fatalf("serialized observation did not receive regenerated prediction: %+v", result.Observation.Prediction)
	}
}

func TestFixtureRoundTripAndSave(t *testing.T) {
	fixture, err := LoadFixture(filepath.Join("testdata", "direct_hit_fixture.json"))
	if err != nil {
		t.Fatalf("LoadFixture: %v", err)
	}
	encoded, err := MarshalFixture(fixture)
	if err != nil {
		t.Fatalf("MarshalFixture: %v", err)
	}
	decoded, err := UnmarshalFixture(encoded)
	if err != nil {
		t.Fatalf("UnmarshalFixture round trip: %v", err)
	}
	if decoded.Name != fixture.Name || len(decoded.Observations) != len(fixture.Observations) {
		t.Fatalf("round trip changed fixture: %+v", decoded)
	}
	if decoded.Observations[0].State.Spell.Name != "Fixture Bolt" || decoded.Observations[0].State.Spell.TemplateID != 900001 {
		t.Fatalf("embedded spell snapshot did not round trip: %+v", decoded.Observations[0].State.Spell)
	}
	if decoded.Observations[0].Prediction.Model != ModelDirectV1 || len(decoded.Observations[0].Prediction.Forecast.Branches) == 0 {
		t.Fatalf("marshal did not serialize a regenerated linked prediction: %+v", decoded.Observations[0].Prediction)
	}
	path := filepath.Join(t.TempDir(), "fixture.json")
	if err := SaveFixture(path, fixture); err != nil {
		t.Fatalf("SaveFixture: %v", err)
	}
	if _, err := LoadFixture(path); err != nil {
		t.Fatalf("LoadFixture(saved): %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatalf("encoded fixture is not object JSON: %v", err)
	}
	if _, ok := raw["observations"].([]any); !ok {
		t.Fatalf("encoded fixture lacks observations array: %s", encoded)
	}
}

func TestUnmarshalFixtureRejectsTrailingJSON(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "direct_hit_fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UnmarshalFixture(append(data, []byte("\n{}")...)); err == nil || !strings.Contains(err.Error(), "trailing") {
		t.Fatalf("expected trailing JSON rejection, got %v", err)
	}
}

func TestStateExportImportRoundTrip(t *testing.T) {
	sp := fixedTestSpell(100)
	tracker := NewTracker()
	obs := testObservation("export-hit", sp, combat.Caster{}, combat.Target{}, hitOutcome(60, false), HiddenResist)
	if _, err := tracker.Record(obs); err != nil {
		t.Fatalf("Record: %v", err)
	}
	exported := tracker.Export()
	encoded, err := MarshalState(exported)
	if err != nil {
		t.Fatalf("MarshalState: %v", err)
	}
	decoded, err := UnmarshalState(encoded)
	if err != nil {
		t.Fatalf("UnmarshalState: %v", err)
	}
	imported, err := ImportState(decoded)
	if err != nil {
		t.Fatalf("ImportState: %v", err)
	}
	belief, ok := imported.Belief("target-1")
	if !ok {
		t.Fatal("imported target belief missing")
	}
	if !belief.Schools[combat.SchoolFire].Resist.Contains(40) {
		t.Fatalf("imported resist candidate %s does not contain 40", formatRanges(belief.Schools[combat.SchoolFire].Resist.Ranges))
	}
	if len(imported.Observations()) != 1 {
		t.Fatalf("imported observations len %d", len(imported.Observations()))
	}
}

func TestTrackerObservationAndBeliefCopiesAreImmutable(t *testing.T) {
	sp := fixedTestSpell(100)
	obs := testObservation("copy-hit", sp, combat.Caster{}, combat.Target{}, hitOutcome(60, false), HiddenResist)
	tracker := NewTracker()
	result, err := tracker.Record(obs)
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	// Mutating caller/input/result copies must not rewrite tracker history or beliefs.
	obs.State.Target.Effects = append(obs.State.Target.Effects, combat.Effect{Name: "late effect", Kind: combat.Ward, Amount: -90})
	result.Observation.State.Target.Effects = append(result.Observation.State.Target.Effects, combat.Effect{Name: "result mutation", Kind: combat.Ward, Amount: -90})
	stored := tracker.Observations()[0]
	if len(stored.State.Target.Effects) != 0 {
		t.Fatalf("tracker observation aliases caller/result memory: %+v", stored.State.Target.Effects)
	}
	belief, _ := tracker.Belief("target-1")
	belief.Schools[combat.SchoolFire].Resist.Ranges[0].Min = -999
	fresh, _ := tracker.Belief("target-1")
	if fresh.Schools[combat.SchoolFire].Resist.Ranges[0].Min == -999 {
		t.Fatal("tracker belief aliases returned copy")
	}
}

func TestRecordRequiresTargetIdentity(t *testing.T) {
	sp := fixedTestSpell(100)
	obs := testObservation("missing-target", sp, combat.Caster{}, combat.Target{}, hitOutcome(60, false), HiddenResist)
	obs.State.Target.ParticipantID = ""
	_, err := NewTracker().Record(obs)
	if err == nil || !strings.Contains(err.Error(), "participant_id") {
		t.Fatalf("Record without target ID error = %v", err)
	}
}

func TestImpossibleWitnessedRollCreatesConflictNotPanic(t *testing.T) {
	sp := fixedTestSpell(100)
	outcome := hitOutcome(60, false)
	outcome.Roll = floatPtr(101)
	obs := testObservation("bad-roll", sp, combat.Caster{}, combat.Target{}, outcome, HiddenResist)
	result, err := Analyze(obs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	candidate := statCandidateForTest(t, result, HiddenResist)
	if !candidate.Measurement.Conflict || candidate.Measurement.Evidence.Label != EvidenceConflict {
		t.Fatalf("bad roll should produce explicit conflict: %+v", candidate.Measurement)
	}
}

func TestResetClearsPropagatedBeliefButKeepsObservation(t *testing.T) {
	sp := fixedTestSpell(100)
	obs := testObservation("reset-hit", sp, combat.Caster{}, combat.Target{}, hitOutcome(60, false), HiddenResist)
	tracker := NewTracker()
	if _, err := tracker.Record(obs); err != nil {
		t.Fatalf("Record: %v", err)
	}
	tracker.ResetTarget("target-1")
	if _, ok := tracker.Belief("target-1"); ok {
		t.Fatal("belief remained after ResetTarget")
	}
	if len(tracker.Observations()) != 1 {
		t.Fatalf("ResetTarget should retain immutable observations, got %d", len(tracker.Observations()))
	}
}

func TestPvERegressionFixtures(t *testing.T) {
	// 1. Multi-hit narrowing around true 35% Fire resist.
	t.Run("boss_narrowing", func(t *testing.T) {
		fix, err := LoadFixture(filepath.Join("testdata", "pve_boss_narrowing_fixture.json"))
		if err != nil {
			t.Fatalf("LoadFixture: %v", err)
		}
		if len(fix.Observations) != 3 {
			t.Fatalf("expected 3 observations, got %d", len(fix.Observations))
		}
		tracker := NewTracker(WithOptions(fix.Options))
		var prevWidth float64
		for i, obs := range fix.Observations {
			res, err := tracker.Record(obs)
			if err != nil {
				t.Fatalf("obs %d Record: %v", i, err)
			}
			cand := statCandidateForTest(t, res, HiddenResist)
			if cand.Posterior == nil || cand.Posterior.Conflict || !cand.Posterior.Contains(35) {
				t.Fatalf("obs %d posterior missing true resist 35: %+v", i, cand.Posterior)
			}
			w := 0.0
			for _, r := range cand.Posterior.Ranges {
				w += r.width()
			}
			if i > 0 && w > prevWidth+1e-6 {
				t.Fatalf("obs %d width grew: %v -> %v", i, prevWidth, w)
			}
			prevWidth = w
		}
		if prevWidth > 1.5 {
			t.Fatalf("expected narrow final resist interval, got width=%v", prevWidth)
		}
	})

	// 2. Critical hit narrowing hidden boss block rating around 300.
	t.Run("crit_block", func(t *testing.T) {
		fix, err := LoadFixture(filepath.Join("testdata", "pve_crit_block_fixture.json"))
		if err != nil {
			t.Fatalf("LoadFixture: %v", err)
		}
		tracker := NewTracker(WithOptions(fix.Options))
		res, err := tracker.Record(fix.Observations[0])
		if err != nil {
			t.Fatalf("Record: %v", err)
		}
		cand := statCandidateForTest(t, res, HiddenBlock)
		if !cand.Measurement.Informative || cand.Measurement.Conflict || !cand.Measurement.Contains(300) {
			t.Fatalf("block candidate should narrow and contain 300: %+v", cand.Measurement)
		}
	})

	// 3. Pierce through 50% Fire shield leaving 40% Fire resist ("pierce insurance").
	t.Run("pierce_shield", func(t *testing.T) {
		fix, err := LoadFixture(filepath.Join("testdata", "pve_pierce_shield_fixture.json"))
		if err != nil {
			t.Fatalf("LoadFixture: %v", err)
		}
		tracker := NewTracker(WithOptions(fix.Options))
		res, err := tracker.Record(fix.Observations[0])
		if err != nil {
			t.Fatalf("Record: %v", err)
		}
		cand := statCandidateForTest(t, res, HiddenResist)
		if !cand.Measurement.Informative || cand.Measurement.Conflict || !cand.Measurement.Contains(40) {
			t.Fatalf("resist candidate should narrow and contain 40: %+v", cand.Measurement)
		}
	})
}

