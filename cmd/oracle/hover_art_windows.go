package main

import (
	"image"
	"image/color"
	_ "image/jpeg"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"wizoracle/web"
)

// Load the dashboard's own paper, night sky and school medallions once.
var hoverArt = sync.OnceValue(func() map[string]*image.RGBA {
	art := make(map[string]*image.RGBA)
	for _, name := range []string{"stars.jpg", "paper.webp", "fire.webp", "ice.webp", "storm.webp", "myth.webp", "life.webp", "death.webp", "balance.webp", "book.webp"} {
		file, err := web.Artwork(name)
		if err != nil {
			continue
		}
		src, _, err := image.Decode(file)
		file.Close()
		if err != nil {
			continue
		}
		img := image.NewRGBA(src.Bounds())
		draw.Draw(img, img.Bounds(), src, image.Point{}, draw.Src)
		art[name] = img
	}
	return art
})

func tile(src *image.RGBA, x, y int, fallback color.RGBA) color.RGBA {
	if src == nil {
		return fallback
	}
	return src.RGBAAt(x%src.Rect.Dx(), y%src.Rect.Dy())
}

// The same bevel frames every size, including the dividers above and
// below the parchment. The outer corners use the popup's color key.
var goldTrim = [...]color.RGBA{
	{47, 21, 14, 255}, {103, 49, 19, 255}, {204, 136, 43, 255}, {255, 224, 120, 255},
	{255, 246, 175, 255}, {246, 183, 56, 255}, {191, 104, 24, 255}, {116, 59, 18, 255}, {67, 31, 19, 255},
}

// Keep the torn edge fixed as a caption follows the expanding card.
func paperEdge(length, trim int) []int {
	edge := make([]int, length)
	for i := range edge {
		t := float64(i) / float64(trim)
		edge[i] = int(float64(trim) * (0.38 + 0.19*math.Sin(1.7*t) + 0.1*math.Sin(3.8*t) + 0.07*math.Cos(8*t)))
	}
	return edge
}

func labelPaper(w, h int, divider bool) *image.RGBA {
	paper := hoverArt()["paper.webp"]
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	trim := max(3, min(h/14, w/32))
	vertical, horizontal := paperEdge(h, trim), paperEdge(w, trim)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			grain := tile(paper, x, y, color.RGBA{180, 150, 90, 255})
			dx, dy := min(x, w-1-x), min(y, h-1-y)
			edge := min(dx-vertical[y], dy-horizontal[x], dx+dy-trim*2)
			var c color.RGBA
			switch {
			case edge < 0:
				continue
			case edge < max(1, trim/3):
				c = color.RGBA{51, 24, 12, 255}
			case edge < trim:
				c = color.RGBA{uint8(57 + edge*141/trim), uint8(30 + edge*124/trim), uint8(16 + edge*76/trim), 255}
			default:
				shade := max(0, 37-(edge-trim)*25/trim)
				if divider && y == h/2 && dx > w/12 {
					shade += 45
				}
				c = color.RGBA{uint8(124 + int(grain.R)/2 - shade), uint8(111 + int(grain.G)/2 - shade), uint8(82 + int(grain.B)/2 - shade), 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func (p hoverPanel) background(school string) *image.RGBA {
	art := hoverArt()
	paper, sky := art["paper.webp"], art["stars.jpg"]
	w, h := p.area.Dx(), p.area.Dy()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	top, bottom := p.px(headerHeight), h-p.px(footerHeight)
	radius, trim := p.px(24), p.px(9)
	for y := 0; y < h; y++ {
		dy := min(y, h-1-y)
		for x := 0; x < w; x++ {
			dx := min(x, w-1-x)
			edge := min(dx, dy)
			if dx < radius && dy < radius {
				edge = radius - int(math.Round(math.Hypot(float64(radius-dx), float64(radius-dy))))
			}
			var c color.RGBA
			switch {
			case edge < 0:
				c = color.RGBA{0, 0, 0, 255}
			case edge < trim:
				c = goldTrim[edge*len(goldTrim)/trim]
			case y >= top-trim/2 && y < top || y >= bottom && y < bottom+trim/2:
				c = goldTrim[(y-top+trim/2)*2*len(goldTrim)/trim%len(goldTrim)]
			case y >= top && y < bottom:
				grain := tile(paper, x, y, color.RGBA{205, 168, 110, 255})
				dist := min(edge-trim, y-top, bottom-y-1)
				shade := max(0, 32-dist*32/p.px(22))
				c = color.RGBA{uint8(min(255, 182+int(grain.R)/3-shade)), uint8(172 + int(grain.G)/3 - shade), uint8(138 + int(grain.B)/3 - shade), 255}
			default:
				star := tile(sky, x, y, color.RGBA{})
				glow := max(0, 32-(dy-trim)*32/p.px(68))
				c = color.RGBA{uint8(23 + glow + int(star.R)/3), uint8(22 + glow + int(star.G)/3), uint8(64 + 2*glow + int(star.B)/3), 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	if school == "pages" {
		return img
	}
	icon := art[strings.ToLower(school)+".webp"]
	if icon == nil {
		icon = art["book.webp"]
	}
	if icon != nil {
		draw.CatmullRom.Scale(img, image.Rect(p.px(17), p.px(14), p.px(81), p.px(78)), icon, icon.Bounds(), draw.Over, nil)
	}
	return img
}
