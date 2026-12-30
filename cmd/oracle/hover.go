package main

import (
	"fmt"
	"strings"
	"sync/atomic"

	"wizoracle/internal/duel"
)

// Publish immutable text to the Windows UI thread. Never read the live
// engine or hold its locks while painting.
type hoverData = atomic.Pointer[hoverHand]
type hoverHand struct {
	pid   uint32
	round int
	cards []string
}

func amountRange(low, high float64) string {
	if low == high {
		return fmt.Sprintf("%.0f", low)
	}
	return fmt.Sprintf("%.0f–%.0f", low, high)
}

func makeHand(pid uint32, s *duel.Snapshot) *hoverHand {
	if s.Duel == nil || s.Duel.PhaseName != "Planning" || len(s.Predictions) == 0 {
		return nil
	}
	h := &hoverHand{pid: pid, round: s.Duel.Round}
	for i, pred := range s.Predictions {
		c := pred.Card
		if c.Cloaked || c.Name == "" {
			h.cards = append(h.cards, "")
			continue
		}
		name := c.Name
		if c.EnchantName != "" {
			name += " + " + c.EnchantName
		}
		lines := []string{fmt.Sprintf("R%d   •   Estimated slot %d   •   %s", h.round, i+1, name)}
		for _, t := range pred.Targets {
			if !t.Supported {
				continue
			}
			for _, p := range s.Duel.Participants {
				if p.GID != t.GID || p.HP <= 0 || p.Untargetable {
					continue
				}
				target := p.Name
				if target == "" {
					target = fmt.Sprintf("Seat %d", p.SubCircle+1)
				}
				summary := fmt.Sprintf("%s   •   %d HP   •   %.0f%% accuracy", target, p.HP, t.Accuracy)
				if t.Forecast != nil && t.Forecast.OverTime != nil {
					summary += "   •   incl. ticks"
				}
				if t.KillProbability > 0 {
					summary += fmt.Sprintf("   •   %.0f%% KO", 100*t.KillProbability)
				}
				line := fmt.Sprintf("Normal %s    /    Crit %s  (%.0f%%)", amountRange(t.Min, t.Max), amountRange(t.CritMin, t.CritMax), 100*t.CriticalChance)
				lines = append(lines, summary, line)
			}
		}
		if len(lines) == 1 {
			lines = append(lines, fmt.Sprintf("%s   •   %d pips   •   %s", c.School, c.PipCost, c.SpellType))
		}
		h.cards = append(h.cards, strings.Join(lines, "\n"))
	}
	return h
}

// The game does not report hovered template IDs. Use a centered row
// scaled to the client viewport and make the estimated slot explicit.
func handSlot(width, height, x, y, count int) int {
	if count < 1 || width < 320 || height < 240 || y < height*40/100 || y > height*86/100 {
		return -1
	}
	step := min(height/6, width/8, width/count)
	offset := x - (width-step*count)/2
	if step == 0 || offset < 0 || offset >= step*count {
		return -1
	}
	return offset / step
}
