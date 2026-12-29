package combatlog

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"wizoracle/internal/duel"
)

// ClientLog tails the game's local resolver trace. The in-memory HP snapshot
// already contains the whole turn's result before either spell animates.
type ClientLog struct {
	Path   string
	file   os.FileInfo
	offset int64
	duelID uint64
	action clientAction
}

type clientAction struct {
	round, seat       int
	caster            uint64
	spell             string
	confirmed         bool
	critical, blocked *bool
	pending           string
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
	const window = 2 << 20
	if c.duelID != d.DuelID || c.file == nil || !os.SameFile(info, c.file) || info.Size() < c.offset || info.Size()-c.offset > window {
		c.offset = max(0, info.Size()-window)
		c.action = clientAction{}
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
		if len(line) > 2048 {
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
		*a = clientAction{}
		var id uint64
		var seat, round int
		header, spell, ok := strings.Cut(msg, " Spell:")
		n, err := fmt.Sscanf(header, "CombatResolver::ResolveCombatRound. Duel ID:%d Round:%d Caster:%d", &id, &round, &seat)
		if !ok || n != 3 || err != nil || id != d.DuelID || round < 1 || round > d.Round+1 {
			return Event{}, false
		}
		gid := participantID(d, func(p duel.Participant) bool { return p.SubCircle == seat })
		*a = clientAction{round: round, seat: seat, spell: spell, caster: gid}
		return Event{}, false
	}
	if a.round == 0 {
		return Event{}, false
	}
	if channel == "CombatResolver" && strings.HasPrefix(msg, "ProcessCriticalHitEffect.") {
		blocked := strings.Contains(msg, "Crit.Blocked:1")
		crit := !blocked && strings.Contains(msg, "Crit.Blocked:0")
		a.critical, a.blocked = &crit, &blocked
		return Event{}, false
	}
	if channel != "CORE_SEER" {
		return Event{}, false
	}
	ev := Event{DuelID: d.DuelID, Round: a.round, Phase: "Execution", Source: SourceClientLog, Confidence: "high", CasterGID: a.caster, SpellName: a.spell}
	switch {
	case strings.Contains(msg, "Combat Results Received"), strings.HasPrefix(msg, "{IsSim:1}"):
		*a = clientAction{}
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
