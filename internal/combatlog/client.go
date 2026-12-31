package combatlog

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"wizoracle/internal/duel"
)

// ClientLog tails the game's local resolver trace. The in-memory HP snapshot
// already contains the whole turn's result before either spell animates.
type ClientLog struct {
	Path      string
	resolver  logCursor
	phases    logCursor
	local     LocalBattle
	duelID    uint64
	owners    map[uint32]uint64
	action    clientAction
	modifiers []appliedModifier
}

type logCursor struct {
	file   os.FileInfo
	offset int64
}

// The planning window prints the low 32 bits of the resolver's duel ID.
// A nearby duel can have a perfectly valid participant list and stats too.
type LocalBattle struct {
	ID    uint32
	Ended bool
}

func (c *ClientLog) LocalBattle() LocalBattle {
	c.phases.read(c.Path, func() { c.local = LocalBattle{} }, func(line []byte) {
		if !bytes.Contains(line, []byte(", Local Player's Duel)")) {
			return
		}
		_, msg, ok := strings.Cut(string(line), "] ClientDuel ")
		if !ok {
			return
		}
		header, phase, ok := strings.Cut(strings.TrimSpace(msg), ": CombatPlanningPhaseWindow::HandleCombatPhase(kPhase_")
		if !ok {
			return
		}
		id, err := strconv.ParseUint(strings.TrimPrefix(header, "Duel "), 10, 32)
		if err != nil || id == 0 {
			return
		}
		phase, _, ok = strings.Cut(phase, ", Local Player's Duel)")
		if ok {
			c.local = LocalBattle{ID: uint32(id), Ended: phase == "Ended"}
		}
	})
	return c.local
}

type clientAction struct {
	round, seat       int
	caster            uint64
	spell             string
	confirmed         bool
	critical, blocked *bool
	pending           string
	target            uint64
	stages            []HitStage
	resist            string
}

type appliedModifier struct {
	target  uint64
	name    string
	aura    bool
	percent int
}

// Read only complete lines, including a bounded lookback when attaching
// mid-round. Rotation, truncation and a new duel invalidate partial actions.
func (c *ClientLog) Read(d *duel.Duel) []Event {
	if d == nil || d.DuelID == 0 || c.Path == "" {
		return nil
	}
	if c.duelID != d.DuelID {
		c.resolver = logCursor{}
		c.duelID = d.DuelID
		c.owners = make(map[uint32]uint64)
	}
	// A defeated unit can leave the snapshot before its final ModifyHealth
	// line arrives. Retain only unique owner IDs within this duel. Seats
	// can be reused, so caster lookup still uses the live roster.
	for _, p := range d.Participants {
		if p.GID == 0 {
			continue
		}
		id := uint32(p.GID)
		if prior, seen := c.owners[id]; seen && prior != p.GID {
			c.owners[id] = 0
		} else {
			c.owners[id] = p.GID
		}
	}
	var events []Event
	c.resolver.read(c.Path, func() {
		c.action = clientAction{}
		c.modifiers = nil
	}, func(line []byte) {
		if !bytes.Contains(line, []byte("CombatDetails")) && !bytes.Contains(line, []byte("CombatResolver")) && !bytes.Contains(line, []byte("CORE_SEER")) {
			return
		}
		if ev, ok := c.parse(d, strings.TrimSpace(string(line))); ok {
			events = append(events, ev)
		}
	})
	return events
}

func (c *logCursor) read(path string, reset func(), consume func([]byte)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return
	}
	const window = 16 << 20
	if c.file == nil || !os.SameFile(info, c.file) || info.Size() < c.offset || info.Size()-c.offset > window {
		c.offset = max(0, info.Size()-window)
		reset()
	}
	c.file = info
	if c.offset == info.Size() {
		return
	}
	data, err := io.ReadAll(io.NewSectionReader(f, c.offset, info.Size()-c.offset))
	if err != nil {
		return
	}
	for {
		line, rest, ok := bytes.Cut(data, []byte{'\n'})
		if !ok {
			break
		}
		c.offset += int64(len(line) + 1)
		data = rest
		if len(line) <= 2048 {
			consume(line)
		}
	}
}

// The resolver prints sub-circle seats for casters and the low 32 bits
// of owner IDs for HP changes. Reject ambiguous or missing participants.
func participantID(d *duel.Duel, match func(duel.Participant) bool) uint64 {
	var gid uint64
	for _, p := range d.Participants {
		if match(p) {
			if gid != 0 {
				return 0
			}
			gid = p.GID
		}
	}
	return gid
}

func (c *ClientLog) parse(d *duel.Duel, line string) (Event, bool) {
	_, line, ok := strings.Cut(line, "] ")
	if !ok {
		return Event{}, false
	}
	channel, msg, ok := strings.Cut(line, " ")
	if !ok {
		return Event{}, false
	}
	msg = strings.TrimSpace(msg)
	a := &c.action
	if channel == "CombatDetails" && strings.HasPrefix(msg, "CombatResolver::ResolveCombatRound.") {
		previousRound := a.round
		*a = clientAction{}
		var id uint64
		var seat, round int
		header, spell, ok := strings.Cut(msg, " Spell:")
		n, err := fmt.Sscanf(header, "CombatResolver::ResolveCombatRound. Duel ID:%d Round:%d Caster:%d", &id, &round, &seat)
		if !ok || n != 3 || err != nil || id != d.DuelID || round < 1 || round > d.Round+1 {
			return Event{}, false
		}
		if previousRound != round {
			c.modifiers = nil
		}
		gid := participantID(d, func(p duel.Participant) bool { return p.SubCircle == seat })
		*a = clientAction{round: round, seat: seat, spell: spell, caster: gid}
		return Event{}, false
	}
	if a.round == 0 {
		return Event{}, false
	}
	ev := Event{DuelID: d.DuelID, Round: a.round, Phase: "Execution", Source: SourceClientLog, Confidence: "high", CasterGID: a.caster, SpellName: a.spell}
	if channel == "CombatDetails" && a.confirmed {
		if strings.HasPrefix(msg, "CombatParticipant::") {
			return c.modifierEvent(d, ev, msg)
		}
		c.observeEffect(d, msg, &ev)
		return ev, ev.Modifier != nil && ev.TargetGID != 0
	}
	if channel == "CombatResolver" && a.target != 0 && strings.HasPrefix(msg, "StatRebalance. Target SC[") {
		var seat int
		var factor float64
		_, value, found := strings.Cut(msg, "sAppliedMultiplier = ")
		_, seatErr := fmt.Sscanf(msg, "StatRebalance. Target SC[%d]", &seat)
		_, factorErr := fmt.Sscanf(value, "%f", &factor)
		if found && seatErr == nil && factorErr == nil && factor != 1 && participantID(d, func(p duel.Participant) bool { return p.SubCircle == seat }) == a.target {
			a.resist = fmt.Sprintf("Resist ×%.3g", factor)
		}
		return Event{}, false
	}
	if channel == "CombatResolver" && strings.HasPrefix(msg, "PerformEffect. Crit Hit was Blocked.") {
		blocked := true
		a.blocked = &blocked
		a.critical = nil
		return Event{}, false
	}
	if channel == "CombatResolver" && strings.HasPrefix(msg, "ProcessCriticalHitEffect.") {
		blocked := strings.Contains(msg, "Crit.Blocked:1")
		crit := !blocked && strings.Contains(msg, "Crit.Blocked:0")
		a.critical, a.blocked = &crit, &blocked
		var before float64
		if _, err := fmt.Sscanf(msg, "ProcessCriticalHitEffect. curEffectParam:%f", &before); err == nil {
			a.addStage(a.defenseLabel("Before crit"), int(before))
		}
		if _, after, ok := strings.Cut(msg, "newEffectParam:"); ok && crit {
			if n, err := strconv.Atoi(after); err == nil {
				a.addStage("Critical", n)
			}
		}
		return Event{}, false
	}
	if channel != "CORE_SEER" {
		return Event{}, false
	}
	switch {
	case strings.Contains(msg, "Combat Results Received"), strings.HasPrefix(msg, "{IsSim:1}"):
		*a = clientAction{}
		c.modifiers = nil
	case strings.HasPrefix(msg, "{IsSim:0} Participant (sc "):
		if a.caster != 0 && a.spell == "None" && msg == fmt.Sprintf("{IsSim:0} Participant (sc %d) chose to pass.", a.seat) {
			ev.Kind, ev.SpellName = EventPass, ""
			*a = clientAction{}
			return ev, true
		}
		prefix := fmt.Sprintf("{IsSim:0} Participant (sc %d) cast spell ", a.seat)
		if a.caster != 0 && !a.confirmed && msg == prefix+a.spell && a.spell != "None" {
			a.confirmed = true
			ev.Kind = EventCast
			return ev, true
		}
	case strings.HasPrefix(msg, "ProcessDamageOrHealOverTime modifying health"):
		// These run before the acting participant casts. No caster ID
		// is present, so never credit these ticks to the next spell.
		a.pending = "tick"
	case strings.Contains(msg, "modifying health"):
		a.pending = ""
		if !a.confirmed {
			break
		}
		switch msg {
		case "ProcessDamage modifying health, spell " + a.spell:
			a.pending = "damage"
		case "ProcessStealHealth modifying health, spell " + a.spell:
			a.pending = "drain"
		case "ProcessHeal modifying health spell " + a.spell:
			a.pending = "heal"
		}
	case strings.HasPrefix(msg, "ModifyHealth called ") && a.pending != "":
		pending := a.pending
		a.pending = ""
		var owner uint32
		var hp, delta int
		n, err := fmt.Sscanf(msg, "ModifyHealth called OwnerID:%d, m_playerHealth:%d, a_deltaHealth:%d", &owner, &hp, &delta)
		if err != nil || n != 3 || delta == 0 && pending != "damage" && pending != "drain" {
			return Event{}, false
		}
		if gid, seen := c.owners[owner]; seen {
			ev.TargetGID = gid
		} else {
			ev.TargetGID = participantID(d, func(p duel.Participant) bool { return uint32(p.GID) == owner })
		}
		if ev.TargetGID == 0 {
			return Event{}, false
		}
		heal := delta > 0
		ev.Kind = EventDamage
		if heal {
			ev.Kind = EventHeal
		} else {
			delta = -delta
		}
		ev.ObservedAmount = float64(delta)
		after := max(0, hp-delta)
		if heal {
			after = hp + delta
			for _, p := range d.Participants {
				if p.GID == ev.TargetGID && p.MaxHP > 0 {
					after = min(p.MaxHP, after)
				}
			}
		}
		ev.Hit = &HitDetails{BeforeHP: hp, AfterHP: after}
		if pending == "tick" {
			ev.CasterGID, ev.SpellName = 0, ""
			ev.Kind = EventDoTTick
			if ev.TargetGID != a.caster {
				return Event{}, false
			}
			if heal {
				ev.Kind = EventHoTTick
			}
		} else {
			if heal != (pending == "heal" || pending == "return") {
				return Event{}, false
			}
			ev.Critical, ev.Blocked = a.critical, a.blocked
			a.critical, a.blocked = nil, nil
			if a.target == ev.TargetGID && pending != "return" {
				label := "Hit"
				if heal {
					label = "Heal"
				}
				a.addStage(a.defenseLabel(label), delta)
				ev.Hit.Stages = a.stages
			}
			a.stages = nil
			a.target = 0
			if pending == "drain" && ev.Kind == EventDamage {
				a.pending = "return"
			}
			if pending == "return" && ev.TargetGID != a.caster {
				return Event{}, false
			}
		}
		return ev, true
	}
	return Event{}, false
}

func (c *ClientLog) modifierEvent(d *duel.Duel, ev Event, msg string) (Event, bool) {
	operation, body, _ := strings.Cut(msg, ". ")
	m := &Modifier{}
	ev.Kind = EventEffectAdded
	switch operation {
	case "CombatParticipant::AddAuraEffect":
		m.Kind = "aura"
	case "CombatParticipant::AddHangingEffect":
		switch {
		case strings.Contains(body, " Charm:Yes "):
			m.Kind = "charm"
			body = strings.Replace(body, " Charm:Yes", "", 1)
		case strings.Contains(body, " Charm:No "):
			m.Kind = "ward"
			body = strings.Replace(body, " Charm:No", "", 1)
		default:
			return Event{}, false
		}
	case "CombatParticipant::RemoveCharmByDisposition":
		ev.Kind, m.Kind = EventEffectRemoved, "charm"
	case "CombatParticipant::RemoveWardByDisposition":
		ev.Kind, m.Kind = EventEffectRemoved, "ward"
	case "CombatParticipant::RemoveOverTimeByDisposition":
		ev.Kind, m.Kind = EventEffectRemoved, "overtime"
	default:
		return Event{}, false
	}
	if ev.Kind == EventEffectRemoved {
		// Some resolver versions prefix successful removals. The anchored
		// Target scan below also rejects "NOT REMOVED" attempts.
		body = strings.TrimPrefix(body, "REMOVED ")
	}
	var seat int
	if _, err := fmt.Sscanf(body, "Target:%d Effect:%s Param:%d", &seat, &m.Type, &m.Param); err != nil {
		return Event{}, false
	}
	ev.TargetGID = participantID(d, func(p duel.Participant) bool { return p.SubCircle == seat })
	if ev.TargetGID == 0 {
		return Event{}, false
	}
	ev.Modifier = m
	if m.Type == "kModifyOutgoingDamage" && m.Kind == "charm" && m.Param > 0 && ev.Kind == EventEffectAdded {
		ev.Kind, ev.ObservedAmount = EventBladeApplied, float64(m.Param)
	}
	if m.Type == "kModifyIncomingDamage" {
		aura := m.Kind == "aura"
		if aura || ev.Kind == EventEffectRemoved {
			for i := len(c.modifiers) - 1; i >= 0; i-- {
				old := c.modifiers[i]
				if old.target == ev.TargetGID && old.aura == aura && (aura || old.percent == int(m.Param)) {
					c.modifiers = append(c.modifiers[:i], c.modifiers[i+1:]...)
					if !aura {
						break
					}
				}
			}
		}
		if ev.Kind == EventEffectAdded {
			c.modifiers = append(c.modifiers, appliedModifier{ev.TargetGID, ev.SpellName, aura, int(m.Param)})
		}
	}
	return ev, true
}

func (a *clientAction) defenseLabel(fallback string) string {
	if a.resist == "" {
		return fallback
	}
	label := a.resist
	a.resist = ""
	return label
}

func (a *clientAction) addStage(name string, amount int) {
	if a.target == 0 || len(a.stages) > 0 && a.stages[len(a.stages)-1].Amount == amount {
		return
	}
	a.stages = append(a.stages, HitStage{Name: name, Amount: amount})
}

// Track the resolver's per-target value. An aura or ward placed by an
// earlier actor can already be gone by the time the HP snapshot arrives.
func (c *ClientLog) observeEffect(d *duel.Duel, msg string, ev *Event) {
	a := &c.action
	operation, body, ok := strings.Cut(msg, ". ")
	if !ok {
		return
	}
	var seat, param, caster int
	var effect string
	switch operation {
	case "EffectTargetPairList::ProcessTargets", "CombatResolver::ProcessMultiroundWards", "CombatResolver::ProcessWards":
	default:
		return
	}
	if _, err := fmt.Sscanf(body, "Caster:%d Target:%d Effect:%s Param:%d", &caster, &seat, &effect, &param); err != nil || caster != a.seat {
		return
	}
	target := participantID(d, func(p duel.Participant) bool { return p.SubCircle == seat })
	if operation == "EffectTargetPairList::ProcessTargets" {
		a.stages = nil
		a.resist = ""
		a.target = 0
		a.critical, a.blocked = nil, nil
		switch effect {
		case "kModifyPips", "kModifyPowerPips":
			ev.Kind, ev.TargetGID = EventPipsChanged, target
			ev.Modifier = &Modifier{Type: effect, Param: int32(param), Kind: "pip"}
		case "kRemoveAura":
			ev.Kind, ev.TargetGID = EventEffectRemoved, target
			ev.Modifier = &Modifier{Type: effect, Kind: "aura"}
		case "kDamage", "kDamageNoCrit", "kStealHealth", "kHeal", "kHealPercent":
			a.target = target
			a.addStage("Outgoing", param)
		}
		return
	}
	if target != a.target || len(a.stages) == 0 {
		return
	}
	previous := a.stages[len(a.stages)-1].Amount
	if previous == param {
		return
	}
	aura := operation == "CombatResolver::ProcessMultiroundWards"
	name := "Ward"
	if aura {
		name = "Aura"
	}
	for i := len(c.modifiers) - 1; i >= 0; i-- {
		m := c.modifiers[i]
		if m.target == target && m.aura == aura && previous*(100+m.percent)/100 == param {
			name = fmt.Sprintf("%s %+.0f%%", m.name, float64(m.percent))
			if !aura {
				c.modifiers = append(c.modifiers[:i], c.modifiers[i+1:]...)
			}
			break
		}
	}
	a.addStage(name, param)
}
