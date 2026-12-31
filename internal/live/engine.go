package live

import (
	"fmt"
	"sync"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
	"wizoracle/internal/spelldb"
)

// Engine coordinates read-only live duel enrichment, combat event detection,
// automatic hidden-stat inference, and canonical forecast recomputation.
type Engine struct {
	mu          sync.Mutex
	db          *spelldb.DB
	tracker     *infer.Tracker
	log         *combatlog.Detector
	lastPreds   []duel.Prediction
	preview     attackHistory
	turn        turnHistory
	draws       drawHistory
	bubble      []duel.Effect
	bubbleRound int
	lastHits    map[uint64]string
}

// NewEngine constructs an Engine, allocating default Tracker/Detector if nil.
func NewEngine(db *spelldb.DB, tracker *infer.Tracker, log *combatlog.Detector) *Engine {
	if tracker == nil {
		tracker = infer.NewTracker()
	}
	if log == nil {
		log = combatlog.NewDetector()
	}
	return &Engine{
		db:      db,
		tracker: tracker,
		log:     log,
	}
}

// SetDB updates the attached combatdb index.
func (e *Engine) SetDB(db *spelldb.DB) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.db = db
}

// Tracker returns the attached inference tracker.
func (e *Engine) Tracker() *infer.Tracker { return e.tracker }

// CombatLog returns the attached combat event detector.
func (e *Engine) CombatLog() *combatlog.Detector { return e.log }

// ProcessSnapshot enriches d, detects resolved combat events against the
// previous snapshot, feeds confident direct hits into infer.Tracker, and
// returns a fresh Snapshot with updated predictions.
func (e *Engine) ProcessSnapshot(d *duel.Duel, casterGID uint64) *duel.Snapshot {
	return e.ProcessTurn(d, casterGID, nil)
}

// ProcessTurn merges any newly available resolver records with a live poll.
func (e *Engine) ProcessTurn(d *duel.Duel, casterGID uint64, results []combatlog.Event) *duel.Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if d == nil {
		return &duel.Snapshot{Err: "no active duel"}
	}

	if d.DuelID != e.preview.duelID || e.lastHits == nil {
		e.lastPreds = nil
		e.preview = attackHistory{duelID: d.DuelID}
		e.turn = turnHistory{}
		e.draws = drawHistory{}
		e.bubble = nil
		e.lastHits = make(map[uint64]string)
	}
	e.updateBubble(d, results)
	EnrichDuel(d, e.db)
	e.identifyDOTCasters(d, results)
	EvaluateActiveOverTimes(d, e.tracker)
	hits := e.log.ObserveSnapshot(d, e.lastPreds)
	if prev, ok := e.turn.attacks[casterGID]; !ok || prev.Round != d.Round {
		e.preview.capture(d, casterGID, results)
	}
	e.resolveTurn(d, results)
	for i := range results {
		result := &results[i]
		if result.DuelID != d.DuelID {
			continue
		}
		if result.Kind == combatlog.EventDamage && result.CasterGID != 0 && result.SpellName != "" {
			e.lastHits[result.CasterGID] = result.SpellName
		}
		if len(result.Changes) == 0 {
			e.preview.compare(result)
		}
		e.log.AppendEvent(*result)
	}

	for _, hit := range hits {
		if !hit.Confident || !hit.IsDirectHit || hit.Event.ObservedAmount <= 0 || e.turn.changedIn(hit.Event.Round) {
			continue
		}
		sp, _, dbMatched, supported := resolveCardSpell(hit.Card, hit.Caster, e.db)
		if !supported || (sp.Type != "" && sp.Type != combat.SpellDirectDamage) {
			continue
		}
		caster := CasterFromParticipant(hit.Caster, &hit.Duel)
		target, _, _ := TargetFromParticipant(hit.Target, sp.School, nil)
		spellLabel := infer.EvidenceAssumed
		spellConf := infer.ConfidenceMedium
		if dbMatched {
			spellLabel = infer.EvidenceObserved
			spellConf = infer.ConfidenceHigh
		}

		critPtr := hit.Event.Critical
		if critPtr == nil && hit.Prediction != nil && hit.Prediction.Supported && hit.Prediction.CriticalChance == 0 {
			f := false
			critPtr = &f
		}
		obs := infer.Observation{
			ID:          fmt.Sprintf("live-%d-%s", hit.Duel.DuelID, hit.Event.ID),
			EncounterID: fmt.Sprintf("duel-0x%x", hit.Duel.DuelID),
			Round:       hit.Event.Round,
			Sequence:    int64(hit.Event.Seq),
			At:          hit.Event.Timestamp,
			State: infer.StateSnapshot{
				Spell: infer.SpellSnapshot{
					Spell:      sp,
					TemplateID: hit.Card.TemplateID,
					Evidence:   infer.Evidence{Label: spellLabel, Confidence: spellConf, Detail: "live card template"},
				},
				Caster: infer.CasterSnapshot{
					Caster:        caster,
					ParticipantID: TargetKey(hit.Caster),
					TemplateID:    hit.Caster.TemplateID,
					Evidence:      infer.Evidence{Label: infer.EvidenceObserved, Confidence: infer.ConfidenceMedium, Detail: "decoded pre-hit caster state"},
				},
				Target: infer.TargetSnapshot{
					Target:        target,
					ParticipantID: TargetKey(hit.Target),
					TemplateID:    hit.Target.TemplateID,
					Evidence:      infer.Evidence{Label: infer.EvidenceAssumed, Confidence: infer.ConfidenceLow, Detail: "hidden enemy stats inferred from observed hit"},
				},
				Rules: RulesFromDuel(&hit.Duel),
			},
			Hidden: infer.AllHiddenStats,
			Outcome: infer.Outcome{
				Hit:      true,
				Damage:   hit.Event.ObservedAmount,
				Critical: critPtr, // nil when crit is possible so normal+crit hypotheses are searched
				Evidence: infer.Evidence{Label: infer.EvidenceObserved, Confidence: infer.ConfidenceMedium, Detail: "snapshot HP delta"},
			},
			Evidence: infer.Evidence{Label: infer.EvidenceObserved, Confidence: infer.ConfidenceMedium, Detail: "unique spent-card correlation"},
		}

		res, err := e.tracker.Record(obs)
		if err != nil {
			continue
		}
		summary := fmt.Sprintf("infer.Tracker updated (%s, %d candidate stats)", res.Evidence.Label, len(res.Candidates))
		e.log.MarkInferenceApplied(hit.Event.ID, summary)
	}

	forecastState := e.turn.forecastState(d)
	preds := PredictDuel(forecastState, casterGID, e.db, e.tracker)
	if d.PhaseName == "Planning" && !e.turn.resolving(d) {
		e.turn.remember(d)
		e.preview.planning = preds
		e.preview.round = d.Round
		e.preview.caster = casterGID
	}
	e.lastPreds = preds
	allyPredictions, previews, options := e.allyForecasts(forecastState, casterGID, preds)
	return &duel.Snapshot{
		Duel: d, Predictions: preds, LastAttack: e.preview.last,
		AllyPredictions: allyPredictions,
		BladeOptions:    options,
		BladedAttacks:   e.turn.attacks,
		AllyPreviews:    previews,
		Draws:           e.draws.observe(d, casterGID, e.db),
	}
}

// RecordObservation records a manual or replayed infer.Observation into the
// tracker and appends a matching battle-log comparison row.
func (e *Engine) RecordObservation(obs infer.Observation) (infer.InferenceResult, error) {
	res, err := e.tracker.Record(obs)
	if err != nil {
		return infer.InferenceResult{}, err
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
	e.log.AppendEvent(ev)
	return res, nil
}
