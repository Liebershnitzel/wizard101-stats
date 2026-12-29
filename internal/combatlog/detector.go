package combatlog

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"wizoracle/internal/duel"
)

const maxRingEvents = 500

// Detector compares successive read-only Duel snapshots to infer resolved hits,
// heals, consumed effects, and round/phase transitions.  When a hit cannot be
// uniquely attributed to a single caster/card, it is still logged with low
// confidence and Confident=false so it is NOT auto-fed into infer.Tracker.
type Detector struct {
	mu        sync.RWMutex
	prevDuel  *duel.Duel
	prevPreds []duel.Prediction
	events    []Event
	seq       int
	maxEvents int
}

// NewDetector returns an empty snapshot-diffing combat event detector.
func NewDetector() *Detector {
	return &Detector{maxEvents: maxRingEvents}
}

// Reset clears both snapshot state and recorded battle-log events.
func (d *Detector) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.prevDuel = nil
	d.prevPreds = nil
	d.events = nil
	d.seq = 0
}

// AppendEvent inserts an external event (for example manual/replayed
// observation or decoded CombatResult) into the ring buffer.
func (d *Detector) AppendEvent(ev Event) Event {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.appendLocked(ev)
}

func (d *Detector) appendLocked(ev Event) Event {
	d.seq++
	ev.Seq = d.seq
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("evt-%d", ev.Seq)
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	d.events = append(d.events, cloneEvent(ev))
	if d.maxEvents > 0 && len(d.events) > d.maxEvents {
		d.events = append([]Event(nil), d.events[len(d.events)-d.maxEvents:]...)
	}
	return cloneEvent(ev)
}

// MarkInferenceApplied annotates the recorded event matching id after
// internal/live feeds it into infer.Tracker.
func (d *Detector) MarkInferenceApplied(id string, note string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := len(d.events) - 1; i >= 0; i-- {
		if d.events[i].ID == id {
			d.events[i].InferenceApplied = true
			if note != "" {
				d.events[i].Notes = append(d.events[i].Notes, note)
			}
			return
		}
	}
}

// Events returns deep copies of recorded events in insertion order.
func (d *Detector) Events() []Event {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]Event, len(d.events))
	for i, e := range d.events {
		out[i] = cloneEvent(e)
	}
	return out
}

// DisplayEvents replaces snapshot deltas with the individual resolver
// entries that produced them. Keep the raw detector history for inference.
func (d *Detector) DisplayEvents() []Event {
	events := d.Events()
	type action struct {
		duel  uint64
		round int
		gid   uint64
		kind  EventKind
	}
	seen := make(map[action]bool)
	for _, ev := range events {
		if ev.Source != SourceClientLog {
			continue
		}
		kind := ev.Kind
		if kind == EventDoTTick {
			kind = EventDamage
		}
		if kind == EventHoTTick {
			kind = EventHeal
		}
		if kind == EventCast {
			seen[action{ev.DuelID, ev.Round, ev.CasterGID, kind}] = true
		} else {
			seen[action{ev.DuelID, ev.Round, ev.TargetGID, kind}] = true
		}
	}
	out := events[:0]
	for _, ev := range events {
		if ev.Source == SourceSnapshotDiff && !ev.PossibleRevive {
			gid := ev.TargetGID
			if ev.Kind == EventCast {
				gid = ev.CasterGID
			}
			if seen[action{ev.DuelID, ev.Round, gid, ev.Kind}] {
				continue
			}
		}
		out = append(out, ev)
	}
	return out
}

// ObserveSnapshot compares cur against the previous snapshot (and the
// predictions computed for that previous snapshot).  It resets snapshot state
// when DuelID changes, records detected events into the ring buffer, and
// returns DetectedHit entries for every HP drop.
func (d *Detector) ObserveSnapshot(cur *duel.Duel, prevPreds []duel.Prediction) []DetectedHit {
	d.mu.Lock()
	defer d.mu.Unlock()
	if cur == nil {
		return nil
	}
	if len(prevPreds) > 0 {
		d.prevPreds = clonePredictions(prevPreds)
	}
	if d.prevDuel == nil || (cur.DuelID != 0 && d.prevDuel.DuelID != 0 && cur.DuelID != d.prevDuel.DuelID) {
		d.recordReveals(cur, nil)
		d.prevDuel = cloneDuel(cur)
		d.prevPreds = clonePredictions(prevPreds)
		return nil
	}

	prev := d.prevDuel
	preds := d.prevPreds
	var hits []DetectedHit

	if cur.Round != prev.Round {
		d.appendLocked(Event{
			DuelID:     cur.DuelID,
			Round:      cur.Round,
			Phase:      cur.PhaseName,
			Kind:       EventRoundChange,
			Source:     SourceSnapshotDiff,
			Confidence: "high",
			Notes:      []string{fmt.Sprintf("round %d -> %d", prev.Round, cur.Round)},
		})
	}
	if cur.Phase != prev.Phase {
		d.appendLocked(Event{
			DuelID:     cur.DuelID,
			Round:      cur.Round,
			Phase:      cur.PhaseName,
			Kind:       EventPhaseChange,
			Source:     SourceSnapshotDiff,
			Confidence: "high",
			Notes:      []string{fmt.Sprintf("phase %s -> %s", prev.PhaseName, cur.PhaseName)},
		})
	}

	prevByGID := map[uint64]duel.Participant{}
	for _, p := range prev.Participants {
		prevByGID[p.GID] = p
	}
	d.recordReveals(cur, prevByGID)
	curByGID := map[uint64]duel.Participant{}
	for _, p := range cur.Participants {
		curByGID[p.GID] = p
	}

	// Detect hand-card removals, additions (for enchant detection), and pip drops.
	type spentCard struct {
		caster duel.Participant
		card   duel.Card
		used   bool
	}
	var spent []spentCard
	pipSpenders := map[uint64]int{}
	samePlanning := cur.Round == prev.Round && cur.PhaseName == "Planning" && prev.PhaseName == "Planning"
	for _, p := range prev.Participants {
		cp, ok := curByGID[p.GID]
		if !ok {
			continue
		}
		prevPips := pipValue(p.Pips)
		curPips := pipValue(cp.Pips)
		if prevPips > curPips {
			pipSpenders[p.GID] = prevPips - curPips
		}
		// NPC hands may only be visible during execution, even after defeat.
		// Losing visibility on the next poll doesn't establish a cast.
		if !p.IsPlayer && prev.PhaseName == "Execution" {
			continue
		}
		removed := diffCards(p.Hand, cp.Hand)
		added := diffCards(cp.Hand, p.Hand)

		// Detect in-hand enchanting: an unenchanted card is replaced by the same
		// TemplateID with EnchantID != 0 (usually alongside a Sun enchant card).
		enchantedTIDs := map[uint64]duel.Card{}
		for _, ac := range added {
			if ac.TemplateID != 0 && ac.EnchantID != 0 {
				enchantedTIDs[ac.TemplateID] = ac
			}
		}
		if len(enchantedTIDs) > 0 {
			var enchName string
			for _, rc := range removed {
				if _, isTarget := enchantedTIDs[rc.TemplateID]; !isTarget && rc.EnchantID == 0 {
					if rc.Name != "" {
						enchName = rc.Name
					}
				}
			}
			for _, ac := range enchantedTIDs {
				notes := []string{"enchanted in hand"}
				if enchName != "" {
					notes = append(notes, "with "+enchName)
				}
				d.appendLocked(Event{
					DuelID:          cur.DuelID,
					Round:           cur.Round,
					Phase:           cur.PhaseName,
					Kind:            EventOther,
					Source:          SourceSnapshotDiff,
					Confidence:      "high",
					CasterGID:       p.GID,
					CasterName:      p.Name,
					SpellTemplateID: ac.TemplateID,
					SpellName:       ac.Name,
					School:          ac.School,
					Notes:           notes,
				})
			}
			// Suppress false "cast" events for the target card + enchant card.
			continue
		}

		// During the same Planning phase (same round), cards leaving hand
		// without entering Execution are discards, not casts.
		if !samePlanning {
			for _, c := range removed {
				spent = append(spent, spentCard{caster: p, card: c})
			}
		}
		if len(removed) == 0 && prevPips > curPips {
			d.appendLocked(Event{
				DuelID:         cur.DuelID,
				Round:          cur.Round,
				Phase:          cur.PhaseName,
				Kind:           EventPipsChanged,
				Source:         SourceSnapshotDiff,
				Confidence:     "medium",
				CasterGID:      p.GID,
				CasterName:     p.Name,
				ObservedAmount: float64(prevPips - curPips),
				Notes:          []string{fmt.Sprintf("spent %d pip(s)", prevPips-curPips)},
			})
		}
	}

	// Diff HP and effects for every participant present in both snapshots.
	for _, cp := range cur.Participants {
		pp, ok := prevByGID[cp.GID]
		if !ok {
			continue
		}
		consumed := diffEffectLabels(pp.Effects, cp.Effects)
		added := diffEffectLabels(cp.Effects, pp.Effects)
		for _, lbl := range added {
			d.appendLocked(Event{
				DuelID:     cur.DuelID,
				Round:      cur.Round,
				Phase:      cur.PhaseName,
				Kind:       EventEffectAdded,
				Source:     SourceSnapshotDiff,
				Confidence: "high",
				TargetGID:  cp.GID,
				TargetName: cp.Name,
				SpellName:  lbl,
			})
		}
		if cp.HP == pp.HP && len(consumed) > 0 {
			for _, lbl := range consumed {
				d.appendLocked(Event{
					DuelID:     cur.DuelID,
					Round:      cur.Round,
					Phase:      cur.PhaseName,
					Kind:       EventEffectRemoved,
					Source:     SourceSnapshotDiff,
					Confidence: "high",
					TargetGID:  cp.GID,
					TargetName: cp.Name,
					SpellName:  lbl,
				})
			}
		}
		if cp.HP < pp.HP {
			dmg := float64(pp.HP - cp.HP)
			ev := Event{
				DuelID:          cur.DuelID,
				Round:           cur.Round,
				Phase:           cur.PhaseName,
				Kind:            EventDamage,
				Source:          SourceSnapshotDiff,
				Confidence:      "low",
				TargetGID:       cp.GID,
				TargetName:      cp.Name,
				ObservedAmount:  dmg,
				ConsumedEffects: consumed,
			}

			// Collect plausible caster/card pairs from spent cards matching a
			// prediction against cp.GID.
			type match struct {
				idx    int
				caster duel.Participant
				card   duel.Card
				pred   *duel.TargetPredict
			}
			var matches []match
			for si, sc := range spent {
				if sc.caster.TeamID == cp.TeamID {
					continue
				}
				pred := findPrediction(preds, sc.card, cp.GID)
				matches = append(matches, match{idx: si, caster: sc.caster, card: sc.card, pred: pred})
			}

			hit := DetectedHit{
				Target:      cloneParticipant(cp),
				Duel:        *cloneDuel(prev),
				IsDirectHit: true,
			}
			// Preserve pre-hit target state (HP, effects, stats) for accurate inverse solving.
			hit.Target = cloneParticipant(pp)

			if len(matches) == 1 {
				m := matches[0]
				spent[m.idx].used = true
				ev.CasterGID = m.caster.GID
				ev.CasterName = m.caster.Name
				ev.SpellTemplateID = m.card.TemplateID
				ev.SpellName = m.card.Name
				ev.School = m.card.School
				ev.Confidence = "medium"
				hit.Caster = cloneParticipant(m.caster)
				hit.Card = m.card
				if m.pred != nil && m.pred.Supported {
					pc := *m.pred
					hit.Prediction = &pc
					ev.PredictedMin = pc.Min
					ev.PredictedMax = pc.Max
					ev.PredictedCritMin = pc.CritMin
					ev.PredictedCritMax = pc.CritMax
					within, delta := CompareWithPrediction(dmg, pc)
					ev.WithinPredicted = &within
					ev.DeltaFromPred = delta
					if pc.FinalSchool != "" {
						ev.School = pc.FinalSchool
					}
					if pc.SpellType == "" || pc.SpellType == "direct_damage" {
						hit.Confident = true
					} else {
						hit.IsDirectHit = false
						ev.Notes = append(ev.Notes, fmt.Sprintf("spell_type %q excluded from direct-hit auto-inference", pc.SpellType))
					}
				} else {
					ev.Notes = append(ev.Notes, "no supported pre-hit prediction matched spent card")
				}
			} else if len(matches) > 1 {
				ev.Confidence = "low"
				ev.Notes = append(ev.Notes, fmt.Sprintf("ambiguous hit: %d enemy cards left hand simultaneously; skipped auto-inference", len(matches)))
				hit.Confident = false
			} else {
				ev.Confidence = "low"
				// Try attributing to an opposing combatant whose pips dropped in the same tick.
				var oppSpenders []duel.Participant
				for _, opp := range prev.Participants {
					if opp.TeamID != cp.TeamID && pipSpenders[opp.GID] > 0 {
						oppSpenders = append(oppSpenders, opp)
					}
				}
				if len(oppSpenders) == 1 {
					ev.CasterGID = oppSpenders[0].GID
					ev.CasterName = oppSpenders[0].Name
					ev.Notes = append(ev.Notes, fmt.Sprintf("attacker spent %d pip(s)", pipSpenders[oppSpenders[0].GID]))
				}
				if cur.PhaseName == "Execution" {
					ev.Notes = append(ev.Notes, "resolved at Execution start (before in-game animation)")
				} else {
					ev.Notes = append(ev.Notes, "no hand-card removal observed for HP drop (possible DoT tick, enemy cast, or missed poll)")
				}
				hit.Confident = false
			}

			// A boss can revive inside a single execution update. A half-HP
			// transition below both forecast ranges is only a net HP change.
			ev.PossibleRevive = cp.IsBoss && cp.HP > 0 && cp.HP == pp.HP/2 && ev.PredictedMin > dmg &&
				(ev.PredictedCritMin == 0 || ev.PredictedCritMin > dmg)
			// Knockouts cap the observed amount. A second caster's hidden
			// hand or a pending tick can also change HP in this same update.
			if ev.PossibleRevive {
				ev.Notes = append(ev.Notes, "possible boss revive at half health")
			}
			if ev.PossibleRevive || cp.HP == 0 || len(matches) > 1 || len(pp.ActiveDOTs) > 0 ||
				anotherSpender(prev, cp.TeamID, ev.CasterGID, pipSpenders) {
				ev.NetHPOnly = true
				ev.Confidence = "low"
				ev.WithinPredicted = nil
				ev.DeltaFromPred = 0
				ev.Notes = append(ev.Notes, "net HP change excluded from single-hit comparison and inference")
				hit.Confident = false
			}
			stored := d.appendLocked(ev)
			hit.Event = stored
			hits = append(hits, hit)

			if cp.HP == 0 && pp.HP > 0 {
				d.appendLocked(Event{
					DuelID:     cur.DuelID,
					Round:      cur.Round,
					Phase:      cur.PhaseName,
					Kind:       EventDeath,
					Source:     SourceSnapshotDiff,
					Confidence: "high",
					TargetGID:  cp.GID,
					TargetName: cp.Name,
				})
			}
		} else if cp.HP > pp.HP {
			heal := float64(cp.HP - pp.HP)
			ev := Event{
				DuelID:          cur.DuelID,
				Round:           cur.Round,
				Phase:           cur.PhaseName,
				Kind:            EventHeal,
				Source:          SourceSnapshotDiff,
				Confidence:      "medium",
				TargetGID:       cp.GID,
				TargetName:      cp.Name,
				ObservedAmount:  heal,
				ConsumedEffects: consumed,
			}
			for si, sc := range spent {
				if sc.caster.TeamID == cp.TeamID {
					if pred := findPrediction(preds, sc.card, cp.GID); pred != nil && (pred.SpellType == "healing" || pred.SpellType == "heal_over_time") {
						spent[si].used = true
						ev.CasterGID = sc.caster.GID
						ev.CasterName = sc.caster.Name
						ev.SpellTemplateID = sc.card.TemplateID
						ev.SpellName = sc.card.Name
						ev.School = sc.card.School
						ev.PredictedMin = pred.Min
						ev.PredictedMax = pred.Max
						ev.PredictedCritMin = pred.CritMin
						ev.PredictedCritMax = pred.CritMax
						within, delta := CompareWithPrediction(heal, *pred)
						ev.WithinPredicted = &within
						ev.DeltaFromPred = delta
						break
					}
				}
			}
			d.appendLocked(ev)
		}
	}

	// Emit EventCast for any card removed from hand that wasn't already paired
	// with a damage/heal event (e.g. Feint, Frenzy, Blades, Shields, Enchants).
	for _, sc := range spent {
		if sc.used {
			continue
		}
		d.appendLocked(Event{
			DuelID:          cur.DuelID,
			Round:           cur.Round,
			Phase:           cur.PhaseName,
			Kind:            EventCast,
			Source:          SourceSnapshotDiff,
			Confidence:      "high",
			CasterGID:       sc.caster.GID,
			CasterName:      sc.caster.Name,
			SpellTemplateID: sc.card.TemplateID,
			SpellName:       sc.card.Name,
			School:          sc.card.School,
		})
	}

	d.prevDuel = cloneDuel(cur)
	return hits
}

func (d *Detector) recordReveals(cur *duel.Duel, prev map[uint64]duel.Participant) {
	if cur.PhaseName != "Execution" {
		return
	}
	for _, p := range cur.Participants {
		if p.IsPlayer || len(p.Hand) == 0 {
			continue
		}
		for _, c := range diffCards(p.Hand, prev[p.GID].Hand) {
			if c.Cloaked || c.Name == "" {
				continue
			}
			d.appendLocked(Event{
				DuelID: cur.DuelID, Round: cur.Round, Phase: cur.PhaseName,
				Kind: EventCardRevealed, Source: SourceSnapshotDiff, Confidence: "high",
				CasterGID: p.GID, CasterName: p.Name,
				SpellTemplateID: c.TemplateID, SpellName: c.Name, School: c.School,
			})
		}
	}
}

func pipValue(pips duel.PipSet) int {
	total := pips.Normal + 2*pips.Power
	for _, n := range pips.School {
		total += 2 * n
	}
	return total
}

func anotherSpender(prev *duel.Duel, targetTeam int, caster uint64, spent map[uint64]int) bool {
	for _, p := range prev.Participants {
		if p.TeamID != targetTeam && p.GID != caster && spent[p.GID] > 0 {
			return true
		}
	}
	return false
}

func cardKey(c duel.Card) string {
	return fmt.Sprintf("%d:%d:%s", c.TemplateID, c.EnchantID, c.Name)
}

func diffCards(before, after []duel.Card) []duel.Card {
	counts := map[string]int{}
	for _, c := range after {
		qty := c.Quantity
		if qty <= 0 {
			qty = 1
		}
		counts[cardKey(c)] += qty
	}
	var removed []duel.Card
	for _, c := range before {
		k := cardKey(c)
		qty := c.Quantity
		if qty <= 0 {
			qty = 1
		}
		for i := 0; i < qty; i++ {
			if counts[k] > 0 {
				counts[k]--
			} else {
				cp := c
				cp.Quantity = 1
				removed = append(removed, cp)
			}
		}
	}
	return removed
}

func effectLabel(e duel.Effect) string {
	if e.Name != "" {
		return e.Name
	}
	if e.AmountFlat != 0 {
		return fmt.Sprintf("%s(%+.0f)", e.Kind, e.AmountFlat)
	}
	if e.AmountPct != 0 {
		return fmt.Sprintf("%s(%+.0f%%)", e.Kind, e.AmountPct)
	}
	return e.Kind
}

func diffEffectLabels(before, after []duel.Effect) []string {
	rem := map[string]int{}
	for _, e := range after {
		rem[effectLabel(e)]++
	}
	var consumed []string
	for _, e := range before {
		lbl := effectLabel(e)
		if rem[lbl] > 0 {
			rem[lbl]--
		} else {
			consumed = append(consumed, lbl)
		}
	}
	sort.Strings(consumed)
	return consumed
}

func findPrediction(preds []duel.Prediction, card duel.Card, targetGID uint64) *duel.TargetPredict {
	for i := range preds {
		pc := preds[i].Card
		match := (card.TemplateID != 0 && pc.TemplateID == card.TemplateID && pc.EnchantID == card.EnchantID) ||
			(card.TemplateID == 0 && card.Name != "" && pc.Name == card.Name && pc.EnchantID == card.EnchantID)
		if !match {
			continue
		}
		for j := range preds[i].Targets {
			if preds[i].Targets[j].GID == targetGID {
				tp := preds[i].Targets[j]
				return &tp
			}
		}
	}
	return nil
}

func cloneEvent(e Event) Event {
	out := e
	if e.Hit != nil {
		hit := *e.Hit
		hit.Stages = append([]HitStage(nil), hit.Stages...)
		out.Hit = &hit
	}
	if e.Critical != nil {
		v := *e.Critical
		out.Critical = &v
	}
	if e.Blocked != nil {
		v := *e.Blocked
		out.Blocked = &v
	}
	if e.WithinPredicted != nil {
		v := *e.WithinPredicted
		out.WithinPredicted = &v
	}
	if len(e.ConsumedEffects) > 0 {
		out.ConsumedEffects = append([]string(nil), e.ConsumedEffects...)
	}
	if len(e.Notes) > 0 {
		out.Notes = append([]string(nil), e.Notes...)
	}
	return out
}

func cloneParticipant(p duel.Participant) duel.Participant {
	out := p
	if len(p.Effects) > 0 {
		out.Effects = append([]duel.Effect(nil), p.Effects...)
	}
	if len(p.Hand) > 0 {
		out.Hand = append([]duel.Card(nil), p.Hand...)
	}
	if len(p.Pips.School) > 0 {
		out.Pips.School = map[string]int{}
		for k, v := range p.Pips.School {
			out.Pips.School[k] = v
		}
	}
	if len(p.Stats.SchoolPositional) > 0 {
		out.Stats.SchoolPositional = map[string]float64{}
		for k, v := range p.Stats.SchoolPositional {
			out.Stats.SchoolPositional[k] = v
		}
	}
	if len(p.Stats.Mastery) > 0 {
		out.Stats.Mastery = map[string]bool{}
		for k, v := range p.Stats.Mastery {
			out.Stats.Mastery[k] = v
		}
	}
	return out
}

func cloneDuel(src *duel.Duel) *duel.Duel {
	if src == nil {
		return nil
	}
	cp := *src
	if len(src.Participants) > 0 {
		cp.Participants = make([]duel.Participant, len(src.Participants))
		for i, p := range src.Participants {
			cp.Participants[i] = cloneParticipant(p)
		}
	}
	if len(src.Globals) > 0 {
		cp.Globals = append([]duel.Effect(nil), src.Globals...)
	}
	return &cp
}

func clonePredictions(src []duel.Prediction) []duel.Prediction {
	if len(src) == 0 {
		return nil
	}
	out := make([]duel.Prediction, len(src))
	for i, p := range src {
		out[i].Card = p.Card
		if len(p.Targets) > 0 {
			out[i].Targets = append([]duel.TargetPredict(nil), p.Targets...)
		}
	}
	return out
}
