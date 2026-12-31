package main

import (
	"fmt"
	"image"
	"strings"

	"wizoracle/internal/combat"
	"wizoracle/internal/duel"
)

type hoverPreview struct {
	title, school, info string
	targets             []hoverTarget
	effects             string
}

type hoverTarget struct {
	gid              uint64
	name             string
	normal, critical hoverOutcome
	heal             bool
	schedule         *hoverSchedule
}

type hoverOutcome struct {
	label, amount, remaining string
}

type pulseRow struct {
	label, normal, critical string
}

type hoverSchedule struct {
	rows      []pulseRow
	pulses    int
	hasRanges bool
}

// Read each pulse after its own wards, absorbs and rounding. Dividing the
// total by the duration loses these differences and includes the first hit.
func previewSchedule(ot *combat.OverTimeForecast, target hoverTarget) *hoverSchedule {
	hasCrit := target.critical.label != ""
	schedule := &hoverSchedule{}
	add := func(label, normal, critical string) {
		if !hasCrit {
			critical = ""
		}
		if strings.Contains(normal, "–") || strings.Contains(critical, "–") {
			schedule.hasRanges = true
		}
		schedule.rows = append(schedule.rows, pulseRow{label, normal, critical})
	}
	pulse := func(label string, f *combat.Forecast) {
		add(label, grouped(amountRange(f.NormalMin, f.NormalMax)), grouped(amountRange(f.CritMin, f.CritMax)))
	}
	if ot.Initial != nil {
		pulse("Now", &ot.Initial.Forecast)
	}
	for i := range ot.Ticks {
		pulse(fmt.Sprintf("Tick %d", i+1), &ot.Ticks[i].Forecast)
	}
	schedule.pulses = len(schedule.rows)
	if ot.Initial != nil && len(ot.Ticks) > 0 {
		label := "DoT"
		if ot.IsHeal {
			label = "HoT"
		}
		ticks := tickSubtotal(ot)
		pulse(label, &ticks)
	}
	add("Total", target.normal.amount, target.critical.amount)
	if target.normal.remaining != "" {
		add("HP left", target.normal.remaining, target.critical.remaining)
	}
	return schedule
}

// Long schedules page only the pulses. Keep the totals and final HP in
// the same place so they can be read throughout a hover.
func (s *hoverSchedule) page(height, index int) (pulses, totals []pulseRow, pages int) {
	totals = s.rows[s.pulses:]
	line := 14
	if s.hasRanges {
		line *= 2
	}
	perPage := max(1, height/line-2-len(totals))
	pages = pageCount(s.pulses, perPage)
	start := index % pages * perPage
	return s.rows[start:min(s.pulses, start+perPage)], totals, pages
}

// Separate thousands only in numeric fields, leaving spell names alone.
func grouped(value string) string {
	parts := strings.Split(value, "–")
	for i, n := range parts {
		for j := len(n) - 3; j > 0; j -= 3 {
			n = n[:j] + "," + n[j:]
		}
		parts[i] = n
	}
	return strings.Join(parts, "–")
}

func previewTarget(p duel.Participant, t duel.TargetPredict) hoverTarget {
	row := hoverTarget{gid: p.GID, name: targetName(p), heal: isHealing(t)}
	outcome := func(label string, low, high float64) hoverOutcome {
		amount := grouped(amountRange(low, high))
		if t.EvidenceTier != string(combat.TierDecoded) {
			amount = "~" + amount
		}
		result := hoverOutcome{label: label, amount: amount}
		if hp, known := strings.CutSuffix(hpAfter(p, low, high, row.heal), " HP"); known {
			result.remaining = grouped(hp)
			if hp == "0" && !row.heal {
				result.remaining = "KO"
			}
		}
		return result
	}
	label := "Hit"
	if row.heal {
		label = "Heal"
	}
	if t.Forecast != nil && t.Forecast.OverTime != nil {
		label = "Total"
	}
	row.normal = outcome(label, t.Min, t.Max)
	if t.CriticalChance > 0 {
		label = "Crit"
		if t.Forecast != nil && t.Forecast.MultiHit != nil {
			label = "All crit"
		}
		row.critical = outcome(label, t.CritMin, t.CritMax)
	}
	if t.Forecast != nil && t.Forecast.OverTime != nil {
		row.schedule = previewSchedule(t.Forecast.OverTime, row)
	}
	return row
}

type hoverLabel struct {
	area          image.Rectangle
	first, second string
	target        hoverTarget
	pageIndex     int
}

// The game extends the parchment vertically with its own modifier icons
// on hover. Use the space beside the name and HP, reserving the next
// combatant's school badge and seat diamond to the left of their frame.
func (h *hoverHand) healthCaption(p hoverPosition, t hoverTarget) image.Rectangle {
	return h.frameCaption(p, t.gid, t.critical.label != "", t.schedule)
}

func (h *hoverHand) frameCaption(p hoverPosition, gid uint64, twoLines bool, schedule *hoverSchedule) image.Rectangle {
	frame := h.frames[gid]
	if frame.Empty() || h.size.X <= 0 || h.size.Y <= 0 {
		return image.Rectangle{}
	}
	box := h.scaleBox(frame, p.width, p.height)
	unit := box.Dy()
	height := max(36, unit*2/3)
	if !twoLines {
		height = height * 3 / 5
	}
	if schedule != nil {
		line := max(14, unit/5)
		if schedule.hasRanges {
			line *= 2
		}
		height = min((len(schedule.rows)+2)*line, p.height/3)
	}
	left := box.Max.X - unit/28
	right := min(p.visible.Max.X, left+unit*8/5)
	for _, other := range h.frames {
		next := h.scaleBox(other, p.width, p.height)
		if next.Min.X > box.Min.X && next.Min.Y < box.Max.Y && next.Max.Y > box.Min.Y {
			right = min(right, next.Min.X-next.Dy()*9/10)
		}
	}
	y := (box.Min.Y + box.Max.Y - height) / 2
	if height > unit {
		y = box.Min.Y + unit/10
		if box.Min.Y > p.height/2 {
			y = box.Max.Y - unit/10 - height
		}
	}
	if right-left >= max(100, unit*4/3) {
		area := image.Rect(left, y, right, y+height)
		if area.In(p.visible) && !area.Overlaps(p.card) {
			return area
		}
	}
	// On narrow displays, clear the full expanded control (115 logical
	// pixels versus the parchment's 75), including any action indicator.
	clearance := (unit*8+14)/15 + 1
	y = box.Max.Y + clearance
	if box.Min.Y > p.height/2 {
		y = box.Min.Y - clearance - height
	}
	area := image.Rect(box.Min.X, y, box.Max.X, y+height)
	if schedule != nil && area.Dx() < 122 {
		x := max(p.visible.Min.X, min(box.Min.X+(box.Dx()-122)/2, p.visible.Max.X-122))
		area = image.Rect(x, y, x+122, y+height)
	}
	if !area.In(p.visible) || area.Overlaps(p.card) {
		return image.Rectangle{}
	}
	return area
}

func (h *hoverHand) labels(p hoverPosition) []hoverLabel {
	card := h.previews[p.slot]
	var labels []hoverLabel
	var missing []string
	for _, t := range card.targets {
		area := h.healthCaption(p, t)
		if area.Empty() {
			missing = append(missing, t.name+"  •  "+t.normal.label+" "+t.normal.amount)
			continue
		}
		labels = append(labels, hoverLabel{area: area, target: t})
	}

	// Effect cards and temporarily missing plates get one short annotation
	// on the hand. Shift exposes the full calculations and remaining targets.
	first, second := "", ""
	if card.effects != "" {
		lines := strings.Split(card.effects, "\n")
		if strings.HasPrefix(lines[0], "Known effects") && len(lines) > 1 {
			lines = lines[1:]
		}
		first = lines[0]
		first = strings.TrimPrefix(first, "One ally   •   ")
		first = strings.TrimPrefix(first, "Card   •   ")
		first = strings.Replace(first, " outgoing damage", " damage", 1)
		if len(lines) > 1 && !strings.HasPrefix(lines[1], "If ") {
			second = lines[1]
		}
	} else if len(missing) > 0 {
		first = missing[0]
		if len(missing) > 1 {
			second = fmt.Sprintf("+%d more  ·  Shift for details", len(missing)-1)
		}
	}
	if first != "" {
		if h.bounds == nil {
			first = "Estimated  ·  " + first
		}
		area := handCaption(p, first, second)
		if !area.Empty() {
			labels = append(labels, hoverLabel{area: area, first: first, second: second})
		}
	}
	return labels
}

// Keep the timer above the middle cards and Pass/Draw/Flee below them clear.
func handCaption(p hoverPosition, first, second string) image.Rectangle {
	unit := max(16, min(p.height/36, p.width/50))
	length := max(len([]rune(first)), len([]rune(second)))
	width := min(max(5*unit, (length+5)*unit/3), 15*unit, p.visible.Dx())
	height := unit * 4 / 3
	if second != "" {
		height += unit * 4 / 5
	}
	x := min(max((p.card.Min.X+p.card.Max.X-width)/2, p.visible.Min.X), p.visible.Max.X-width)
	y := p.card.Min.Y - height - unit/4
	if x < p.width/2+5*unit && x+width > p.width/2-5*unit {
		y = max(p.card.Max.Y+unit/3, p.height/2+5*unit)
	}
	area := image.Rect(x, y, x+width, y+height)
	if !area.In(p.visible) {
		area = image.Rect(x, p.card.Min.Y-height-unit/4, x+width, p.card.Min.Y-unit/4)
	}
	if !area.In(p.visible) || area.Overlaps(p.card) {
		return image.Rectangle{}
	}
	return area
}
