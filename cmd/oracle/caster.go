package main

import (
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
)

func localDuel(candidates []duel.CandidateReport, battle combatlog.LocalBattle, caster uint64, read func(uint64) (*duel.Duel, error)) uint64 {
	for _, c := range candidates {
		if c.Phase == 7 || (caster == 0 && battle.ID != 0 && uint32(c.DuelID) != battle.ID) {
			continue
		}
		d, err := read(c.Addr)
		if err == nil && participating(d, battle, caster, 0) {
			return c.Addr
		}
	}
	return 0
}

func participating(d *duel.Duel, battle combatlog.LocalBattle, caster, previous uint64) bool {
	if d == nil || d.DuelID == 0 {
		return false
	}
	if caster == 0 && battle.ID != 0 {
		return !battle.Ended && uint32(d.DuelID) == battle.ID
	}
	// Without a phase trace, require a visible planning hand before locking
	// on. Stats scans and single revealed cards can belong to bystanders.
	for _, p := range d.Participants {
		if !p.IsPlayer || p.GID == 0 {
			continue
		}
		if caster != 0 {
			if p.GID == caster {
				return true
			}
			continue
		}
		if previous == d.DuelID || d.PhaseName == "Planning" && visibleCards(p) > 1 {
			return true
		}
	}
	return false
}

func visibleCards(p duel.Participant) int {
	n := 0
	for _, c := range p.Hand {
		if !c.Cloaked && c.TemplateID != 0 {
			n++
		}
	}
	return n
}

// A stats scan can select a teammate's block, especially when joining mid-fight.
// Treat a hand-only choice as provisional until stats and hand agree.
type wizardSelector struct {
	duelID       uint64
	confirmed    uint64
	previous     uint64
	handSelected bool
}

func (s *wizardSelector) choose(d *duel.Duel, stats *duel.Stats, statsAddr uint64) uint64 {
	if s.duelID != d.DuelID {
		*s = wizardSelector{duelID: d.DuelID}
	}
	var candidate, best, prior uint64
	var bestHasCards bool
	bestStats := 0
	bestScore, multiCardHands, visibleHands := -1, 0, 0
	for _, p := range d.Participants {
		if !p.IsPlayer || p.GID == 0 {
			continue
		}
		if p.GID == s.previous {
			prior = p.GID
		}
		visible := visibleCards(p)
		if visible > 1 {
			multiCardHands++
			candidate = p.GID
		}
		match := statMatch(p, stats, statsAddr)
		score := match
		if visible > 0 {
			visibleHands++
			score += 15
		}
		if p.GID == s.previous {
			score += 10
		}
		if score > bestScore {
			bestScore = score
			bestStats = match
			best = p.GID
			bestHasCards = visible > 0
		}
	}
	switch {
	case s.handSelected && d.PhaseName != "Planning":
		// Animation phases can reveal a teammate's cards. Keep the hand
		// owner until planning resumes, even if a stats scan favors an ally.
		return prior
	case prior != 0 && prior == s.confirmed:
		return prior
	case d.PhaseName == "Planning" && multiCardHands == 1:
		if candidate == best && bestStats >= 60 {
			s.confirmed = candidate
		}
		best = candidate
		bestHasCards = true
	case multiCardHands == 0 && s.previous != 0 && (visibleHands < 2 || bestStats == 0):
		// A partial poll can omit the local participant entirely. Skip it
		// rather than temporarily relabeling a teammate as the local wizard.
		return prior
	}
	if s.confirmed != best {
		s.confirmed = 0
	}
	s.previous = best
	s.handSelected = d.PhaseName == "Planning" && bestHasCards
	return best
}

// A partial read can outlast the grace period. Replace a missing provisional
// hand only when a visible planning card agrees with the stats address.
func (s *wizardSelector) recoverMissing(d *duel.Duel, stats *duel.Stats, addr uint64) uint64 {
	if s.handSelected {
		if s.confirmed != 0 || d.PhaseName != "Planning" || stats == nil || addr == 0 {
			return 0
		}
		for _, p := range d.Participants {
			if p.IsPlayer && p.GID != 0 && p.GameStatsAddr == addr && visibleCards(p) > 0 {
				s.previous = p.GID
				return p.GID
			}
		}
		return 0
	}
	*s = wizardSelector{}
	return s.choose(d, stats, addr)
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
