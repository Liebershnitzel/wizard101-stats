package main

import (
	"image"
	"time"
	"unsafe"

	"golang.org/x/image/draw"
)

type battleOverlay struct {
	hoverOverlay
	position   hoverPosition
	duel       uint64
	previous   []battleLabel
	rings      seatRings
	nextSample time.Time
}

func (o *battleOverlay) close() {
	o.hoverOverlay.close()
	*o = battleOverlay{}
}

// Sample only the foreground game client during the result's short
// lifetime. Reduce it directly into a temporary DIB on the HUD thread.
func sampleRings(p hoverPosition) seatRings {
	if p.window == 0 || p.width <= 0 || p.height <= 0 {
		return seatRings{}
	}
	w := min(640, p.width)
	h := min(480, p.height*w/p.width)
	if h < 64 {
		return seatRings{}
	}
	dc, _, _ := user32.NewProc("GetDC").Call(p.window)
	if dc == 0 {
		return seatRings{}
	}
	defer user32.NewProc("ReleaseDC").Call(p.window, dc)
	mem, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(dc)
	defer gdi32.NewProc("DeleteDC").Call(mem)
	header := [10]int32{40, int32(w), -int32(h), 32<<16 | 1}
	var bits *byte
	bitmap, _, _ := gdi32.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return seatRings{}
	}
	defer gdi32.NewProc("DeleteObject").Call(bitmap)
	selectObject := gdi32.NewProc("SelectObject")
	old, _, _ := selectObject.Call(mem, bitmap)
	defer selectObject.Call(mem, old)
	gdi32.NewProc("SetStretchBltMode").Call(mem, 3) // COLORONCOLOR
	ok, _, _ := gdi32.NewProc("StretchBlt").Call(mem, 0, 0, uintptr(w), uintptr(h), dc, 0, 0, uintptr(p.width), uintptr(p.height), 0xCC0020)
	if ok == 0 {
		return seatRings{}
	}
	gdi32.NewProc("GdiFlush").Call()
	rings := findRings(unsafe.Slice(bits, w*h*4), w, h)
	sample := hoverHand{size: image.Pt(w, h)}
	for i, r := range rings {
		rings[i] = sample.scaleBox(r, p.width, p.height)
	}
	return rings
}

func (o *battleOverlay) show(p hoverPosition, h *hoverHand, now time.Time) bool {
	if o.duel != h.report.id || !p.sameTarget(o.position) {
		o.close()
		o.position, o.duel = p, h.report.id
	}
	if !now.Before(o.nextSample) {
		o.rings = seatRings{}
		for _, e := range h.report.enemies {
			if !h.report.planning && now.Before(e.hit.until) {
				o.rings = sampleRings(p)
				o.nextSample = now.Add(125 * time.Millisecond)
				break
			}
		}
	}
	key, _, _ := shiftKey.Call(0x10)
	labels := h.battleLabels(p, o.rings, now, key&0x8000 != 0)
	if !o.resize(len(labels), p.cursor) {
		return false
	}
	for i, label := range labels {
		w := o.layers[i].window
		changed := i >= len(o.previous) || o.previous[i] != label
		if changed && !paintResult(w, label, h.report) {
			return false
		}
		if changed || !hoverTopmost(w) {
			if showHover(w, p, label.area) != nil {
				return false
			}
		}
	}
	o.previous = labels
	return true
}

func paintResult(window uintptr, label battleLabel, b *battleReport) bool {
	width, height := label.area.Dx(), label.area.Dy()
	img := labelPaper(width, height, false)
	bounds := img.Bounds().Inset(max(3, height/8))
	if label.hover && label.spell != nil && b.icon != nil {
		if icon := b.icon(label.spell); icon != nil {
			iconArea := image.Rectangle{Min: bounds.Min, Max: bounds.Min.Add(image.Pt(bounds.Dy(), bounds.Dy()))}
			draw.CatmullRom.Scale(img, iconArea, icon, icon.Bounds(), draw.Over, nil)
			bounds.Min.X = iconArea.Max.X + 2
		}
	}
	return paintBitmap(window, img, func(dc uintptr) {
		if label.ko {
			ko := bounds
			ko.Min.X = bounds.Max.X - height
			drawFitted(dc, "KO", ko, height*11/20, 9, claret, centerAlign, false)
			bounds.Max.X = ko.Min.X
		}
		drawFitted(dc, label.text, bounds, height*3/5, 9, ink, centerAlign, false)
	})
}
