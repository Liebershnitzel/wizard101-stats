// Package combatlog decodes and detects resolved combat events strictly
// read-only, comparing observed hits against predicted combat forecasts.
package combatlog

import (
	"math"
	"time"

	"wizoracle/internal/duel"
)

// EventKind identifies the type of observed combat event.
type EventKind string

const (
	EventDamage        EventKind = "damage"
	EventDoTTick       EventKind = "dot_tick"
	EventHeal          EventKind = "heal"
	EventHoTTick       EventKind = "hot_tick"
	EventFizzle        EventKind = "fizzle"
	EventCrit          EventKind = "critical"
	EventBlock         EventKind = "block"
	EventAbsorb        EventKind = "absorb"
	EventCast          EventKind = "cast"
	EventPass          EventKind = "pass"
	EventBladeApplied  EventKind = "blade_applied"
	EventCardRevealed  EventKind = "card_revealed"
	EventEffectAdded   EventKind = "effect_added"
	EventEffectRemoved EventKind = "effect_removed"
	EventPipsChanged   EventKind = "pips_changed"
	EventRoundChange   EventKind = "round_change"
	EventPhaseChange   EventKind = "phase_change"
	EventDeath         EventKind = "death"
	EventOther         EventKind = "other"
)

// EventSource states how an event was obtained.
type EventSource string

const (
	SourceCombatResult EventSource = "combat_result"
	SourceSnapshotDiff EventSource = "snapshot_diff"
	SourceClientLog    EventSource = "client_log"
	SourceManual       EventSource = "manual"
)

// Event is one battle-log row surfaced in the dashboard and comparison table.
type Event struct {
	Modifier         *Modifier         `json:"modifier,omitempty"`
	Changes          []duel.TurnChange `json:"changes,omitempty"`
	Hit              *HitDetails       `json:"hit,omitempty"`
	ID               string            `json:"id"`
	Seq              int               `json:"seq"`
	Timestamp        time.Time         `json:"timestamp"`
	DuelID           uint64            `json:"duel_id,omitempty"`
	Round            int               `json:"round"`
	Phase            string            `json:"phase,omitempty"`
	Kind             EventKind         `json:"kind"`
	Source           EventSource       `json:"source"`
	Confidence       string            `json:"confidence"` // high|medium|low
	CasterGID        uint64            `json:"caster_gid,omitempty"`
	CasterName       string            `json:"caster_name,omitempty"`
	TargetGID        uint64            `json:"target_gid,omitempty"`
	TargetName       string            `json:"target_name,omitempty"`
	SpellTemplateID  uint64            `json:"spell_template_id,omitempty"`
	SpellName        string            `json:"spell_name,omitempty"`
	School           string            `json:"school,omitempty"`
	ObservedAmount   float64           `json:"observed_amount,omitempty"`
	PossibleRevive   bool              `json:"possible_revive,omitempty"`
	NetHPOnly        bool              `json:"net_hp_only,omitempty"`
	Critical         *bool             `json:"critical,omitempty"`
	Blocked          *bool             `json:"blocked,omitempty"`
	BaseCard         bool              `json:"base_card,omitempty"` // forecast reconstructed by spell name
	PredictedMin     float64           `json:"predicted_min,omitempty"`
	PredictedMax     float64           `json:"predicted_max,omitempty"`
	PredictedCritMin float64           `json:"predicted_crit_min,omitempty"`
	PredictedCritMax float64           `json:"predicted_crit_max,omitempty"`
	DeltaFromPred    float64           `json:"delta_from_pred,omitempty"`
	WithinPredicted  *bool             `json:"within_predicted,omitempty"`
	InferenceApplied bool              `json:"inference_applied,omitempty"`
	ConsumedEffects  []string          `json:"consumed_effects,omitempty"`
	Notes            []string          `json:"notes,omitempty"`
}

// Modifier captures only what the resolver reports. The spell template
// supplies the school, which is absent from AddHangingEffect.
type Modifier struct {
	School string `json:"damage_school,omitempty"`
	Type   string `json:"type"`
	Param  int32  `json:"param"`
	Kind   string `json:"kind"`
}

// HitDetails records the resolver's actual amounts before and after each
// target-side modifier. HP loss is bounded even when the full hit overkills.
type HitDetails struct {
	BeforeHP int        `json:"before_hp"`
	AfterHP  int        `json:"after_hp"`
	Stages   []HitStage `json:"stages,omitempty"`
}

type HitStage struct {
	Name   string `json:"name"`
	Amount int    `json:"amount"`
}

// DetectedHit pairs an emitted Event with structured card/participant state
// captured just BEFORE the hit landed, so internal/live can build an
// infer.Observation without mutating snapshot history.
type DetectedHit struct {
	Event       Event            `json:"event"`
	Caster      duel.Participant `json:"caster"`
	Target      duel.Participant `json:"target"`
	Card        duel.Card        `json:"card"`
	Duel        duel.Duel        `json:"duel"`
	Prediction  *duel.TargetPredict
	Confident   bool `json:"confident"`
	IsDirectHit bool `json:"is_direct_hit"`
}

// CompareWithPrediction checks an observed hit value against the normal and
// critical intervals (and exact branch values when present).  It returns
// within=true, delta=0 when observed falls within 0.5 of any branch or inside
// [Min,Max] or [CritMin,CritMax].  Otherwise delta is the signed offset
// (observed - nearest) so ±1 rounding discrepancies stand out immediately.
func CompareWithPrediction(observed float64, pred duel.TargetPredict) (within bool, delta float64) {
	if !pred.Supported {
		return false, 0
	}
	const eps = 0.5
	if pred.Forecast != nil && len(pred.Forecast.Branches) > 0 {
		bestAbs := math.Inf(1)
		bestSigned := 0.0
		for _, b := range pred.Forecast.Branches {
			d := observed - b.Damage
			ad := math.Abs(d)
			if ad <= eps {
				return true, 0
			}
			if ad < bestAbs {
				bestAbs = ad
				bestSigned = d
			}
		}
		// Fall through to interval check only if max>min (defensive).
		if pred.Max > 0 && observed >= pred.Min-eps && observed <= pred.Max+eps {
			return true, 0
		}
		if pred.CritMax > 0 && observed >= pred.CritMin-eps && observed <= pred.CritMax+eps {
			return true, 0
		}
		return false, math.Round(bestSigned*100) / 100
	}

	if pred.Max > 0 && observed >= pred.Min-eps && observed <= pred.Max+eps {
		return true, 0
	}
	if pred.CritMax > 0 && observed >= pred.CritMin-eps && observed <= pred.CritMax+eps {
		return true, 0
	}

	bestAbs := math.Inf(1)
	bestSigned := 0.0
	checkEndpoint := func(v float64) {
		d := observed - v
		if math.Abs(d) < bestAbs {
			bestAbs = math.Abs(d)
			bestSigned = d
		}
	}
	if pred.Max > 0 {
		checkEndpoint(pred.Min)
		checkEndpoint(pred.Max)
	}
	if pred.CritMax > 0 {
		checkEndpoint(pred.CritMin)
		checkEndpoint(pred.CritMax)
	}
	if math.IsInf(bestAbs, 1) {
		return false, 0
	}
	return false, math.Round(bestSigned*100) / 100
}
