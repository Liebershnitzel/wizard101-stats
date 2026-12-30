package live

import (
	"maps"
	"slices"
	"strings"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
)

// A poll can contain the entire round's final HP and none of its spent
// effects. Keep one immutable state per earlier action, starting at planning.
// Resolver order takes precedence over seat order (including pet casts).
type turnHistory struct {
	frames  []turnFrame
	action  int
	cast    resolvedCast
	attacks map[uint64]duel.AttackPreview
	ticked  map[uint64]map[int]bool
}

type turnFrame struct {
	action int
	name   string
	state  duel.Duel
}

type resolvedCast struct {
	caster     duel.Participant
	card       duel.Card
	spell      combat.Spell
	supported  bool
	reforecast bool
	targets    []duel.TargetPredict
	hits       map[uint64]int
	applied    map[uint64][]*combatdb.Effect
}

func (h *turnHistory) resolving(d *duel.Duel) bool {
	return h.action > 0 && h.frames[0].state.Round == d.Round
}

func (h *turnHistory) changedIn(round int) bool {
	return len(h.frames) > 1 && h.frames[0].state.Round == round
}

func (h *turnHistory) remember(d *duel.Duel) {
	plan := *d
	plan.Participants = slices.Clone(d.Participants)
	for i := range plan.Participants {
		p := &plan.Participants[i]
		p.Hand = slices.Clone(p.Hand)
		p.Effects = slices.Clone(p.Effects)
		// Give each effect a stable, non-zero order so spending one never
		// changes the identity of the next, even for identical copies.
		for j := range p.Effects {
			p.Effects[j].Order = j + 1
		}
	}
	h.frames = []turnFrame{{name: "Planning", state: plan}}
	h.action = 0
	h.cast = resolvedCast{}
	h.ticked = make(map[uint64]map[int]bool)
}

func (h *turnHistory) current() *duel.Duel {
	return &h.frames[len(h.frames)-1].state
}

// Between resolver batches the client can already show the final effects.
// Forecast the cards still visible against only the actions observed so far.
func (h *turnHistory) forecastState(d *duel.Duel) *duel.Duel {
	if !h.changedIn(d.Round) {
		return d
	}
	next := *d
	next.PhaseName = "Execution"
	next.Globals = h.current().Globals
	next.Participants = slices.Clone(d.Participants)
	for i := range next.Participants {
		p := &next.Participants[i]
		if state := member(h.current(), p.GID); state != nil {
			p.Effects = state.Effects
			p.Pips = state.Pips
		}
	}
	return &next
}

func (h *turnHistory) edit(name string) *duel.Duel {
	if h.frames[len(h.frames)-1].action != h.action {
		next := *h.current()
		next.Participants = slices.Clone(next.Participants)
		h.frames = append(h.frames, turnFrame{action: h.action, name: name, state: next})
	}
	return h.current()
}

func member(d *duel.Duel, gid uint64) *duel.Participant {
	for i := range d.Participants {
		if gid != 0 && d.Participants[i].GID == gid {
			return &d.Participants[i]
		}
	}
	return nil
}

func revealedAttack(hand []duel.Card, name string) duel.Card {
	card := duel.Card{Name: name}
	for _, visible := range hand {
		if visible.Cloaked || visible.Name != name {
			continue
		}
		if card.TemplateID != 0 && (visible.EnchantID != card.EnchantID || visible.TemplateID != card.TemplateID) {
			return duel.Card{Name: name}
		}
		card = visible
	}
	return card
}

func estimate(name string, t duel.TargetPredict) duel.TurnChange {
	return duel.TurnChange{Name: name, Min: t.Min, Max: t.Max, CritMin: t.CritMin, CritMax: t.CritMax,
		School: t.FinalSchool, CriticalChance: t.CriticalChance, Accuracy: t.Accuracy}
}

// Re-evaluate the full spell through each action, so each target gets only
// the changes that actually affected it, including changes later cancelled.
func (e *Engine) forecastCast(ev combatlog.Event) {
	h := &e.turn
	c := &h.cast
	c.spell, _, _, c.supported = resolveCardSpell(c.card, c.caster, e.db)
	if !c.supported || len(h.frames) < 2 {
		return
	}
	var last []duel.TargetPredict
	var names []string
	for i, frame := range h.frames {
		p := member(&frame.state, ev.CasterGID)
		next := predictCards(&frame.state, *p, []duel.Card{c.card}, e.db, e.tracker)[0].Targets
		for j := range next {
			t := &next[j]
			t.Forecast, t.Steps = nil, nil
			if i == 0 {
				continue
			}
			prior := last[j]
			t.Changes = prior.Changes
			if !changed(prior, *t) {
				continue
			}
			if len(t.Changes) == 0 {
				t.Changes = []duel.TurnChange{estimate("Planning", prior)}
			}
			t.Changes = append(t.Changes, estimate(frame.name, *t))
			if !slices.Contains(names, frame.name) {
				names = append(names, frame.name)
			}
		}
		last = next
	}
	if len(names) == 0 {
		return
	}
	c.targets = last
	h.attacks = maps.Clone(h.attacks)
	if h.attacks == nil {
		h.attacks = make(map[uint64]duel.AttackPreview)
	}
	preview := duel.AttackPreview{DuelID: ev.DuelID, Round: ev.Round, CasterGID: ev.CasterGID, Card: c.card, BaseCard: c.card.TemplateID == 0, Targets: last}
	if len(names) == 1 {
		preview.BladeName = names[0]
	}
	h.attacks[ev.CasterGID] = preview
	if ev.CasterGID == e.preview.caster && !isHealing(last[0]) {
		e.preview.last = &preview
	}
}

func (e *Engine) startCast(ev combatlog.Event) {
	h := &e.turn
	h.action++
	h.cast = resolvedCast{}
	p := member(h.current(), ev.CasterGID)
	if p == nil {
		return
	}
	card := revealedAttack(p.Hand, ev.SpellName)
	if last := e.preview.last; last != nil && last.CasterGID == p.GID && last.Round == ev.Round && last.Card.Name == ev.SpellName && last.Card.TemplateID != 0 {
		card = last.Card
	}
	h.cast = resolvedCast{caster: *p, card: card, hits: make(map[uint64]int), applied: make(map[uint64][]*combatdb.Effect)}
	e.forecastCast(ev)
	if sp := e.db.LookupName(ev.SpellName); sp != nil {
		if effects := globalEffects(sp); len(effects) > 0 || sp.TypeName == "Global" {
			h.edit(ev.SpellName).Globals = effects
		}
	}
}

// Match each confirmed line once. Tri-school effects can have identical
// amounts and are emitted in template order, separately per recipient.
func (e *Engine) applyModifier(live *duel.Duel, ev *combatlog.Event) {
	h := &e.turn
	m := ev.Modifier
	if m == nil && ev.Kind == combatlog.EventBladeApplied {
		m = &combatlog.Modifier{Type: "kModifyOutgoingDamage", Param: int32(ev.ObservedAmount), Kind: "charm"}
	}
	target := member(h.current(), ev.TargetGID)
	caster := member(h.current(), ev.CasterGID)
	if m == nil || target == nil || caster == nil {
		return
	}
	if h.cast.applied == nil || h.cast.caster.GID != ev.CasterGID || h.cast.card.Name != ev.SpellName {
		h.action++
		h.cast = resolvedCast{caster: *caster, card: revealedAttack(caster.Hand, ev.SpellName), applied: make(map[uint64][]*combatdb.Effect)}
	}
	if ev.Kind == combatlog.EventPipsChanged {
		adjustPips(member(h.edit(ev.SpellName), ev.TargetGID), m.Type, m.Param)
		return
	}
	if ev.Kind == combatlog.EventEffectRemoved {
		if m.Type == "kRemoveAura" {
			clearAura(member(h.edit(ev.SpellName), ev.TargetGID))
			return
		}
		for i := len(target.Effects) - 1; i >= 0; i-- {
			old := target.Effects[i]
			if old.EffectType != duel.EffectTypeID(m.Type) {
				continue
			}
			if m.Kind == "overtime" {
				// The resolver reports remaining rounds, after the start-of-turn tick.
				if old.Kind != "overtime" || (old.RoundsLeft != int(m.Param) && old.RoundsLeft-1 != int(m.Param)) {
					continue
				}
			} else if !isHangingSource(old) {
				continue
			} else if old.EffectType == 26 || old.EffectType == 30 {
				if old.ConvertTo != duel.ConversionSchool(m.Param) {
					continue
				}
			} else if old.AmountPct != float64(m.Param) && old.AmountFlat != float64(m.Param) {
				continue
			}
			p := member(h.edit(ev.SpellName), ev.TargetGID)
			p.Effects = slices.Delete(slices.Clone(p.Effects), i, i+1)
			break
		}
		return
	}
	sp := e.db.SpellByTemplateID(uint32(h.cast.card.TemplateID))
	if sp == nil {
		sp = e.db.LookupName(ev.SpellName)
	}
	if sp == nil {
		return
	}
	seen := h.cast.applied[ev.TargetGID]
	for _, mod := range simpleEffects(sp.Effects) {
		if mod.Type != m.Type || slices.Contains(seen, mod) || mod.Target == "kGlobal" {
			continue
		}
		if mod.Target == "kSelf" && ev.TargetGID != ev.CasterGID {
			continue
		}
		if strings.HasPrefix(mod.Target, "kEnemy") && caster.TeamID == target.TeamID ||
			strings.HasPrefix(mod.Target, "kFriendly") && caster.TeamID != target.TeamID {
			continue
		}
		enchant := uint64(0)
		for _, card := range caster.Hand {
			if card.TemplateID == uint64(sp.TemplateID) && card.EnchantID != 0 && e.enchantedParam(mod, card.EnchantID) == m.Param && mod.Param != m.Param {
				enchant = card.EnchantID
				break
			}
		}
		effect, ok := modifier(sp, mod, m.Param, m.Kind, enchant)
		if !ok {
			continue
		}
		p := member(h.edit(ev.SpellName), ev.TargetGID)
		if m.Kind == "aura" && len(seen) == 0 {
			clearAura(p)
		}
		if isOverTimeEffect(effect) {
			effect.CasterGID = ev.CasterGID
		}
		addEffect(p, effect)
		m.School = mod.DamageSchool
		h.cast.applied[ev.TargetGID] = append(seen, mod)
		if isOverTimeEffect(effect) {
			e.placeOverTime(ev)
		}
		return
	}
	// Random and conditional templates can omit the resolved school. Only
	// use it when the actual recipient has one unambiguous matching effect.
	match := observedModifier(live, ev, uint64(sp.TemplateID))
	if match == nil || slices.ContainsFunc(target.Effects, func(old duel.Effect) bool {
		return old.SpellID == match.SpellID && old.EffectType == match.EffectType && old.DamageType == match.DamageType
	}) {
		return
	}
	p := member(h.edit(ev.SpellName), ev.TargetGID)
	if m.Kind == "aura" {
		clearAura(p)
	}
	addEffect(p, *match)
	m.School = string(SchoolFromID(match.DamageType))
}

func observedModifier(live *duel.Duel, ev *combatlog.Event, template uint64) *duel.Effect {
	if live == nil || live.Round != ev.Round || ev.Modifier == nil || template == 0 {
		return nil
	}
	actual := member(live, ev.TargetGID)
	if actual == nil {
		return nil
	}
	var match *duel.Effect
	for i := range actual.Effects {
		active := &actual.Effects[i]
		if active.SpellID != template || active.EffectType != duel.EffectTypeID(ev.Modifier.Type) ||
			active.AmountPct != float64(ev.Modifier.Param) || active.AmountPct == 0 || active.Cloaked {
			continue
		}
		if match != nil {
			return nil
		}
		match = active
	}
	return match
}

// A pure DoT/HoT has no initial HP delta. Its cast still uses the
// outgoing modifiers, but leaves target wards for the actual tick.
func (e *Engine) placeOverTime(ev *combatlog.Event) {
	h := &e.turn
	c := &h.cast
	if !c.supported || c.hits[ev.TargetGID] > 0 || c.spell.OverTime != nil && c.spell.OverTime.HasInitial {
		return
	}
	for _, target := range c.targets {
		if target.GID == ev.TargetGID {
			ev.Changes = target.Changes
			break
		}
	}
	caster := CasterFromParticipant(c.caster, h.current())
	used, _ := combat.EffectsAfterHit(c.spell, caster, combat.Target{}, RulesFromDuel(h.current()), nil)
	if len(used) > 0 {
		p := member(h.current(), ev.CasterGID)
		p.Effects = slices.DeleteFunc(slices.Clone(p.Effects), func(m duel.Effect) bool { return used[m.Order] })
	}
}

func (h *turnHistory) resolveTick(ev combatlog.Event) {
	target := member(h.current(), ev.TargetGID)
	if target == nil {
		return
	}
	heal := ev.Kind == combatlog.EventHoTTick
	if h.ticked[target.GID] == nil {
		h.ticked[target.GID] = make(map[int]bool)
	}
	for _, effect := range target.Effects {
		if !isOverTimeEffect(effect) || isHealOverTimeEffect(effect) != heal || h.ticked[target.GID][effect.Order] {
			continue
		}
		h.ticked[target.GID][effect.Order] = true
		school := SchoolFromID(effect.DamageType)
		amount := effectBaseTick(effect)
		if amount <= 0 || school == "" {
			return
		}
		t, _, _ := TargetFromParticipant(*target, school, nil)
		if len(t.Effects) == 0 {
			return
		}
		rules := RulesFromDuel(h.current())
		pierce, _ := tickPierce(h.current(), target.TeamID, school, effect.CasterGID)
		left := combat.EffectsAfterTick(school, heal, amount, pierce, t, rules)
		if !slices.Equal(t.Effects, left) {
			h.action++
			p := member(h.edit(effect.Name+" · tick"), ev.TargetGID)
			updateWards(p, t.Effects, left)
		}
		return
	}
}

func (e *Engine) resolveHit(ev *combatlog.Event) {
	h := &e.turn
	c := &h.cast
	if !c.supported || c.caster.GID != ev.CasterGID || c.card.Name != ev.SpellName {
		return
	}
	// A spell can cleanse a weakness or break a shield before its first
	// hit. Freeze the caster here for all targets of the same area spell.
	if c.reforecast && len(c.hits) == 0 {
		c.caster = *member(h.current(), ev.CasterGID)
		e.forecastCast(*ev)
	}
	sp := c.spell
	heal := sp.Type == combat.SpellHealing || sp.Type == combat.SpellHealOverTime
	if heal != (ev.Kind == combatlog.EventHeal) {
		return
	} // drain return
	target := member(h.current(), ev.TargetGID)
	if target == nil {
		return
	}
	n := c.hits[ev.TargetGID]
	c.hits[ev.TargetGID]++
	if n == 0 {
		for _, t := range c.targets {
			if t.GID == ev.TargetGID {
				ev.Changes = t.Changes
				ev.BaseCard = len(ev.Changes) > 0 && c.card.TemplateID == 0
				if len(ev.Changes) > 0 && (t.SpellType == "direct_damage" || t.SpellType == "drain" || t.SpellType == "healing" || sp.PerPip != nil && sp.PerPip.OverTimeRounds == 0) {
					ev.PredictedMin, ev.PredictedMax = t.Min, t.Max
					ev.PredictedCritMin, ev.PredictedCritMax = t.CritMin, t.CritMax
					within, delta := combatlog.CompareWithPrediction(ev.ObservedAmount, t)
					ev.WithinPredicted, ev.DeltaFromPred = &within, delta
				}
				break
			}
		}
	}
	if sp.MultiHit != nil && n < len(sp.MultiHit.Hits) {
		hit := sp.MultiHit.Hits[n]
		sp.DamageSchool, sp.Min = hit.School, hit.Min
	}
	if sp.OverTime != nil {
		sp.Min = sp.OverTime.InitialMin
	}
	var outgoing *float64
	if ev.Hit != nil && len(ev.Hit.Stages) > 0 && ev.Hit.Stages[0].Name == "Outgoing" {
		amount := float64(ev.Hit.Stages[0].Amount)
		outgoing = &amount
	}
	caster := CasterFromParticipant(c.caster, h.current())
	t, _, _ := TargetFromParticipant(*target, sp.EffectiveDamageSchool(), nil)
	if len(caster.Effects) == 0 && len(t.Effects) == 0 {
		return
	}
	used, remaining := combat.EffectsAfterHit(sp, caster, t, RulesFromDuel(h.current()), outgoing)
	if len(used) == 0 && slices.Equal(remaining, t.Effects) {
		return
	}
	next := h.edit(ev.SpellName + " · effects spent")
	p := member(next, ev.CasterGID)
	p.Effects = slices.DeleteFunc(slices.Clone(p.Effects), func(m duel.Effect) bool { return used[m.Order] })
	updateWards(member(next, ev.TargetGID), t.Effects, remaining)
}

func updateWards(p *duel.Participant, before, remaining []combat.Effect) {
	wards := make(map[int]bool)
	for _, w := range before {
		wards[w.Order] = true
	}
	left := make(map[int]combat.Effect)
	for _, w := range remaining {
		left[w.Order] = w
	}
	p.Effects = slices.DeleteFunc(slices.Clone(p.Effects), func(m duel.Effect) bool {
		_, ok := left[m.Order]
		return wards[m.Order] && !ok
	})
	for i, m := range p.Effects {
		if w, ok := left[m.Order]; ok && (w.Kind == combat.Absorb || w.Kind == combat.HealAbsorb) {
			p.Effects[i].AmountFlat = w.Amount
		}
	}
}

func (e *Engine) resolveTurn(live *duel.Duel, events []combatlog.Event) {
	h := &e.turn
	if len(h.frames) == 0 || e.db == nil {
		return
	}
	for i := range events {
		ev := &events[i]
		if ev.Source != combatlog.SourceClientLog || ev.DuelID != h.current().DuelID || ev.Round != h.current().Round {
			continue
		}
		switch ev.Kind {
		case combatlog.EventCast:
			e.startCast(*ev)
		case combatlog.EventEffectAdded, combatlog.EventBladeApplied, combatlog.EventEffectRemoved, combatlog.EventPipsChanged:
			e.applyModifier(live, ev)
			if ev.Kind == combatlog.EventEffectRemoved || ev.Kind == combatlog.EventPipsChanged {
				h.cast.reforecast = true
			}
		case combatlog.EventDoTTick, combatlog.EventHoTTick:
			h.resolveTick(*ev)
		case combatlog.EventDamage, combatlog.EventHeal:
			e.resolveHit(ev)
		}
	}
}

// FinishTurn handles resolver lines that arrive after the duel leaves memory.
func (e *Engine) FinishTurn(events []combatlog.Event) map[uint64]duel.AttackPreview {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.resolveTurn(nil, events)
	for _, event := range events {
		e.log.AppendEvent(event)
	}
	return e.turn.attacks
}
