package main

import "wizoracle/internal/duel"

// A stats scan can select a teammate's block, especially when joining mid-fight.
// Keep the owner of the only multi-card planning hand through casts and discards.
type wizardSelector struct {
	duelID    uint64
	confirmed uint64
	previous  uint64
}

func (s *wizardSelector) choose(d *duel.Duel, stats *duel.Stats, statsAddr uint64) uint64 {
	if s.duelID != d.DuelID {
		*s = wizardSelector{duelID: d.DuelID}
	}
	var candidate, best uint64
	bestScore, hands := -1, 0
	for _, p := range d.Participants {
		if !p.IsPlayer || p.GID == 0 {
			continue
		}
		if p.GID == s.confirmed {
			return p.GID
		}
		visible := 0
		for _, c := range p.Hand {
			if !c.Cloaked && c.TemplateID != 0 {
				visible++
			}
		}
		if visible > 1 {
			hands++
			candidate = p.GID
		}
		score := statMatch(p, stats, statsAddr)
		if visible > 0 {
			score += 15
		}
		if p.GID == s.previous {
			score += 10
		}
		if score > bestScore {
			bestScore = score
			best = p.GID
		}
	}
	if hands == 1 && d.PhaseName == "Planning" {
		s.confirmed = candidate
		best = candidate
	}
	s.previous = best
	return best
}

func statMatch(p duel.Participant, stats *duel.Stats, addr uint64) int {
	if stats == nil {
		return 0
	}
	score := 0
	if p.GameStatsAddr != 0 && p.GameStatsAddr == addr {
		score += 100
	}
	if stats.ReferenceLevel > 0 && p.Stats.ReferenceLevel == stats.ReferenceLevel {
		score += 30
	}
	if stats.BaseHitpoints > 0 && p.Stats.BaseHitpoints == stats.BaseHitpoints {
		score += 30
	}
	if stats.DamageAllPct != 0 && p.Stats.DamageAllPct == stats.DamageAllPct {
		score += 20
	}
	if stats.ResistAllPct != 0 && p.Stats.ResistAllPct == stats.ResistAllPct {
		score += 20
	}
	return score
}
