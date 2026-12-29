package server

import (
	"encoding/json"
	"net/http"

	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
)

func (s *Server) handleCombatLog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	events := s.CombatLog().DisplayEvents()
	writeJSON(w, http.StatusOK, map[string]any{
		"events": events,
		"count":  len(events),
	})
}

func (s *Server) handleInferBeliefs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	tracker := s.Tracker()
	beliefs := tracker.Beliefs()
	obs := tracker.Observations()
	writeJSON(w, http.StatusOK, map[string]any{
		"beliefs":           beliefs,
		"observation_count": len(obs),
	})
}

func (s *Server) handleInferObserve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var obs infer.Observation
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&obs); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tracker := s.Tracker()
	res, err := tracker.Record(obs)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	f := res.Observation.Prediction.Forecast
	tp := duel.TargetPredict{
		Supported: true,
		Min:       f.NormalMin,
		Max:       f.NormalMax,
		CritMin:   f.CritMin,
		CritMax:   f.CritMax,
		Forecast:  &f,
	}
	ev := combatlog.Event{
		Round:            res.Observation.Round,
		Kind:             combatlog.EventDamage,
		Source:           combatlog.SourceManual,
		Confidence:       string(res.Evidence.Confidence),
		TargetName:       res.Observation.State.Target.ParticipantID,
		SpellTemplateID:  res.Observation.State.Spell.TemplateID,
		SpellName:        res.Observation.State.Spell.Name,
		School:           string(res.Observation.State.Spell.School),
		ObservedAmount:   res.Observation.Outcome.Damage,
		Critical:         res.Observation.Outcome.Critical,
		PredictedMin:     f.NormalMin,
		PredictedMax:     f.NormalMax,
		PredictedCritMin: f.CritMin,
		PredictedCritMax: f.CritMax,
		InferenceApplied: true,
	}
	if res.Observation.Outcome.Hit {
		within, delta := combatlog.CompareWithPrediction(res.Observation.Outcome.Damage, tp)
		ev.WithinPredicted = &within
		ev.DeltaFromPred = delta
	} else {
		ev.Kind = combatlog.EventFizzle
	}
	s.CombatLog().AppendEvent(ev)

	writeJSON(w, http.StatusOK, map[string]any{
		"result":  res,
		"beliefs": tracker.Beliefs(),
	})
}

func (s *Server) handleInferFixture(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	tracker := s.Tracker()
	fix := infer.Fixture{
		Version:      infer.SchemaVersion,
		Name:         "wizoracle-session",
		Observations: tracker.Observations(),
		Options:      tracker.Options(),
	}
	data, err := infer.MarshalFixture(fix)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="wizoracle-session-fixture.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleInferReset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	tracker := s.Tracker()
	if target := r.URL.Query().Get("target"); target != "" {
		tracker.ResetTarget(target)
	} else {
		tracker.Reset()
	}
	if r.URL.Query().Get("include_log") == "1" {
		s.CombatLog().Reset()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
