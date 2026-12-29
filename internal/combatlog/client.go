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
	file      os.FileInfo
	offset    int64
	duelID    uint64
	action    clientAction
	modifiers []appliedModifier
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
	f, err := os.Open(c.Path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	const window = 16 << 20
	if c.duelID != d.DuelID || c.file == nil || !os.SameFile(info, c.file) || info.Size() < c.offset || info.Size()-c.offset > window {
		c.offset = max(0, info.Size()-window)
		c.action = clientAction{}
		c.modifiers = nil
		c.duelID = d.DuelID
	}
	c.file = info
	if c.offset == info.Size() {
		return nil
	}
	data, err := io.ReadAll(io.NewSectionReader(f, c.offset, info.Size()-c.offset))
	if err != nil {
		return nil
	}
	var events []Event
	for {
		line, rest, ok := bytes.Cut(data, []byte{'\n'})
		if !ok {
			break
		}
		c.offset += int64(len(line) + 1)
		data = rest
		if len(line) > 2048 || !bytes.Contains(line, []byte("CombatDetails")) && !bytes.Contains(line, []byte("CombatResolver")) && !bytes.Contains(line, []byte("CORE_SEER")) {
			continue
		}
		if ev, ok := c.parse(d, strings.TrimSpace(string(line))); ok {
			events = append(events, ev)
		}
	}
	return events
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
		if strings.HasPrefix(msg, "CombatParticipant::AddHangingEffect.") {
			var seat, percent int
			_, err := fmt.Sscanf(msg, "CombatParticipant::AddHangingEffect. Target:%d Effect:kModifyOutgoingDamage Charm:Yes Param:%d", &seat, &percent)
			if err == nil && percent > 0 {
				ev.TargetGID = participantID(d, func(p duel.Participant) bool { return p.SubCircle == seat })
				ev.Kind = EventBladeApplied
				ev.ObservedAmount = float64(percent)
				return ev, ev.TargetGID != 0
			}
		}
		c.observeEffect(d, msg)
		return Event{}, false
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
		ev.TargetGID = participantID(d, func(p duel.Participant) bool { return uint32(p.GID) == owner })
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
func (c *ClientLog) observeEffect(d *duel.Duel, msg string) {
	a := &c.action
	operation, body, ok := strings.Cut(msg, ". ")
	if !ok {
		return
	}
	var seat, param, caster int
	var effect string
	switch operation {
	case "CombatParticipant::AddAuraEffect", "CombatParticipant::AddHangingEffect":
		body = strings.Replace(body, " Charm:No", "", 1)
		if _, err := fmt.Sscanf(body, "Target:%d Effect:%s Param:%d", &seat, &effect, &param); err != nil || effect != "kModifyIncomingDamage" {
			return
		}
		target := participantID(d, func(p duel.Participant) bool { return p.SubCircle == seat })
		c.modifiers = append(c.modifiers, appliedModifier{target, a.spell, operation == "CombatParticipant::AddAuraEffect", param})
		return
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
