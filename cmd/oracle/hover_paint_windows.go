package main

import (
	"fmt"
	"image"
	"strings"
	"syscall"
	"unsafe"

	"wizoracle/internal/debuglog"
)

// Normal hover uses transparent labels on the existing health strips.
// The full forecast sheet is only shown for the duration of Shift.
type hoverView struct {
	hoverPanel
	card             hoverPreview
	estimated        bool
	pageIndex, pages int
}

func detailView(window uintptr, p hoverPosition, h *hoverHand) hoverView {
	view := hoverView{card: h.previews[p.slot], estimated: h.bounds == nil}
	_, body, _ := strings.Cut(h.cards[p.slot], "\n")
	_, text, _ := strings.Cut(body, "\n")
	view.hoverPanel = panelLayout(p.visible, p.card, hoverDPI(window), strings.Count(text, "\n")+1)
	if view.area.Empty() {
		return view
	}
	maxBody := p.visible.Dy()*3/5*panelWidth/view.area.Dx() - headerHeight - footerHeight
	view.rows = min(view.rows, max(targetHeight/lineHeight, maxBody/lineHeight))
	lines := wrapHover(window, view.hoverPanel, text)
	view.setLines(view.withTargetHeadings(lines, view.card.targets))
	view.pages = pageCount(len(view.lines), view.rows)
	return view
}

type hoverCanvas struct {
	hoverView
	dc uintptr
}

const (
	ink         = 0x432010
	claret      = 0x90231b
	violet      = 0x56207d
	green       = 0x17552b
	honey       = 0xffdf80
	cream       = 0xfff3cf
	leftAlign   = 0
	centerAlign = 1
)

func winColor(rgb int) uintptr {
	return uintptr((rgb&255)<<16 | rgb&0xff00 | rgb>>16)
}

// Size the text in the same logical space as the frame. Tighten only
// individual long names or ranges, never the surrounding forecast.
func (c hoverCanvas) text(value string, x, y, width, height, size, rgb, align int, serif bool) {
	if value == "" {
		return
	}
	area := image.Rect(c.px(x), c.px(y), c.px(x+width), c.px(y+height))
	drawFitted(c.dc, value, area, c.px(size), c.px(14), rgb, align, serif)
}

func drawFitted(dc uintptr, value string, area image.Rectangle, fontSize, minimum, rgb, align int, serif bool) {
	if value == "" {
		return
	}
	r := rect{int32(area.Min.X), int32(area.Min.Y), int32(area.Max.X), int32(area.Max.Y)}
	ptr, _ := syscall.UTF16PtrFromString(value)
	drawText := user32.NewProc("DrawTextW")
	const singleLine = 0x20 | 0x800 | 0x04
	const measure = 0x400
	const ellipsis = 0x8000
	selectObject := gdi32.NewProc("SelectObject")
	deleteObject := gdi32.NewProc("DeleteObject")
	font := hoverFont(fontSize, serif)
	old, _, _ := selectObject.Call(dc, font)
	bounds := r
	drawText.Call(dc, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), uintptr(unsafe.Pointer(&bounds)), singleLine|measure)
	if bounds.right > r.right {
		smaller := max(minimum, fontSize*int(r.right-r.left)/int(bounds.right-bounds.left))
		fitted := hoverFont(smaller, serif)
		selectObject.Call(dc, fitted)
		deleteObject.Call(font)
		font = fitted
	}
	gdi32.NewProc("SetTextColor").Call(dc, winColor(rgb))
	drawText.Call(dc, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), uintptr(singleLine|ellipsis|align))
	selectObject.Call(dc, old)
	deleteObject.Call(font)
}

func (c hoverCanvas) render() {
	c.text(c.card.title, 92, 11, 346, 39, 29, honey, leftAlign, true)
	c.text(c.card.info, 93, 48, 345, 26, 17, cream, leftAlign, false)
	var footer []string
	if c.estimated {
		footer = append(footer, "Estimated slot")
	}
	if c.pages > 1 {
		footer = append(footer, fmt.Sprintf("%d / %d", c.pageIndex+1, c.pages))
	}
	lines := strings.Split(c.page(c.pageIndex), "\n")
	for i, line := range lines {
		rgb := ink
		switch {
		case strings.HasPrefix(line, "Normal "):
			rgb = claret
		case strings.HasPrefix(line, "Crit "), strings.HasPrefix(line, "All crit "):
			rgb = violet
		case strings.HasPrefix(line, "+"):
			rgb = green
		}
		c.text(line, 23, headerHeight+i*lineHeight+1, 414, lineHeight, 18, rgb, leftAlign, false)
	}
	bodyHeight := min(c.rows, len(c.lines)) * lineHeight
	footer = append(footer, "Release Shift to return")
	c.text(strings.Join(footer, "   •   "), 16, headerHeight+bodyHeight+3, 428, 31, 16, honey, centerAlign, false)
}

func paintSchedule(window uintptr, label hoverLabel) bool {
	target := label.target
	w, h := label.area.Dx(), label.area.Dy()
	schedule := target.schedule
	pulses, totals, pages := schedule.page(h, label.pageIndex)
	first, _, _ := schedule.page(h, 0)
	count := len(first) + len(totals)
	line := h / (count + 2)
	top := (h - line*(count+1)) / 2
	img := labelPaper(w, h, false)
	// Separate the pulse list from its totals using the same ink as the
	// two-line tab. The HP row always refers to the complete spell.
	divider := top + (len(first)+1)*line
	for x := w / 12; x < w-w/12; x++ {
		c := img.RGBAAt(x, divider)
		c.R, c.G, c.B = c.R-c.R/4, c.G-c.G/4, c.B-c.B/4
		img.SetRGBA(x, divider, c)
	}
	return paintBitmap(window, img, func(dc uintptr) {
		size := min(w/10, max(10, line*3/4))
		hasCrit := target.critical.label != ""
		cell := func(text string, y, left, right, rgb, align int) {
			r := image.Rect(w*left/100, y, w*right/100, y+line)
			if low, high, ok := strings.Cut(text, "–"); ok {
				middle := y + line/2
				font := max(9, line*3/8)
				drawFitted(dc, low+"–", image.Rect(r.Min.X, y, r.Max.X, middle), font, 9, rgb, align, false)
				drawFitted(dc, high, image.Rect(r.Min.X, middle, r.Max.X, r.Max.Y), font, 9, rgb, align, false)
				return
			}
			drawFitted(dc, text, r, size, 9, rgb, align, false)
		}
		normal := ink
		if target.heal {
			normal = green
		}
		heading := "Damage"
		if target.heal {
			heading = "Healing"
		}
		if pages > 1 {
			cell(fmt.Sprintf("%d/%d", label.pageIndex+1, pages), top, 6, 34, ink, leftAlign)
		}
		if hasCrit {
			cell("Normal", top, 35, 65, normal, centerAlign)
			cell("Crit", top, 67, 96, violet, centerAlign)
		} else {
			cell(heading, top, 39, 95, normal, centerAlign)
		}
		drawRow := func(row pulseRow, y int) {
			left, right := normal, violet
			if row.label == "HP left" {
				left, right = claret, claret
			}
			cell(row.label, y, 6, 34, ink, leftAlign)
			if hasCrit {
				cell(row.normal, y, 35, 65, left, centerAlign)
				cell(row.critical, y, 67, 96, right, centerAlign)
			} else {
				cell(row.normal, y, 39, 95, left, centerAlign)
			}
		}
		for i, row := range pulses {
			drawRow(row, top+(i+1)*line)
		}
		for i, row := range totals {
			drawRow(row, divider+i*line)
		}
	})
}

// Draw a short parchment tab, keeping amounts and resulting HP in the
// same columns for both rolls. The detailed sheet carries the full ranges.
func paintLabel(window uintptr, label hoverLabel) bool {
	w, h := label.area.Dx(), label.area.Dy()
	target := label.target
	if target.schedule != nil {
		return paintSchedule(window, label)
	}
	two := target.critical.label != "" || label.second != ""
	img := labelPaper(w, h, two)
	return paintBitmap(window, img, func(dc uintptr) {
		line := h * 3 / 4
		if two {
			line = h * 2 / 5
		}
		top := (h - line) / 2
		if two {
			top = h/2 - line
		}

		if target.normal.label == "" {
			padding := line * 2 / 3
			drawFitted(dc, label.first, image.Rect(padding, top, w-padding, top+line), line*2/3, 10, ink, centerAlign, false)
			drawFitted(dc, label.second, image.Rect(padding, top+line, w-padding, top+2*line), line*3/5, 10, violet, centerAlign, false)
			return
		}

		// A reduced width should never squeeze a long range into illegible
		// numerals. Prioritize the roll, retaining a guaranteed KO.
		roll := func(out hoverOutcome, y, rgb int) {
			if out.label == "" {
				return
			}
			fontSize := min(line*4/5, max(12, w/10))
			column := func(text string, left, right, size, color, align int) {
				r := image.Rect(w*left/100, y, w*right/100, y+line)
				drawFitted(dc, text, r, size, 9, color, align, false)
			}
			if w < 100 {
				column(out.label, 6, 39, fontSize, rgb, leftAlign)
				amount := out.amount
				if out.remaining == "KO" {
					amount = "KO"
				}
				column(amount, 39, 94, fontSize, rgb, centerAlign)
				return
			}
			column(out.label, 6, 25, fontSize*9/10, rgb, leftAlign)
			if out.remaining == "KO" {
				column(out.amount, 26, 72, fontSize, rgb, centerAlign)
				column("KO", 73, 95, fontSize, claret, centerAlign)
			} else if out.remaining == "" || len(out.amount)+len(out.remaining) > 15 {
				column(out.amount, 27, 94, fontSize, rgb, centerAlign)
			} else {
				column(out.amount, 25, 54, fontSize, rgb, centerAlign)
				column("♥", 54, 66, fontSize, 0xa61214, centerAlign)
				column(out.remaining, 66, 95, fontSize, 0x941819, centerAlign)
			}
		}
		normal := ink
		if target.heal {
			normal = green
		}
		roll(target.normal, top, normal)
		roll(target.critical, top+line, violet)
	})
}

func paintHover(window uintptr, view hoverView) bool {
	return paintBitmap(window, view.background(view.card.school), func(dc uintptr) { hoverCanvas{view, dc}.render() })
}

// Paint off screen, then swap the finished bitmap into the click-through
// STATIC control in one message. GDI expects top-down BGRA pixels.
func paintBitmap(window uintptr, img *image.RGBA, render func(uintptr)) bool {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	dc, _, _ := user32.NewProc("GetDC").Call(window)
	defer user32.NewProc("ReleaseDC").Call(window, dc)
	mem, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(dc)
	defer gdi32.NewProc("DeleteDC").Call(mem)
	header := [10]int32{40, int32(width), -int32(height), 32<<16 | 1}
	var bits *byte
	bitmap, _, err := gdi32.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		debuglog.Warn("hover", "Could not allocate forecast bitmap: %v", err)
		return false
	}
	pixels := unsafe.Slice(bits, len(img.Pix))
	for i := 0; i < len(pixels); i += 4 {
		pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], 0
	}
	selectObject := gdi32.NewProc("SelectObject")
	old, _, _ := selectObject.Call(mem, bitmap)
	gdi32.NewProc("SetBkMode").Call(mem, 1)
	render(mem)
	selectObject.Call(mem, old)
	const setImage = 0x172
	previous, _, _ := user32.NewProc("SendMessageW").Call(window, setImage, 0, bitmap)
	if previous != 0 {
		gdi32.NewProc("DeleteObject").Call(previous)
	}
	return true
}
