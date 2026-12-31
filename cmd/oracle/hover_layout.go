package main

import (
	"image"
	"strings"
)

type point struct{ x, y int32 }

type hoverPosition struct {
	window              uintptr
	origin, cursor      point
	width, height, slot int
	card                image.Rectangle
	visible             image.Rectangle
}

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
	match := -1
	for i, box := range h.bounds {
		box = h.scaleBox(box, width, height)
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
	return match, h.scaleBox(box, width, height).Intersect(client)
}

func (h *hoverHand) scaleBox(box image.Rectangle, width, height int) image.Rectangle {
	scale := func(p image.Point) image.Point {
		return image.Pt((p.X*width+h.size.X/2)/h.size.X, (p.Y*height+h.size.Y/2)/h.size.Y)
	}
	return image.Rectangle{Min: scale(box.Min), Max: scale(box.Max)}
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

// The artwork uses a 460-unit canvas. Scale the entire panel together,
// reserving a header and footer even when the body has to paginate.
const (
	panelWidth   = 460
	headerHeight = 84
	footerHeight = 42
	lineHeight   = 26
	targetHeight = 156
)

type hoverPanel struct {
	area        image.Rectangle
	pitch, rows int
	lines       []string
}

func (p hoverPanel) px(units int) int {
	return (units*p.area.Dx() + panelWidth/2) / panelWidth
}

// Use the far edge from the card. The window may span displays, so the
// visible client need not start at (0,0). Quantize widths to keep the
// panel steady while the hovered card grows.
func panelLayout(visible, card image.Rectangle, dpi, lines int) hoverPanel {
	if lines <= 0 || visible.Empty() {
		return hoverPanel{}
	}
	short := min(visible.Dx(), visible.Dy())
	margin := max(4, short/60)
	client := visible.Inset(margin)
	avoid := card.Inset(-margin)
	left, right, above, below := client, client, client, client
	left.Max.X = min(client.Max.X, avoid.Min.X)
	right.Min.X = max(client.Min.X, avoid.Max.X)
	above.Max.Y = min(client.Max.Y, avoid.Min.Y)
	below.Min.Y = max(client.Min.Y, avoid.Max.Y)

	// Cap size against the game, even when a small window is on a high-DPI
	// desktop. Preserve a legible floor on older, low-resolution clients.
	preferred := max(panelWidth*dpi/96, short/3)
	preferred = min(preferred, max(304, short*5/12), max(304, visible.Dx()*27/100))
	var best hoverPanel
	bestScore := 0
	if card.Min.X+card.Max.X < visible.Min.X+visible.Max.X {
		left, right = right, left
	}
	for _, space := range []image.Rectangle{left, right, above, below} {
		if space.Empty() {
			continue
		}
		width := min(space.Dx(), preferred, space.Dy()*panelWidth/(headerHeight+footerHeight+targetHeight))
		width = width / 8 * 8
		if width < 120 {
			continue
		}
		// Prefer space for whole targets over splitting a comparison.
		fit := space.Dy() * panelWidth / (headerHeight + footerHeight + lines*lineHeight)
		if fit >= max(240, width*4/5) && fit < width {
			width = fit / 8 * 8
		}
		x := space.Min.X
		if space.Min.X > client.Min.X {
			x = space.Max.X - width
		}
		panel := hoverPanel{area: image.Rect(x, space.Min.Y, x+width, space.Max.Y)}
		panel.pitch = panel.px(lineHeight)
		panel.rows = (space.Dy()*panelWidth/width - headerHeight - footerHeight) / lineHeight
		score := width * (min(panel.rows, lines) + min(12, lines))
		if panel.rows >= targetHeight/lineHeight && score > bestScore {
			bestScore, best = score, panel
		}
	}
	return best
}

// Insert continuation headings after wrapping so they count toward the
// page height and never displace a forecast line.
func (p hoverPanel) withTargetHeadings(lines []string, targets []hoverTarget) []string {
	if len(targets) == 0 || len(lines) <= p.rows || p.rows < 2 {
		return lines
	}
	var current string
	var out []string
	for _, line := range lines {
		if len(targets) > 0 && strings.HasPrefix(line, targets[0].name+"  •") {
			current = targets[0].name
			targets = targets[1:]
		} else if strings.HasPrefix(line, "Some targets unavailable") {
			current = ""
		} else if current != "" && len(out)%p.rows == 0 {
			out = append(out, current+"  •  continued")
		}
		out = append(out, line)
	}
	return out
}

func (p *hoverPanel) setLines(lines []string) {
	p.lines = lines
	p.area.Max.Y = p.area.Min.Y + p.px(headerHeight+footerHeight+min(p.rows, len(lines))*lineHeight)
}

func (p hoverPanel) page(index int) string {
	start := index % pageCount(len(p.lines), p.rows) * p.rows
	return strings.Join(p.lines[start:min(start+p.rows, len(p.lines))], "\n")
}

func pageCount(n, perPage int) int {
	return max(1, (n+perPage-1)/perPage)
}
