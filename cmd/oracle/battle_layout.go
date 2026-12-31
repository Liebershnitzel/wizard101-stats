package main

import (
	"fmt"
	"image"
	"slices"
	"time"

	"wizoracle/internal/combatdb"
)

type battleLabel struct {
	area  image.Rectangle
	text  string
	ko    bool
	spell *combatdb.Spell
	hover bool
}

type seatRings [4]image.Rectangle

// The camera moves during spell resolution and the health strips vanish.
// Locate the colored rims of the four enemy sigils in a small client sample.
// Each pixel is BGRX. Require an open center and arcs on both sides.
func findRings(pixels []byte, width, height int) seatRings {
	colors := make([]byte, width*height)
	for i := range colors {
		b, g, r := int(pixels[i*4]), int(pixels[i*4+1]), int(pixels[i*4+2])
		switch {
		case r > 152 && b > 155 && g+54 < min(r, b) && b+28 > r:
			colors[i] = 1
		case r > 182 && g < 100 && b < 108 && b+38 > g:
			colors[i] = 2
		case r > 195 && g >= 101 && g < 170 && b+40 < g:
			colors[i] = 3
		case r > 195 && g >= 170 && b+75 < g:
			colors[i] = 4
		}
	}
	var rings seatRings
	var best [4]int
	var points []int
	for i, color := range colors {
		if color == 0 {
			continue
		}
		colors[i] = 0
		points = append(points[:0], i)
		var box image.Rectangle
		for k := 0; k < len(points); k++ {
			x, y := points[k]%width, points[k]/width
			box = box.Union(image.Rect(x, y, x+1, y+1))
			for row := max(0, y-2); row <= min(height-1, y+2); row++ {
				for col := max(0, x-2); col <= min(width-1, x+2); col++ {
					n := row*width + col
					if colors[n] == color {
						colors[n] = 0
						points = append(points, n)
					}
				}
			}
		}
		w, h := box.Dx(), box.Dy()
		if w < height/10 || w > height/2 || h < w/5 || h > w || len(points) < w || len(points) > w*h/2 {
			continue
		}
		center := box.Min.Add(box.Size().Div(2))
		var left, right, inside int
		for _, pos := range points {
			x, y := pos%width, pos/width
			if y < center.Y-h/4 || y > center.Y+h/4 {
				continue
			}
			switch {
			case x < box.Min.X+w/5:
				left++
			case x > box.Max.X-w/5:
				right++
			case x > center.X-w/5 && x < center.X+w/5:
				inside++
			}
		}
		score := min(left, right) - inside
		if score > h/4 && score > best[color-1] {
			rings[color-1] = box
			best[color-1] = score
		}
	}
	return rings
}

func (h *hoverHand) plate(p hoverPosition, gid uint64) image.Rectangle {
	frame := h.frames[gid]
	delta := p.width*h.size.Y - p.height*h.size.X
	if frame.Empty() || h.size.X <= 0 || h.size.Y <= 0 || delta > p.width+p.height || delta < -p.width-p.height {
		return image.Rectangle{}
	}
	return h.scaleBox(frame, p.width, p.height)
}

func centered(visible image.Rectangle, x, y, width, height int) image.Rectangle {
	width = min(width, visible.Dx())
	left := max(visible.Min.X, min(x-width/2, visible.Max.X-width))
	top := max(visible.Min.Y, min(y-height/2, visible.Max.Y-height))
	return image.Rect(left, top, left+width, top+height)
}

func (h *hoverHand) battleLabels(p hoverPosition, rings seatRings, now time.Time, shift bool) []battleLabel {
	b := h.report
	if p.visible.Dx() < 320 || p.visible.Dy() < 240 {
		return nil
	}
	cursor := image.Pt(int(p.cursor.x-p.origin.x), int(p.cursor.y-p.origin.y))
	height := max(20, min(p.height/24, p.width/32))
	width := min(height*4, p.visible.Dx()/4-2)
	var labels []battleLabel
	var detail battleLabel
	for seat, e := range b.enemies {
		if e.gid == 0 {
			continue
		}
		plate := h.plate(p, e.gid)
		var area image.Rectangle
		if now.Before(e.hit.until) {
			t := battleLabel{text: number(e.hit.damage), ko: e.hit.lethal()}
			// Prefer the projected circle; planning plates are measured by GID.
			if ring := rings[seat]; !ring.Empty() && ring.In(p.visible) && !b.planning {
				area = centered(p.visible, ring.Min.X+ring.Dx()/2, ring.Min.Y-ring.Dx()*2/5, width, height)
			} else if !plate.Empty() {
				area = centered(p.visible, plate.Min.X+plate.Dx()/2, plate.Max.Y+height*2, width, height)
			}
			if area.Empty() || slices.ContainsFunc(labels, func(l battleLabel) bool { return area.Overlaps(l.area) }) {
				// The animation can hide every anchor. Identify the seat
				// explicitly instead of moving a KO over another enemy.
				t.text = fmt.Sprintf("#%d  %s", seat+1, t.text)
				area = centered(p.visible, p.visible.Min.X+(2*seat+1)*p.visible.Dx()/8, p.visible.Min.Y+p.height/6, width, height)
				for slices.ContainsFunc(labels, func(l battleLabel) bool { return area.Overlaps(l.area) }) {
					area = area.Add(image.Pt(0, height))
				}
			}
			t.area = area
			labels = append(labels, t)
		}
		var line string
		var spell *combatdb.Spell
		anchor := plate
		switch {
		case cursor.In(area):
			line = e.hit.detail()
			anchor = area
		case cursor.In(plate) && b.planning:
			if shift && e.totalToPlayer > 0 {
				line = number(e.totalToPlayer) + " to you this fight"
			} else if e.spell != "" {
				line = e.castLine()
				spell = b.db.SpellByTemplateID(uint32(e.template))
				if spell == nil {
					spell = b.db.LookupName(e.spell)
				}
			} else if e.totalToPlayer > 0 {
				line = number(e.totalToPlayer) + " to you this fight"
			}
		}
		if line != "" {
			r := centered(p.visible, anchor.Min.X+anchor.Dx()/2, anchor.Max.Y+height/2+2, min(height*9, p.width/2), height)
			detail = battleLabel{area: r, text: line, spell: spell, hover: true}
		}
	}
	if detail.text != "" {
		for _, label := range labels {
			if detail.area.Overlaps(label.area) {
				detail.area = detail.area.Add(image.Pt(0, label.area.Max.Y-detail.area.Min.Y+1))
			}
		}
		if detail.area.In(p.visible) {
			labels = append(labels, detail)
		}
	}
	return labels
}
