package main

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/live"
)

type battleTab struct {
	gid                    uint64
	area                   image.Rectangle
	title, summary, school string
	spell                  *combatdb.Spell
}

func compactAction(ev combatlog.Event) string {
	title := actionName(ev)
	if base, _, ok := strings.Cut(title, " - "); ok && base != "Pet" {
		return base
	}
	return title
}

func (b *battleReport) tab(u *combatantReport) battleTab {
	tab := battleTab{gid: u.unit.GID, school: string(live.SchoolFromID(u.unit.SchoolID))}
	tab.title = "Effects"
	tab.summary = fmt.Sprintf("%d active", len(u.unit.Effects))
	if c := u.latest(); c != nil {
		tab.title = compactAction(c.action)
		if c.action.Round < b.round-1 {
			tab.title = fmt.Sprintf("R%d · %s", c.action.Round, tab.title)
		}
		tab.summary = b.castSummary(c)
		tab.spell = b.spell(c.action)
		if tab.spell != nil {
			tab.school = tab.spell.School
		}
	} else if u.taken > 0 {
		tab.title = "This fight"
		tab.summary = number(u.taken) + " taken"
	} else if len(u.received) > 0 {
		tab.title = "Received"
		tab.summary = resultText(u.received[0])
		if u.received[0].Source == combatlog.SourceSnapshotDiff {
			tab.title = "Inferred"
		}
	}
	return tab
}

// During planning, use the same measured gaps as card forecasts. When
// Wizard101 hides its plates during resolution, name the caster explicitly
// and keep the hand and center of the circle clear.
func (h *hoverHand) battleTabs(p hoverPosition) []battleTab {
	b := h.report
	var tabs []battleTab
	if b.planning && len(h.frames) > 0 {
		for _, u := range b.order {
			t := b.tab(u)
			t.area = h.frameCaption(p, t.gid, true, nil)
			if !t.area.Empty() && !slices.ContainsFunc(tabs, func(other battleTab) bool { return t.area.Overlaps(other.area) }) {
				tabs = append(tabs, t)
			}
		}
	}
	// Use named rows only for participants without a usable plate.
	attached := tabs
	for _, enemy := range []bool{true, false} {
		var row []battleTab
		for _, u := range b.order {
			if (u.unit.TeamID != b.units[b.player].unit.TeamID) != enemy {
				continue
			}
			if slices.ContainsFunc(attached, func(t battleTab) bool { return t.gid == u.unit.GID }) {
				continue
			}
			if u.latest() == nil && len(u.received) == 0 && !b.planning {
				continue
			}
			t := b.tab(u)
			t.title = u.name + " · " + t.title
			row = append(row, t)
		}
		if len(row) == 0 {
			continue
		}
		gap := max(2, p.height/220)
		width := min(max(148, p.height/4), p.visible.Dx()*3/4/len(row)-gap)
		if width < 58 {
			continue
		}
		height := max(32, min(width/4, p.height/18))
		y := p.visible.Min.Y + gap
		if !enemy {
			y = p.visible.Max.Y - height - gap
		}
		if b.planning {
			if enemy {
				y += p.height / 7
			} else {
				y -= p.height / 7
			}
			for _, t := range attached {
				if enemy && t.area.Max.Y < p.height/2 {
					y = max(y, t.area.Max.Y+gap)
				} else if !enemy && t.area.Min.Y > p.height/2 {
					y = min(y, t.area.Min.Y-height-gap)
				}
			}
		}
		x := p.visible.Min.X + (p.visible.Dx()-len(row)*(width+gap)+gap)/2
		for _, t := range row {
			t.area = image.Rect(x, y, x+width, y+height)
			tabs = append(tabs, t)
			x += width + gap
		}
	}
	return tabs
}

// The sheet opens toward the center, touching the tab so the pointer can
// move straight onto it. Keep the edge nearest the tab fixed across pages.
func reportPanel(p hoverPosition, tab image.Rectangle) hoverPanel {
	visible := p.visible
	width := min(visible.Dx()-8, max(302, min(p.width/3, p.height*9/20)))
	if width < 200 || visible.Dy() < 180 {
		return hoverPanel{}
	}
	x := max(visible.Min.X+4, min(tab.Min.X+(tab.Dx()-width)/2, visible.Max.X-width-4))
	down := tab.Min.Y+tab.Max.Y < visible.Min.Y+visible.Max.Y
	space := tab.Min.Y - visible.Min.Y - 4
	if down {
		space = visible.Max.Y - tab.Max.Y - 4
	}
	available := min(space, visible.Dy()*3/5)
	rows := min(10, (available*panelWidth/width-headerHeight-footerHeight)/lineHeight)
	if rows < 3 {
		return hoverPanel{}
	}
	height := (width*(headerHeight+rows*lineHeight+footerHeight) + panelWidth/2) / panelWidth
	y := tab.Min.Y - height
	if down {
		y = tab.Max.Y
	}
	return hoverPanel{area: image.Rect(x, y, x+width, y+height), rows: rows}
}
