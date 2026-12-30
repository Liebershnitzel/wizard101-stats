package main

import (
	"fmt"
	"image"
	"strings"
)

// Supply game UI rectangles in prediction order before publishing the
// hand. Empty rectangles are hidden cards. Never guess between controls or
// reuse measured coordinates after a resize.
func (h *hoverHand) setBounds(width, height int, boxes []image.Rectangle) {
	if h == nil {
		return
	}
	h.size = image.Pt(width, height)
	h.bounds = make([]image.Rectangle, len(boxes))
	copy(h.bounds, boxes)
	for i, card := range h.cards {
		h.cards[i] = strings.Replace(card, "Estimated slot ", "Slot ", 1)
	}
}

func (h *hoverHand) hasVisibleCard() bool {
	for _, box := range h.bounds {
		if !box.Empty() {
			return true
		}
	}
	return false
}

func (h *hoverHand) match(width, height, x, y int) (int, image.Rectangle) {
	client := image.Rect(0, 0, width, height)
	cursor := image.Pt(x, y)
	if width < 320 || height < 240 || !cursor.In(client) {
		return -1, image.Rectangle{}
	}
	if h.bounds == nil {
		slot := handSlot(width, height, x, y, len(h.cards))
		if slot < 0 {
			return -1, image.Rectangle{}
		}
		step := slotWidth(width, height, len(h.cards))
		left := (width-step*len(h.cards))/2 + (len(h.cards)-1-slot)*step
		// Reserve extra width for the card expanding on hover.
		return slot, image.Rect(left-step/2, height*40/100, left+step+step/2, height*86/100+1)
	}
	// Wizard101's logical root can be smaller than the Win32 client area.
	// Allow a logical pixel of rounding on each axis.
	if h.size.X <= 0 || h.size.Y <= 0 || len(h.bounds) != len(h.cards) {
		return -1, image.Rectangle{}
	}
	delta := width*h.size.Y - height*h.size.X
	if delta > width+height || delta < -width-height {
		return -1, image.Rectangle{}
	}
	scale := func(p image.Point) image.Point {
		return image.Pt((p.X*width+h.size.X/2)/h.size.X, (p.Y*height+h.size.Y/2)/h.size.Y)
	}
	match := -1
	for i, box := range h.bounds {
		box = image.Rectangle{Min: scale(box.Min), Max: scale(box.Max)}
		if cursor.In(box) {
			if match != -1 {
				return -1, image.Rectangle{}
			}
			match = i
		}
	}
	if match < 0 {
		return -1, image.Rectangle{}
	}
	box := h.bounds[match]
	return match, image.Rectangle{Min: scale(box.Min), Max: scale(box.Max)}.Intersect(client)
}

func slotWidth(width, height, count int) int {
	return min(height/6, width/8, width/count)
}

func handSlot(width, height, x, y, count int) int {
	if count < 1 || width < 320 || height < 240 || y < height*40/100 || y > height*86/100 {
		return -1
	}
	step := slotWidth(width, height, count)
	offset := x - (width-step*count)/2
	if step == 0 || offset < 0 || offset >= step*count {
		return -1
	}
	return count - 1 - offset/step
}

type hoverPanel struct {
	area  image.Rectangle
	pitch int
	rows  int
	lines []string
}

// Both rectangles are client-relative. The visible part of a window can
// start at a nonzero coordinate when it straddles displays.
func panelLayout(visible, card image.Rectangle, dpi, lines int) hoverPanel {
	if lines <= 0 || visible.Empty() {
		return hoverPanel{}
	}
	preferred := max(23, (23*dpi+48)/96, min(visible.Dx(), visible.Dy())/60)
	margin := min(preferred/2, min(visible.Dx(), visible.Dy())/32)
	client := visible.Inset(margin)
	avoid := card.Inset(-margin)
	left, right, above, below := client, client, client, client
	left.Max.X = min(client.Max.X, avoid.Min.X)
	right.Min.X = max(client.Min.X, avoid.Max.X)
	above.Max.Y = min(client.Max.Y, avoid.Min.Y)
	below.Min.Y = max(client.Min.Y, avoid.Max.Y)

	var best hoverPanel
	bestScore := 0
	for _, space := range []image.Rectangle{left, right, above, below} {
		// Scale type and padding together. Keep a readable minimum and
		// allow paging on small windows instead of clipping the last target.
		limit := min(preferred, space.Dx()/21, space.Dy()/5)
		if limit < 13 {
			continue
		}
		minPitch := min(limit, max(15, preferred*2/3))
		pitch := min(limit, max(minPitch, space.Dy()/(lines+1)))
		rows := space.Dy()/pitch - 1
		w := min(pitch*29, space.Dx())
		score := min(lines, rows) * w
		if score <= bestScore {
			continue
		}
		bestScore = score
		x := space.Min.X
		if space == right {
			x = space.Max.X - w
		}
		best = hoverPanel{area: image.Rect(x, space.Min.Y, x+w, space.Max.Y), pitch: pitch, rows: rows}
	}
	return best
}

func (p *hoverPanel) setLines(lines []string) {
	p.lines = lines
	p.area.Max.Y = p.area.Min.Y + (min(p.rows, len(lines))+1)*p.pitch
}

// Long forecasts rotate without taking keyboard or mouse input.
func (p hoverPanel) page(index int) string {
	if len(p.lines) <= p.rows {
		return strings.Join(p.lines, "\n")
	}
	perPage := p.rows - 1
	count := (len(p.lines) + perPage - 1) / perPage
	page := index % count
	start := page * perPage
	return fmt.Sprintf("Forecast %d/%d\n", page+1, count) + strings.Join(p.lines[start:min(start+perPage, len(p.lines))], "\n")
}
