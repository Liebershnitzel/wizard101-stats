package main

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"sync/atomic"

	"wizoracle/internal/combat"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

// Publish immutable forecasts to the Windows UI thread. Never read the live
// engine or hold its locks while painting.
type hoverData = atomic.Pointer[hoverHand]
type hoverHand struct {
	report   *battleReport
	frames   map[uint64]image.Rectangle
	pid      uint32
	cards    []string
	previews []hoverPreview
	size     image.Point
	bounds   []image.Rectangle
}

func amountRange(low, high float64) string {
	if math.Round(low) == math.Round(high) {
		return fmt.Sprintf("%.0f", low)
	}
	return fmt.Sprintf("%.0f–%.0f", low, high)
}

// Do not round a small risk of failure into a guaranteed outcome.
func chance(percent float64) string {
	switch {
	case percent > 0 && percent < 0.1:
		return "<0.1%"
	case percent > 99.9 && percent < 100-1e-9:
		return ">99.9%"
	default:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", percent), ".0") + "%"
	}
}

func shortLabel(s string, limit int) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\x00", "")), " ")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return s
}

func targetName(p duel.Participant) string {
	if p.Name == "" {
		return fmt.Sprintf("Seat %d", p.SubCircle+1)
	}
	return shortLabel(p.Name, 19)
}

func hasHoverForecast(s *duel.Snapshot) bool {
	return s != nil && s.Err == "" && s.Duel != nil && s.Duel.PhaseName == "Planning" && len(s.Predictions) > 0
}

func makeHand(pid uint32, s *duel.Snapshot, db *spelldb.DB) *hoverHand {
	if !hasHoverForecast(s) {
		return nil
	}
	h := &hoverHand{pid: pid, cards: make([]string, len(s.Predictions)), previews: make([]hoverPreview, len(s.Predictions))}
	participants := make(map[uint64]duel.Participant)
	names := make(map[string]int)
	for _, p := range s.Duel.Participants {
		if p.GID != 0 && p.HP > 0 && !p.Untargetable {
			participants[p.GID] = p
			names[p.Name]++
		}
	}
	for gid, p := range participants {
		if p.Name != "" && names[p.Name] > 1 {
			p.Name = fmt.Sprintf("#%d %s", p.SubCircle+1, p.Name)
			participants[gid] = p
		}
	}
	for i, pred := range s.Predictions {
		c := pred.Card
		if c.Cloaked || (c.Name == "" && c.TemplateID == 0) {
			continue
		}
		name := shortLabel(c.Name, 32)
		if name == "" {
			name = "Unknown card"
		}
		if c.EnchantName != "" {
			name += " + " + shortLabel(c.EnchantName, 20)
		} else if c.EnchantID != 0 {
			name += " + unknown enchant"
		}
		lines := []string{fmt.Sprintf("R%d   •   Estimated slot %d   •   %s", s.Duel.Round, i+1, name)}
		sp := db.SpellByTemplateID(uint32(c.TemplateID))
		byName := sp == nil
		if byName {
			sp = db.LookupName(c.Name)
		}
		lines = append(lines, cardDetails(c, sp, byName))
		preview := &h.previews[i]
		preview.title, preview.school, preview.info = name, c.School, lines[1]
		var reason string
		for _, t := range pred.Targets {
			if !t.Supported {
				if reason == "" {
					reason = t.UnsupportedReason
				}
				continue
			}
			if p, ok := participants[t.GID]; ok {
				preview.targets = append(preview.targets, previewTarget(p, t))
				lines = append(lines, targetLines(p, t)...)
			}
		}
		if len(preview.targets) == 0 {
			preview.effects = strings.Join(supportLines(c, sp, db, s, i, participants, reason), "\n")
			lines = append(lines, preview.effects)
		} else if reason != "" {
			lines = append(lines, "Some targets unavailable • "+shortLabel(reason, 42))
		}
		h.cards[i] = strings.Join(lines, "\n")
	}
	return h
}

func hpAfter(p duel.Participant, low, high float64, heal bool) string {
	hp := float64(p.HP)
	if !heal {
		return amountRange(max(0, hp-high), max(0, hp-low)) + " HP"
	}
	if p.MaxHP < p.HP {
		return "HP cap unknown"
	}
	capHP := float64(p.MaxHP)
	return amountRange(min(capHP, hp+low), min(capHP, hp+high)) + " HP"
}

func isHealing(t duel.TargetPredict) bool {
	f := t.Forecast
	heal := t.SpellType == string(combat.SpellHealing) || t.SpellType == string(combat.SpellHealOverTime)
	return heal || f != nil && (f.Heal != nil || f.OverTime != nil && f.OverTime.IsHeal)
}

func targetLines(p duel.Participant, t duel.TargetPredict) []string {
	f := t.Forecast
	heal := isHealing(t)
	summary := fmt.Sprintf("%s  •  %d HP  •  %s accuracy", targetName(p), p.HP, chance(t.Accuracy))
	if !heal {
		summary += "  •  " + chance(100*t.KillProbability) + " KO"
	}
	switch t.EvidenceTier {
	case string(combat.TierDecoded):
	case string(combat.TierInferred):
		summary += "  •  inferred"
	default:
		summary += "  •  assumed"
	}
	kind := "damage"
	if heal {
		kind = "healing"
	}
	if f != nil && (f.OverTime != nil || f.MultiHit != nil) {
		kind = "total " + kind
	} else if !heal && t.FinalSchool != "" {
		kind = t.FinalSchool + " damage"
	}
	normal := fmt.Sprintf("Normal %s %s   →   %s", amountRange(t.Min, t.Max), kind, hpAfter(p, t.Min, t.Max, heal))
	critLabel := "Crit"
	if f != nil && f.MultiHit != nil {
		critLabel = "All crit"
	}
	crit := critLabel + " 0%"
	if t.CriticalChance > 0 {
		crit = fmt.Sprintf("%s %s  (%s) on hit   →   %s", critLabel, amountRange(t.CritMin, t.CritMax), chance(100*t.CriticalChance), hpAfter(p, t.CritMin, t.CritMax, heal))
		if t.CriticalMultiplier > 1 {
			crit += fmt.Sprintf("   •   ×%.2f", t.CriticalMultiplier)
		}
	}
	lines := []string{summary, normal, crit}
	if f == nil {
		return lines
	}
	lines = append(lines, forecastDetails(f, t.CriticalChance)...)
	if ot := f.OverTime; ot != nil && !ot.IsHeal {
		// A total alone cannot tell the player when a target will fall.
		addPulse := func(label string, tick *combat.TickForecast) {
			hp := hpAfter(p, tick.CumulativeNormalMin, tick.CumulativeNormalMax, false)
			if t.CriticalChance > 0 {
				hp += "   •   Crit " + hpAfter(p, tick.CumulativeCritMin, tick.CumulativeCritMax, false)
			}
			lines = append(lines, fmt.Sprintf("%s   %s   •   %s KO", label, hp, chance(100*tick.CumulativeKOProb)))
			if t.CriticalChance > 0 && !slices.Equal(tick.ConsumedWards, tick.CritConsumedWards) {
				if len(tick.ConsumedWards) > 0 {
					lines = append(lines, "Normal spent   "+strings.Join(tick.ConsumedWards, ", "))
				}
				if len(tick.CritConsumedWards) > 0 {
					lines = append(lines, "Crit spent   "+strings.Join(tick.CritConsumedWards, ", "))
				}
			} else if len(tick.ConsumedWards) > 0 {
				lines = append(lines, "Spent   "+strings.Join(tick.ConsumedWards, ", "))
			}
		}
		if ot.Initial != nil {
			addPulse("After hit", ot.Initial)
		}
		for i := range ot.Ticks {
			addPulse(fmt.Sprintf("After tick %d", i+1), &ot.Ticks[i])
		}
	}
	return lines
}

func forecastDetails(f *combat.Forecast, critChance float64) []string {
	var lines []string
	// Use each pulse's own forecast: wards and absorbs can change between ticks.
	first, healing := f, f.Heal
	label := "Low roll"
	if ot := f.OverTime; ot != nil && !ot.IsHeal && len(ot.Ticks) > 0 {
		first = &ot.Ticks[0].Forecast
		if ot.Initial != nil {
			first = &ot.Initial.Forecast
		}
		lines = append(lines, dotLine(ot, false))
		if critChance > 0 {
			lines = append(lines, dotLine(ot, true))
		}
		label = "First pulse"
	} else if ot != nil {
		var parts []string
		if ot.Initial != nil {
			parts = append(parts, "Now "+splitRange(&ot.Initial.Forecast, critChance))
			first, healing = &ot.Initial.Forecast, ot.Initial.Heal
		}
		if len(ot.Ticks) > 0 {
			if ot.Initial == nil {
				first, healing = &ot.Ticks[0].Forecast, ot.Ticks[0].Heal
			}
			var ticks []string
			for i := range ot.Ticks {
				ticks = append(ticks, splitRange(&ot.Ticks[i].Forecast, critChance))
			}
			parts = append(parts, "Ticks "+strings.Join(ticks, " + "))
		}
		if len(parts) > 0 {
			split := strings.Join(parts, "   •   ")
			if critChance > 0 {
				split = "Normal/crit   " + split
			}
			lines = append(lines, split)
		}
		label = "First pulse"
	}
	if m := f.MultiHit; m != nil && len(m.SubHits) > 0 {
		first = &m.SubHits[0].Forecast
		label = "First hit"
		var hits []string
		for i := range m.SubHits {
			hits = append(hits, amountRange(m.SubHits[i].Forecast.NormalMin, m.SubHits[i].Forecast.NormalMax))
		}
		lines = append(lines, "Normal hits "+strings.Join(hits, " + "))
	}
	if d := f.Drain; d != nil {
		line := "Return to caster   •   Normal " + amountRange(d.HealNormalMin, d.HealNormalMax)
		if critChance > 0 {
			line += "   •   Crit " + amountRange(d.HealCritMin, d.HealCritMax)
		}
		lines = append(lines, line)
	}
	return append(lines, modifierLines(label, first, healing)...)
}

// The tick subtotal excludes any damage or healing delivered on cast.
func tickSubtotal(ot *combat.OverTimeForecast) combat.Forecast {
	var total combat.Forecast
	for i := range ot.Ticks {
		f := &ot.Ticks[i].Forecast
		total.NormalMin += f.NormalMin
		total.NormalMax += f.NormalMax
		total.CritMin += f.CritMin
		total.CritMax += f.CritMax
	}
	return total
}

func dotLine(ot *combat.OverTimeForecast, critical bool) string {
	label := "Normal"
	if critical {
		label = "Crit"
	}
	damage := func(f *combat.Forecast) (float64, float64) {
		if critical {
			return f.CritMin, f.CritMax
		}
		return f.NormalMin, f.NormalMax
	}
	if ot.Initial != nil {
		label += "   Now " + amountRange(damage(&ot.Initial.Forecast)) + "   •"
	}
	var ticks []string
	for i := range ot.Ticks {
		ticks = append(ticks, amountRange(damage(&ot.Ticks[i].Forecast)))
	}
	total := tickSubtotal(ot)
	return label + "   Ticks " + strings.Join(ticks, " + ") + "   •   DoT total " + amountRange(damage(&total))
}

func splitRange(f *combat.Forecast, critChance float64) string {
	value := amountRange(f.NormalMin, f.NormalMax)
	if critChance > 0 {
		value += "/" + amountRange(f.CritMin, f.CritMax)
	}
	return value
}

var stepNames = map[string]string{
	"base + enchant": "enchant", "caster gear damage percent": "gear",
	"caster flat damage": "flat", "target flat resist": "flat resist",
	"target gear resist percent": "resist", "global effect": "global",
	"outgoing heal percent": "outgoing", "incoming heal percent": "incoming",
}

// Summarize the first normal branch. Factors already include spent pierce
// and curve adjustments, so never apply raw participant stats a second time.
func modifierLines(label string, f *combat.Forecast, heal *combat.HealForecast) []string {
	var steps []combat.Step
	var roll float64
	if heal != nil && len(heal.Branches) > 0 {
		roll, steps = heal.Branches[0].Roll, heal.Branches[0].Steps
	} else if len(f.Branches) > 0 {
		roll, steps = f.Branches[0].Roll, f.Branches[0].Steps
	} else {
		return nil
	}
	parts := []string{fmt.Sprintf("%s   %.0f", label, roll)}
	for _, step := range steps {
		if step.Before == step.After || step.Name == "final rounding" {
			continue
		}
		name := stepNames[step.Name]
		if name == "" {
			name = shortLabel(step.Name, 14)
		}
		switch {
		case step.Add != 0:
			parts = append(parts, fmt.Sprintf("%+.0f %s", step.Add, name))
		case step.Factor != 0 || step.After == 0:
			parts = append(parts, fmt.Sprintf("×%.4g %s", step.Factor, name))
		default:
			parts = append(parts, fmt.Sprintf("→ %.0f %s", step.After, name))
		}
	}
	if used := f.Pierce.Aura + f.Pierce.Wards + f.Pierce.Resist; used > 0 {
		parts = append(parts, fmt.Sprintf("%.1f%% pierced", used))
	}
	if len(parts) == 1 {
		return nil
	}
	// Keep an effect and its multiplier together when wrapping long stacks.
	line := parts[0]
	for i, part := range parts[1:] {
		if len(line)+len(part) > 56 {
			return []string{line, "    " + strings.Join(parts[i+1:], "  ")}
		}
		line += "  " + part
	}
	return []string{line}
}
