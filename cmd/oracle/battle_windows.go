package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

// All hit testing uses the game's cursor, including the controls on the
// sheet. The transparent popups never intercept game clicks or take focus.
type battleOverlay struct {
	tabs                    hoverOverlay
	detail                  hoverOverlay
	position                hoverPosition
	duel, focus             uint64
	entered, outside, dwell time.Time
	section                 reportSection
	index, page             int
	lastControl             int
	view                    battleView
	anchor                  image.Rectangle
	previous                []battleTab
	report                  *battleReport
	shift                   bool
}

type battleView struct {
	hoverPanel
	reportSheet
	section                 reportSection
	index, pageIndex, pages int
}

func (o *battleOverlay) close() {
	o.tabs.close()
	o.detail.close()
	*o = battleOverlay{}
}

func (o *battleOverlay) selectTab(gid uint64, now time.Time) {
	o.detail.close()
	o.focus = gid
	o.entered = now
	o.outside = time.Time{}
	o.section = castsSection
	o.shift = false
	o.index, o.page, o.lastControl = 0, 0, 0
	o.report = nil
	o.view = battleView{}
}

func (o *battleOverlay) show(p hoverPosition, h *hoverHand, now time.Time) bool {
	b := h.report
	if !b.until.IsZero() && !now.Before(b.until) {
		return false
	}
	if o.duel != b.id || !p.sameTarget(o.position) {
		o.close()
		o.duel, o.position = b.id, p
	}
	tabs := h.battleTabs(p)
	if !o.tabs.resize(len(tabs), p.cursor) {
		return false
	}
	cursor := image.Pt(int(p.cursor.x-p.origin.x), int(p.cursor.y-p.origin.y))
	var over uint64
	for i, t := range tabs {
		w := o.tabs.layers[i].window
		changed := i >= len(o.previous) || o.previous[i] != t
		if changed && !paintBattleTab(w, t, b) {
			return false
		}
		if changed || !hoverTopmost(w) {
			if showHover(w, p, t.area) != nil {
				return false
			}
		}
		if cursor.In(t.area) {
			over = t.gid
		}
	}
	o.previous = tabs
	if over != 0 && over != o.focus {
		o.selectTab(over, now)
	}
	if o.focus == 0 {
		return true
	}
	i := slices.IndexFunc(tabs, func(t battleTab) bool { return t.gid == o.focus })
	if i < 0 {
		o.selectTab(0, now)
		return true
	}
	if over == 0 && !cursor.In(o.view.area) {
		if o.outside.IsZero() {
			o.outside = now
		}
		if now.Sub(o.outside) > 180*time.Millisecond || o.view.area.Empty() {
			o.selectTab(0, now)
		}
		return true
	}
	o.outside = time.Time{}
	if now.Sub(o.entered) < 180*time.Millisecond {
		return true
	}
	if !o.detail.resize(1, p.cursor) {
		return false
	}
	u := b.units[o.focus]
	if o.report == nil {
		if c := u.latest(); c != nil {
			o.index = slices.Index(u.casts, c)
		} else if len(u.received) > 0 {
			o.section = takenSection
		} else {
			o.section = effectsSection
		}
	}
	key, _, _ := shiftKey.Call(0x10)
	shifted := key&0x8000 != 0
	if shifted != o.shift {
		o.shift = shifted
		o.section, o.index, o.page = castsSection, 0, 0
		if shifted {
			o.section = effectsSection
		}
	}
	o.navigate(cursor, now)
	w := o.detail.layers[0].window
	if o.report != b || o.view.section != o.section || o.view.index != o.index || o.view.pageIndex != o.page || o.view.area.Empty() || o.anchor != tabs[i].area {
		panel := reportPanel(p, tabs[i].area)
		if panel.area.Empty() {
			return false
		}
		sheet := b.inspect(u, o.section, o.index)
		lines := wrapHover(w, panel, strings.Join(sheet.lines, "\n"))
		// Keep the navigation controls under the cursor when a new
		// selection has fewer rows.
		if o.view.area.Dx() == panel.area.Dx() && o.anchor == tabs[i].area {
			for len(lines) < min(panel.rows, len(o.view.hoverPanel.lines)) {
				lines = append(lines, "")
			}
		}
		if len(lines) < panel.rows {
			old := panel.area
			panel.setLines(lines)
			if old.Max.Y == tabs[i].area.Min.Y {
				panel.area = panel.area.Add(image.Pt(0, old.Max.Y-panel.area.Max.Y))
			}
		} else {
			panel.lines = lines
		}
		pages := pageCount(len(lines), panel.rows)
		o.index = min(o.index, sheet.count-1)
		o.page = min(o.page, pages-1)
		view := battleView{hoverPanel: panel, reportSheet: sheet, section: o.section, index: o.index, pageIndex: o.page, pages: pages}
		changed := o.view.area != view.area || o.view.title != view.title || o.view.subtitle != view.subtitle ||
			o.view.school != view.school || o.view.spell != view.spell || o.view.count != view.count ||
			o.view.section != view.section || o.view.index != view.index || o.view.pageIndex != view.pageIndex ||
			!slices.Equal(o.view.hoverPanel.lines, view.hoverPanel.lines)
		if changed {
			if !paintBattleView(w, view, b) || showHover(w, p, view.area) != nil {
				return false
			}
		}
		o.report, o.view, o.anchor = b, view, tabs[i].area
	}
	return hoverTopmost(w) || showHover(w, p, o.view.area) == nil
}

const (
	previousRecord = 10 + iota
	nextRecord
	previousPage
	nextPage
)

func (v battleView) control(pt image.Point) int {
	if !pt.In(v.area) {
		return 0
	}
	pt = pt.Sub(v.area.Min)
	if pt.Y >= v.area.Dy()-v.px(footerHeight) {
		return 1 + pt.X*len(sectionNames)/v.area.Dx()
	}
	if pt.Y < v.px(headerHeight) {
		if v.count > 1 && pt.X >= v.px(333) {
			if pt.X < v.px(395) {
				return previousRecord
			}
			return nextRecord
		}
		if v.pages > 1 && pt.X < v.px(87) {
			if pt.X < v.px(46) {
				return previousPage
			}
			return nextPage
		}
	}
	return 0
}

func (o *battleOverlay) navigate(pt image.Point, now time.Time) {
	v := o.view
	control := v.control(pt)
	if control != o.lastControl {
		o.lastControl, o.dwell = control, now
		return
	}
	if control == 0 || o.dwell.IsZero() || now.Sub(o.dwell) < 280*time.Millisecond {
		return
	}
	o.dwell = time.Time{}
	switch control {
	case previousRecord:
		o.index, o.page = (o.index+v.count-1)%v.count, 0
	case nextRecord:
		o.index, o.page = (o.index+1)%v.count, 0
	case previousPage:
		o.page = (o.page + v.pages - 1) % v.pages
	case nextPage:
		o.page = (o.page + 1) % v.pages
	default:
		if section := reportSection(control - 1); section != o.section {
			if section > mathSection || o.section > mathSection {
				o.index = 0
			}
			o.section, o.page = section, 0
		}
	}
}

func paintBattleTab(w uintptr, t battleTab, b *battleReport) bool {
	width, height := t.area.Dx(), t.area.Dy()
	img := labelPaper(width, height, false)
	pad := max(3, height/10)
	left := pad
	if width >= height*3 {
		var icon image.Image
		if t.spell != nil && b.icon != nil {
			icon = b.icon(t.spell)
		}
		if icon == nil {
			school := hoverArt()[strings.ToLower(t.school)+".webp"]
			if school == nil {
				school = hoverArt()["book.webp"]
			}
			if school != nil {
				icon = school
			}
		}
		if icon != nil {
			draw.CatmullRom.Scale(img, image.Rect(pad, pad, height-pad, height-pad), icon, icon.Bounds(), draw.Over, nil)
			left = height
		}
	}
	return paintBitmap(w, img, func(dc uintptr) {
		drawFitted(dc, t.title, image.Rect(left, pad/2, width-pad, height/2+1), height*2/5, 10, ink, centerAlign, false)
		rgb := claret
		if strings.HasPrefix(t.summary, "+") {
			rgb = green
		}
		drawFitted(dc, t.summary, image.Rect(left, height/2-1, width-pad, height-pad/2), height*2/5, 10, rgb, centerAlign, false)
	})
}

func paintBattleView(w uintptr, v battleView, b *battleReport) bool {
	school := v.school
	if v.pages > 1 {
		school = "pages"
	}
	img := v.background(school)
	if v.pages == 1 && v.spell != nil && b.icon != nil {
		if icon := b.icon(v.spell); icon != nil {
			draw.CatmullRom.Scale(img, image.Rect(v.px(17), v.px(14), v.px(81), v.px(78)), icon, icon.Bounds(), draw.Over, nil)
		}
	}
	return paintBitmap(w, img, func(dc uintptr) {
		c := hoverCanvas{hoverView: hoverView{hoverPanel: v.hoverPanel}, dc: dc}
		if v.pages > 1 {
			c.text("‹ Page ›", 12, 9, 72, 36, 19, honey, centerAlign, false)
			c.text(fmt.Sprintf("%d / %d", v.pageIndex+1, v.pages), 12, 43, 72, 28, 17, cream, centerAlign, false)
		}
		width := 346
		if v.count > 1 {
			width = 235
			c.text("‹ New", 333, 12, 56, 34, 16, honey, centerAlign, false)
			c.text("Old ›", 395, 12, 51, 34, 16, honey, centerAlign, false)
			c.text(fmt.Sprintf("%d / %d", v.index+1, v.count), 335, 46, 106, 25, 16, cream, centerAlign, false)
		}
		c.text(v.title, 92, 11, width, 37, 26, honey, leftAlign, true)
		c.text(v.subtitle, 92, 47, width, 27, 18, cream, leftAlign, false)
		for i, line := range strings.Split(v.page(v.pageIndex), "\n") {
			rgb := ink
			switch {
			case strings.Contains(line, " heal"), strings.Contains(line, "healing"):
				rgb = green
			case strings.Contains(line, " damage"), strings.Contains(line, " KO"), strings.HasPrefix(line, "To you"):
				rgb = claret
			case strings.HasPrefix(line, "Forecast"), strings.HasPrefix(line, "Base card"):
				rgb = violet
			}
			c.text(line, 23, headerHeight+lineHeight*i, 414, lineHeight, 18, rgb, leftAlign, false)
		}
		for i, name := range sectionNames {
			rgb := cream
			if reportSection(i) == v.section {
				name = "• " + name + " •"
				rgb = honey
			}
			col := panelWidth / len(sectionNames)
			c.text(name, i*col+5, headerHeight+min(v.rows, len(v.hoverPanel.lines))*lineHeight+3, col-10, 31, 17, rgb, centerAlign, false)
		}
	})
}
