package main

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

const resultDuration = 6 * time.Second

// Only the poller mutates the journal. Retain seats through the last
// resolver messages, even when the defeated participants have left.
type battleJournal struct {
	duelID, player uint64
	enemies        map[uint64]*enemyResult
	cast           int
	ended          time.Time
}

type enemyResult struct {
	gid                                   uint64
	seat                                  int
	hit                                   targetHit
	spell                                 string
	template                              uint64
	round, dealt, toPlayer, totalToPlayer int
}

type targetHit struct {
	cast, round, damage, before, after int
	spell                              string
	knownHP, critical, blocked         bool
	until                              time.Time
}

func (hit targetHit) lethal() bool {
	return hit.knownHP && hit.before > 0 && hit.after == 0
}

type battleReport struct {
	id       uint64
	planning bool
	enemies  [4]enemyResult
	db       *spelldb.DB
	icon     func(*combatdb.Spell) image.Image
}

func (j *battleJournal) observe(s *duel.Snapshot, events []combatlog.Event, now time.Time) {
	first := j.duelID != s.Duel.DuelID || j.player != s.LocalPlayerGID || j.enemies == nil
	if first {
		*j = battleJournal{duelID: s.Duel.DuelID, player: s.LocalPlayerGID, enemies: make(map[uint64]*enemyResult)}
	}
	j.ended = time.Time{}
	player := slices.IndexFunc(s.Duel.Participants, func(p duel.Participant) bool { return p.GID == j.player })
	if player >= 0 && j.player != 0 {
		for _, p := range s.Duel.Participants {
			if p.TeamID == s.Duel.Participants[player].TeamID || p.GID == 0 || p.SubCircle < 0 || p.SubCircle >= 8 {
				continue
			}
			seat := p.SubCircle % 4
			if j.enemies[p.GID] == nil {
				// A replacement in this seat must never inherit a KO.
				for gid, old := range j.enemies {
					if old.seat == seat {
						delete(j.enemies, gid)
					}
				}
				j.enemies[p.GID] = &enemyResult{gid: p.GID}
			}
			j.enemies[p.GID].seat = seat
		}
	}
	j.record(events, now)
	// A mid-duel attach reads earlier rounds for totals. Don't flash
	// their old hits as if the player had just cast them.
	if first || s.Duel.PhaseName == "Planning" {
		for _, e := range j.enemies {
			if e.hit.round < s.Duel.Round {
				// A new planning phase ends the previous cast even if the
				// next round ends on a tick before anyone casts again.
				e.hit.cast = 0
				if first {
					e.hit.until = time.Time{}
				}
			}
		}
	}
}

func (j *battleJournal) record(events []combatlog.Event, now time.Time) {
	for _, ev := range events {
		if ev.Source != combatlog.SourceClientLog || ev.DuelID != j.duelID || j.player == 0 {
			continue
		}
		enemy := j.enemies[ev.CasterGID]
		switch ev.Kind {
		case combatlog.EventCast:
			j.cast++
			if enemy != nil {
				enemy.spell, enemy.template, enemy.round = ev.SpellName, ev.SpellTemplateID, ev.Round
				enemy.dealt, enemy.toPlayer = 0, 0
			}
		case combatlog.EventDamage:
			if enemy != nil {
				if ev.TargetGID == j.player {
					enemy.totalToPlayer += int(ev.ObservedAmount)
				}
				if enemy.spell == ev.SpellName && enemy.round == ev.Round {
					enemy.dealt += int(ev.ObservedAmount)
					if ev.TargetGID == j.player {
						enemy.toPlayer += int(ev.ObservedAmount)
					}
				}
			}
			target := j.enemies[ev.TargetGID]
			if ev.CasterGID != j.player || target == nil {
				continue
			}
			// Sum only this cast's hits on this recipient. Drain returns
			// and unattributed periodic ticks cannot change the roll.
			h := &target.hit
			if h.cast != j.cast || h.round != ev.Round || h.spell != ev.SpellName {
				*h = targetHit{cast: j.cast, round: ev.Round, spell: ev.SpellName}
			}
			h.damage += int(ev.ObservedAmount)
			h.until = now.Add(resultDuration)
			h.critical = h.critical || ev.Critical != nil && *ev.Critical
			h.blocked = h.blocked || ev.Blocked != nil && *ev.Blocked
			if ev.Hit != nil {
				if !h.knownHP {
					h.before = ev.Hit.BeforeHP
				}
				h.after, h.knownHP = ev.Hit.AfterHP, true
			}
		}
	}
}

func (j *battleJournal) report(s *duel.Snapshot, db *spelldb.DB, icon func(*combatdb.Spell) image.Image) *battleReport {
	if j.duelID == 0 || j.player == 0 || len(j.enemies) == 0 {
		return nil
	}
	b := &battleReport{id: j.duelID, planning: j.ended.IsZero() && s.Duel.PhaseName == "Planning", db: db, icon: icon}
	for _, enemy := range j.enemies {
		result := *enemy
		// The client can advance the round during a finishing animation.
		// Keep the last cast eligible until a new planning phase starts.
		finalCast := j.cast > 0 && result.hit.cast == j.cast && result.hit.round+1 == s.Duel.Round
		if !j.ended.IsZero() && (result.hit.round == s.Duel.Round || finalCast) && result.hit.lethal() && !result.hit.until.IsZero() {
			result.hit.until = j.ended.Add(resultDuration)
		}
		b.enemies[enemy.seat] = result
	}
	return b
}

func number(n int) string { return grouped(strconv.Itoa(n)) }

func (e enemyResult) castLine() string {
	name, _, _ := strings.Cut(strings.TrimSuffix(e.spell, "_Trainable"), " - ")
	line := shortLabel(name, 24)
	if e.toPlayer > 0 {
		line += "  ·  " + number(e.toPlayer) + " to you"
	} else if e.dealt > 0 {
		line += "  ·  " + number(e.dealt) + " dealt"
	}
	return line
}

func (h targetHit) detail() string {
	name, _, _ := strings.Cut(h.spell, " - ")
	line := shortLabel(name, 20)
	if h.blocked {
		line += "  ·  Blocked"
	} else if h.critical {
		line += "  ·  Crit"
	}
	if h.knownHP {
		line += "  " + number(h.before) + " → " + number(h.after) + " HP"
	}
	return strings.TrimSpace(line)
}

func withReport(pid uint32, hand *hoverHand, report *battleReport) *hoverHand {
	if hand == nil {
		if report == nil {
			return nil
		}
		return &hoverHand{pid: pid, report: report}
	}
	if hand.report == report {
		return hand
	}
	next := *hand
	next.report = report
	return &next
}
