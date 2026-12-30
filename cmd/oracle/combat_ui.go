package main

import (
	"time"

	"wizoracle/internal/duel"
)

// Keep UI discovery independent of the 50 ms combat poll. Each scan owns
// its process handle and result channel, so old duels can finish harmlessly.
type combatControls struct {
	duelID  uint64
	names   map[uint64]string
	hand    duel.HandControls
	pending chan duel.CombatUI
	retry   time.Time
}

func (w *combatControls) apply(pid uint32, d *duel.Duel, layout duel.Layout, hover bool) {
	if d.DuelID != w.duelID || w.names == nil {
		*w = combatControls{duelID: d.DuelID, names: make(map[uint64]string)}
	}
	select {
	case found := <-w.pending:
		for gid, name := range found.Names {
			w.names[gid] = name
		}
		if found.Hand.Found() {
			w.hand = found.Hand
		}
		w.pending = nil
		w.retry = time.Now().Add(10 * time.Second)
	default:
	}
	canScan := w.pending == nil && time.Now().After(w.retry) && d.PhaseName == "Planning"
	var missing map[uint64]uint64
	for i := range d.Participants {
		p := &d.Participants[i]
		if !p.IsPlayer || p.GID == 0 || p.Addr == 0 {
			continue
		}
		if name := w.names[p.GID]; name != "" {
			p.Name = name
		} else if canScan {
			if missing == nil {
				missing = make(map[uint64]uint64)
			}
			missing[p.Addr] = p.GID
		}
	}
	findHand := hover && !w.hand.Found()
	if canScan && (len(missing) > 0 || findHand) {
		results := make(chan duel.CombatUI, 1)
		w.pending = results
		go func() { results <- duel.ReadCombatUI(pid, missing, layout, findHand) }()
	}
}
