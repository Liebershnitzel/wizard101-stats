package main

import (
	"fmt"
	"image"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

// Keep confirmed results for one encounter, including participants who have
// already left the circle. Only the poll goroutine writes the journal.
type battleJournal struct {
	duelID uint64
	roster map[uint64]duel.Participant
	events []combatlog.Event
	ended  time.Time
}

type castRecord struct {
	action  combatlog.Event
	results []combatlog.Event
}

type combatantReport struct {
	unit                           duel.Participant
	name                           string
	casts                          []*castRecord
	received                       []combatlog.Event
	revealed                       []string
	dealt, taken, toPlayer, healed int
}

type battleReport struct {
	id, player uint64
	round      int
	planning   bool
	until      time.Time
	units      map[uint64]*combatantReport
	order      []*combatantReport
	snap       *duel.Snapshot
	db         *spelldb.DB
	icon       func(*combatdb.Spell) image.Image
}

func (j *battleJournal) observe(s *duel.Snapshot, events []combatlog.Event, enemyName func(uint64) string) {
	if s.Duel.DuelID != j.duelID || j.roster == nil {
		*j = battleJournal{duelID: s.Duel.DuelID, roster: make(map[uint64]duel.Participant)}
	}
	for _, p := range s.Duel.Participants {
		if p.GID != 0 {
			if p.Name == "" {
				p.Name = j.roster[p.GID].Name
			}
			if p.Name == "" && !p.IsPlayer && enemyName != nil {
				p.Name = enemyName(p.TemplateID)
			}
			j.roster[p.GID] = p
		}
	}
	j.record(events, s.Duel.Round)
}

// Advance the roster only from a matching pre-hit HP value. A later
// snapshot supersedes these hits, including any unlogged heals or revives.
func (j *battleJournal) record(events []combatlog.Event, round int) {
	for _, ev := range events {
		if ev.DuelID != j.duelID || ev.Source != combatlog.SourceClientLog {
			continue
		}
		j.events = append(j.events, ev)
		if ev.Hit == nil || ev.Round < round {
			continue
		}
		if p, ok := j.roster[ev.TargetGID]; ok && p.HP == ev.Hit.BeforeHP {
			p.HP = ev.Hit.AfterHP
			j.roster[ev.TargetGID] = p
		}
	}
}

func (j *battleJournal) report(s *duel.Snapshot, db *spelldb.DB, icon func(*combatdb.Spell) image.Image, display []combatlog.Event) *battleReport {
	if j.duelID == 0 || s.LocalPlayerGID == 0 || j.roster[s.LocalPlayerGID].GID == 0 {
		return nil
	}
	b := &battleReport{id: j.duelID, player: s.LocalPlayerGID, round: s.Duel.Round, snap: s, db: db, icon: icon,
		planning: s.Duel.PhaseName == "Planning" && j.ended.IsZero(), units: make(map[uint64]*combatantReport)}
	if !j.ended.IsZero() {
		b.until = j.ended.Add(10 * time.Second)
	}
	names := make(map[string]int)
	for _, p := range j.roster {
		names[p.Name]++
	}
	for gid, p := range j.roster {
		if p.Name != "" && names[p.Name] > 1 {
			p.Name = fmt.Sprintf("#%d %s", p.SubCircle+1, p.Name)
		}
		u := &combatantReport{unit: p, name: targetName(p)}
		if gid == b.player {
			u.name = "You"
		}
		b.units[gid] = u
	}
	for _, u := range b.units {
		if !b.planning || slices.ContainsFunc(s.Duel.Participants, func(p duel.Participant) bool { return p.GID == u.unit.GID }) {
			b.order = append(b.order, u)
		}
	}
	// The far side reads left to right. The player's side is mirrored.
	sort.SliceStable(b.order, func(i, k int) bool {
		a, c := b.order[i].unit, b.order[k].unit
		if a.TeamID != c.TeamID {
			return a.TeamID != b.units[b.player].unit.TeamID
		}
		if a.TeamID == b.units[b.player].unit.TeamID {
			return a.SubCircle > c.SubCircle
		}
		return a.SubCircle < c.SubCircle
	})
	var active *castRecord
	for _, ev := range j.events {
		caster, target := b.units[ev.CasterGID], b.units[ev.TargetGID]
		switch ev.Kind {
		case combatlog.EventCast, combatlog.EventPass:
			active = nil
			if caster != nil {
				active = &castRecord{action: ev}
				caster.casts = append(caster.casts, active)
			}
			continue
		case combatlog.EventDamage, combatlog.EventDoTTick:
			if target != nil {
				target.taken += int(ev.ObservedAmount)
			}
			if caster != nil {
				caster.dealt += int(ev.ObservedAmount)
				if ev.TargetGID == b.player {
					caster.toPlayer += int(ev.ObservedAmount)
				}
			}
		case combatlog.EventHeal, combatlog.EventHoTTick:
			if target != nil {
				restored := int(ev.ObservedAmount)
				if ev.Hit != nil {
					restored = max(0, ev.Hit.AfterHP-ev.Hit.BeforeHP)
				}
				target.healed += restored
			}
		}
		if target != nil {
			target.received = append(target.received, ev)
		}
		// A tick can precede the next cast. Never credit it to that
		// caster, or to an earlier occurrence of the same spell.
		if active != nil && active.action.Kind == combatlog.EventCast && ev.CasterGID == active.action.CasterGID &&
			ev.Round == active.action.Round && ev.SpellName == active.action.SpellName &&
			ev.Kind != combatlog.EventDoTTick && ev.Kind != combatlog.EventHoTTick {
			active.results = append(active.results, ev)
		}
	}
	// Snapshot differences are net HP changes, not a reliable attribution.
	// DisplayEvents removes differences superseded by resolver hits.
	for _, ev := range display {
		if ev.Source != combatlog.SourceSnapshotDiff || ev.DuelID != b.id {
			continue
		}
		if ev.Kind == combatlog.EventCardRevealed && ev.SpellName != "" {
			if u := b.units[ev.CasterGID]; u != nil && !slices.Contains(u.revealed, ev.SpellName) {
				u.revealed = append(u.revealed, ev.SpellName)
			}
		}
		if ev.Kind != combatlog.EventDamage && ev.Kind != combatlog.EventHeal {
			continue
		}
		if u := b.units[ev.TargetGID]; u != nil {
			u.received = append(u.received, ev)
		}
	}
	for _, u := range b.units {
		slices.Reverse(u.casts)
		sort.SliceStable(u.casts, func(i, k int) bool { return u.casts[i].action.Round > u.casts[k].action.Round })
		slices.Reverse(u.received)
		sort.SliceStable(u.received, func(i, k int) bool { return u.received[i].Round > u.received[k].Round })
	}
	return b
}

func (b *battleReport) who(gid uint64) string {
	if u := b.units[gid]; u != nil {
		return u.name
	}
	return "Unknown"
}

func number(n int) string { return grouped(strconv.Itoa(n)) }

func actionName(ev combatlog.Event) string {
	switch ev.Kind {
	case combatlog.EventPass:
		return "Passed"
	case combatlog.EventDoTTick:
		return "Damage tick"
	case combatlog.EventHoTTick:
		return "Healing tick"
	}
	return shortLabel(ev.SpellName, 48)
}

func resultText(ev combatlog.Event) string {
	var result string
	switch ev.Kind {
	case combatlog.EventDamage, combatlog.EventDoTTick:
		result = number(int(ev.ObservedAmount)) + " damage"
	case combatlog.EventHeal, combatlog.EventHoTTick:
		result = "+" + number(int(ev.ObservedAmount)) + " heal"
		if ev.Hit != nil && ev.Hit.AfterHP-ev.Hit.BeforeHP < int(ev.ObservedAmount) {
			result += "  •  +" + number(max(0, ev.Hit.AfterHP-ev.Hit.BeforeHP)) + " HP"
		}
	case combatlog.EventFizzle:
		return "Fizzled"
	case combatlog.EventDeath:
		return "KO"
	default:
		if m := ev.Modifier; m != nil {
			result = effectText(combatdb.Effect{DamageSchool: m.School, Type: m.Type, Param: m.Param})
			if m.Kind == "ward" && m.Type == "kModifyIncomingDamage" {
				label := "trap"
				if m.Param < 0 {
					label = "shield"
				}
				result = strings.Replace(result, "incoming damage", label, 1)
			}
			if ev.Kind == combatlog.EventBladeApplied {
				result = strings.Replace(result, "outgoing damage", "blade", 1)
			}
			if result == "" {
				result = strings.TrimPrefix(m.Type, "k")
			}
			if ev.Kind == combatlog.EventEffectRemoved {
				result = "Removed " + result
			}
		}
	}
	if ev.Blocked != nil && *ev.Blocked {
		result += "  •  Blocked"
	} else if ev.Critical != nil && *ev.Critical {
		result += "  •  Crit"
	}
	return result
}

func hitLines(ev combatlog.Event) []string {
	var lines []string
	if hit := ev.Hit; hit != nil {
		hp := "HP   " + number(hit.BeforeHP) + " → " + number(hit.AfterHP)
		if hit.BeforeHP > 0 && hit.AfterHP == 0 {
			hp += "   •   KO"
		}
		lines = append(lines, hp)
		if len(hit.Stages) > 0 {
			var stages []string
			for _, stage := range hit.Stages {
				stages = append(stages, stage.Name+" "+number(stage.Amount))
			}
			lines = append(lines, strings.Join(stages, " → "))
		}
	}
	if len(ev.ConsumedEffects) > 0 {
		lines = append(lines, "Spent   "+strings.Join(ev.ConsumedEffects, ", "))
	}
	if ev.PredictedMax > 0 && len(ev.Changes) == 0 {
		label := "Forecast"
		if ev.BaseCard {
			label = "Base estimate"
		}
		row := label + "   " + amountRange(ev.PredictedMin, ev.PredictedMax)
		if ev.PredictedCritMax > 0 {
			row += "   •   Crit " + amountRange(ev.PredictedCritMin, ev.PredictedCritMax)
		}
		lines = append(lines, row)
	}
	for _, change := range ev.Changes {
		label := "Forecast"
		if ev.BaseCard {
			label = "Base estimate"
		}
		line := label + "   " + change.Name + "   " + amountRange(change.Min, change.Max)
		if change.CriticalChance > 0 {
			line += "   •   Crit " + amountRange(change.CritMin, change.CritMax)
		}
		lines = append(lines, line)
	}
	return lines
}

func (b *battleReport) castSummary(c *castRecord) string {
	var damage, personal, healing, kills int
	var detail string
	for _, ev := range c.results {
		switch ev.Kind {
		case combatlog.EventDamage:
			damage += int(ev.ObservedAmount)
			if ev.TargetGID == b.player {
				personal += int(ev.ObservedAmount)
			}
			if ev.Hit != nil && ev.Hit.BeforeHP > 0 && ev.Hit.AfterHP == 0 {
				kills++
			}
		case combatlog.EventHeal:
			healing += int(ev.ObservedAmount)
		}
		if detail == "" {
			detail = resultText(ev)
		}
	}
	switch {
	case personal > 0:
		return number(personal) + " to you"
	case damage > 0:
		label := number(damage) + " dmg"
		if kills > 0 {
			label += fmt.Sprintf(" · %d KO", kills)
		}
		return label
	case healing > 0:
		return "+" + number(healing) + " heal"
	case detail != "":
		return strings.ReplaceAll(detail, "Universal ", "")
	case c.action.TargetGID != 0:
		return "→ " + b.who(c.action.TargetGID)
	}
	return fmt.Sprintf("Round %d", c.action.Round)
}

func (b *battleReport) spell(ev combatlog.Event) *combatdb.Spell {
	if sp := b.db.SpellByTemplateID(uint32(ev.SpellTemplateID)); sp != nil {
		return sp
	}
	if ev.SpellName == "" {
		return nil
	}
	return b.db.LookupName(ev.SpellName)
}
