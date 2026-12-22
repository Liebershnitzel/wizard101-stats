package infer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// Fixture is a compact test/fixture document: inputs plus optional expected
// propagated beliefs.  Predictions inside observations may be omitted while
// authoring; Analyze/Record regenerate them deterministically.
type Fixture struct {
	Version         int            `json:"version"`
	Name            string         `json:"name"`
	Description     string         `json:"description,omitempty"`
	Options         Options        `json:"options,omitempty"`
	Observations    []Observation  `json:"observations"`
	ExpectedBeliefs []TargetBelief `json:"expected_beliefs,omitempty"`
}

// Validate checks the fixture envelope, options, and every observation.  It
// intentionally permits observations without target participant IDs because a
// fixture may exercise pure Analyze rather than propagated Record state.
func (f Fixture) Validate() error {
	if f.Version != SchemaVersion {
		return fmt.Errorf("inference fixture version %d is unsupported (current %d)", f.Version, SchemaVersion)
	}
	opts := f.Options.normalized()
	if err := opts.SearchBounds.validate(); err != nil {
		return err
	}
	for i, observation := range f.Observations {
		if err := ValidateObservation(normalizeObservation(observation)); err != nil {
			return fmt.Errorf("observation %d (%q): %w", i, observation.ID, err)
		}
	}
	for i, belief := range f.ExpectedBeliefs {
		if targetKey(belief.TargetID) == "" {
			return fmt.Errorf("expected belief %d target_id is required", i)
		}
		if err := validateCandidateForImport(fmt.Sprintf("expected belief %d block", i), belief.Block); err != nil {
			return err
		}
		for school, schoolBelief := range belief.Schools {
			if err := validateCandidateForImport(fmt.Sprintf("expected belief %d school %s resist", i, school), schoolBelief.Resist); err != nil {
				return err
			}
			if err := validateCandidateForImport(fmt.Sprintf("expected belief %d school %s flat_resist", i, school), schoolBelief.FlatResist); err != nil {
				return err
			}
		}
	}
	return nil
}

func normalizeFixture(f Fixture) Fixture {
	out := f
	if out.Version == 0 {
		out.Version = SchemaVersion
	}
	out.Options = out.Options.normalized()
	out.Observations = make([]Observation, len(f.Observations))
	for i, observation := range f.Observations {
		out.Observations[i] = cloneObservation(observation)
	}
	out.ExpectedBeliefs = make([]TargetBelief, len(f.ExpectedBeliefs))
	for i, belief := range f.ExpectedBeliefs {
		out.ExpectedBeliefs[i] = cloneTargetBelief(belief)
	}
	return out
}

// MarshalFixture serializes a normalized stable-indent JSON fixture.  Each
// observation is first prepared so the durable record contains the forecast it
// is linked to; a fixture that never round-trips through Marshal/Save may still
// omit predictions for authoring convenience.
func MarshalFixture(f Fixture) ([]byte, error) {
	f = normalizeFixture(f)
	for i := range f.Observations {
		prepared, err := PrepareObservation(f.Observations[i])
		if err != nil {
			return nil, fmt.Errorf("prepare fixture observation %d (%q): %w", i, f.Observations[i].ID, err)
		}
		f.Observations[i] = prepared
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return json.MarshalIndent(f, "", "  ")
}

// UnmarshalFixture parses and validates one JSON fixture.
func UnmarshalFixture(data []byte) (Fixture, error) {
	var f Fixture
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&f); err != nil {
		return Fixture{}, fmt.Errorf("decode inference fixture: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return Fixture{}, fmt.Errorf("decode inference fixture: trailing JSON data")
		}
		return Fixture{}, fmt.Errorf("decode inference fixture: %w", err)
	}
	if err := f.Validate(); err != nil {
		return Fixture{}, err
	}
	return normalizeFixture(f), nil
}

// SaveFixture writes a fixture through a same-directory temporary file and
// rename.  The parent directory must already exist; fixture creation is an
// explicit repository or integration action rather than a hidden side effect.
func SaveFixture(path string, f Fixture) error {
	data, err := MarshalFixture(f)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".infer-fixture-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// LoadFixture reads and validates a JSON fixture.
func LoadFixture(path string) (Fixture, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Fixture{}, err
	}
	return UnmarshalFixture(data)
}

// StateExport is a serializable snapshot of a Tracker.  It is appropriate for
// fixtures, integration tests, and later checkpointing; it is not yet wired to
// server or memory packages.
type StateExport struct {
	Version      int            `json:"version"`
	Options      Options        `json:"options"`
	Observations []Observation  `json:"observations"`
	Beliefs      []TargetBelief `json:"beliefs"`
}

// Export copies the tracker into a JSON-serializable state document.
func (t *Tracker) Export() StateExport {
	t.mu.RLock()
	defer t.mu.RUnlock()
	observations := make([]Observation, len(t.observations))
	for i, observation := range t.observations {
		observations[i] = cloneObservation(observation)
	}
	keys := make([]string, 0, len(t.beliefs))
	for key := range t.beliefs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	beliefs := make([]TargetBelief, 0, len(keys))
	for _, key := range keys {
		beliefs = append(beliefs, cloneTargetBelief(*t.beliefs[key]))
	}
	return StateExport{
		Version:      SchemaVersion,
		Options:      t.opts,
		Observations: observations,
		Beliefs:      beliefs,
	}
}

func validateCandidateForImport(path string, c Candidate) error {
	if c.Stat != "" && !c.Stat.valid() {
		return fmt.Errorf("%s.stat %q is unsupported", path, c.Stat)
	}
	if !c.Domain.valid() {
		return fmt.Errorf("%s.domain must be finite and ordered", path)
	}
	for i, r := range c.Ranges {
		if !r.valid() {
			return fmt.Errorf("%s.ranges[%d] must be finite and ordered", path, i)
		}
		if r.Min < c.Domain.Min-rangeEpsilon || r.Max > c.Domain.Max+rangeEpsilon {
			return fmt.Errorf("%s.ranges[%d] escapes configured domain", path, i)
		}
	}
	if !validEvidenceLabel(c.Evidence.Label) || !validConfidence(c.Evidence.Confidence) {
		return fmt.Errorf("%s.evidence has unsupported label/confidence", path)
	}
	return nil
}

// ImportState restores a tracker exported by Export.  Observations are kept as
// the historical ledger and candidates are trusted as checkpointed state; the
// importer deliberately does not replay and thereby mutate evidence a second
// time.  Validation catches malformed hidden-stat names/ranges.
func ImportState(export StateExport) (*Tracker, error) {
	if export.Version != SchemaVersion {
		return nil, fmt.Errorf("inference state version %d is unsupported (current %d)", export.Version, SchemaVersion)
	}
	options := export.Options.normalized()
	if err := options.SearchBounds.validate(); err != nil {
		return nil, err
	}
	tracker := NewTracker(WithOptions(options))
	for i, observation := range export.Observations {
		if err := ValidateObservation(normalizeObservation(observation)); err != nil {
			return nil, fmt.Errorf("state observation %d (%q): %w", i, observation.ID, err)
		}
		tracker.observations = append(tracker.observations, cloneObservation(observation))
	}
	for i, belief := range export.Beliefs {
		id := targetKey(belief.TargetID)
		if id == "" {
			return nil, fmt.Errorf("state belief %d target_id is required", i)
		}
		if _, exists := tracker.beliefs[id]; exists {
			return nil, fmt.Errorf("state belief %d duplicates target %q", i, id)
		}
		copyBelief := cloneTargetBelief(belief)
		copyBelief.TargetID = id
		if err := validateCandidateForImport(fmt.Sprintf("belief[%d].block", i), copyBelief.Block); err != nil {
			return nil, err
		}
		for school, schoolBelief := range copyBelief.Schools {
			if err := validateCandidateForImport(fmt.Sprintf("belief[%d].schools[%s].resist", i, school), schoolBelief.Resist); err != nil {
				return nil, err
			}
			if err := validateCandidateForImport(fmt.Sprintf("belief[%d].schools[%s].flat_resist", i, school), schoolBelief.FlatResist); err != nil {
				return nil, err
			}
		}
		tracker.beliefs[id] = &copyBelief
	}
	return tracker, nil
}

// MarshalState serializes an exported tracker state.
func MarshalState(export StateExport) ([]byte, error) {
	if export.Version == 0 {
		export.Version = SchemaVersion
	}
	if export.Version != SchemaVersion {
		return nil, fmt.Errorf("inference state version %d is unsupported (current %d)", export.Version, SchemaVersion)
	}
	return json.MarshalIndent(export, "", "  ")
}

// UnmarshalState decodes a serialized state document without constructing a
// tracker.  Use ImportState when a usable tracker is needed.
func UnmarshalState(data []byte) (StateExport, error) {
	var export StateExport
	if err := json.Unmarshal(data, &export); err != nil {
		return StateExport{}, fmt.Errorf("decode inference state: %w", err)
	}
	if export.Version != SchemaVersion {
		return StateExport{}, fmt.Errorf("inference state version %d is unsupported (current %d)", export.Version, SchemaVersion)
	}
	return export, nil
}
