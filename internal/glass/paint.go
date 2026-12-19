// Package glass draws the shared Penghu landscape surface without a GPU.
package glass

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

const (
	W         = 1280
	H         = 800
	ink       = 0x101528
	secondary = 0x404d70
	violet    = 0x6246ea
	green     = 0x08794b
	amber     = 0x884900
	red       = 0xa33048
	white     = 0xffffff
)

type canvas struct{ *image.RGBA }
type rgb struct{ r, g, b float64 }

func col(n int) rgb          { return rgb{float64(n >> 16), float64(n >> 8 & 255), float64(n & 255)} }
func clip(v float64) float64 { return min(1, max(0, v)) }
func (a rgb) mix(b rgb, f float64) rgb {
	f = clip(f)
	return rgb{a.r + (b.r-a.r)*f, a.g + (b.g-a.g)*f, a.b + (b.b-a.b)*f}
}
func (c canvas) at(x, y int) rgb {
	p := c.RGBAAt(x, y)
	return rgb{float64(p.R), float64(p.G), float64(p.B)}
}
func (c canvas) put(x, y int, a rgb) {
	c.SetRGBA(x, y, color.RGBA{uint8(a.r + .5), uint8(a.g + .5), uint8(a.b + .5), 255})
}
func (c canvas) blend(x, y int, a rgb, f float64) {
	p := c.RGBAAt(x, y)
	if p.A == 255 {
		c.put(x, y, rgb{float64(p.R), float64(p.G), float64(p.B)}.mix(a, f))
		return
	}
	f = clip(f)
	// Tiles are painted in premultiplied RGBA and composited over the fixed shell.
	c.SetRGBA(x, y, color.RGBA{
		uint8(a.r*f + float64(p.R)*(1-f) + .5),
		uint8(a.g*f + float64(p.G)*(1-f) + .5),
		uint8(a.b*f + float64(p.B)*(1-f) + .5),
		uint8(255*f + float64(p.A)*(1-f) + .5),
	})
}
func sq(x float64) float64      { return x * x }
func glow(x, y float64) float64 { return math.Exp(-x*x - y*y) }

func paintWallpaper(c canvas) {
	if pilotBuild {
		defer measureDraw("Wallpaper")()
	}
	for y := range H {
		if pilotBuild && y&7 == 0 && interrupted() {
			return
		}
		for x := range W {
			u, v := float64(x)/W, float64(y)/H
			a := col(0xc4c9f5).mix(col(0xddeaff), glow((u-.73)*6, v*4)+glow((u-.36)*5, (v-.85)*4))
			a = a.mix(col(0xf0f2ff), .8*glow(u*5, (v-.69)*5)+.54*glow((u-.17)*5, (v-.2)*5))
			a = a.mix(col(0xaac7ff), .75*glow((u-.37)*5, (v-.47)*4))
			a = a.mix(col(0xffc9f0), glow((u-1)*5, (v-.6)*4)+.48*glow((u-.56)*8, (v-.67)*5))
			d := math.Hypot(float64(x-1240), float64(y-856)) - 261
			c.put(x, y, a.mix(col(white), .34*glow(d/9, 0)+.12*glow(d/45, 0)).mix(col(0xffc1ef), clip(-d/50)*u*.86))
		}
	}
}
func paintChrome(c canvas) {
	c.panel(40, 25, 79, 72, 34)
	c.orb(80, 61, 36)
	c.text(188, 59, 45, ink, 130, true, "EVE")
	for i := range 4 {
		c.panel(945+i*79, 29, 62, 62, 23)
		c.panel(234+i*207, 636, 190, 119, 39)
	}
}
func (c canvas) box(x, y, w, h, r, fill int, alpha float64, glass bool) {
	if pilotBuild {
		defer measureDraw("Box")()
	}
	pad := 1
	if glass {
		pad = 32
	}
	for j := -pad; j < h+pad; j++ {
		if pilotBuild && w >= 256 && j&31 == 0 && interrupted() {
			return
		}
		// On straight horizontal spans the distance, tint and shadow
		// are constant. Leave the curved ends to the original shader.
		inset := max(r, min(j, h-1-j))
		if !glass {
			inset = r
		}
		span := pilotBuild && fill != violet && w-2*inset >= 16 && x >= 0 && x+w <= c.Rect.Dx() && y+j >= 0 && y+j < c.Rect.Dy() && c.Rect.Min.X == 0 && c.Rect.Min.Y == 0
		for i := -pad; i < w+pad; i++ {
			if span && i == inset {
				c.pilotSpan(x, y+j, w, h, j, inset, fill, alpha, glass)
				i = w - inset - 1
				continue
			}
			u, v := float64(i)+.5, float64(j)+.5
			dx, dy := math.Abs(u-float64(w)/2)-float64(w)/2+float64(r), math.Abs(v-float64(h)/2)-float64(h)/2+float64(r)
			d := math.Sqrt(sq(max(dx, 0))+sq(max(dy, 0))) + min(max(dx, dy), 0) - float64(r)
			if d > 1 {
				if glass && c.RGBAAt(x+i, y+j).A != 0 {
					c.blend(x+i, y+j, col(0x4d4aa3), .13*glow(d/17, 0)*clip(v/float64(h)+.1))
				}
				continue
			}
			if d >= 0.5 && c.RGBAAt(x+i, y+j).A == 0 {
				continue
			}
			a := col(fill)
			if glass {
				a = c.at(x+i, y+j).mix(a, alpha+.12*sq(1-v/float64(h))+.13*glow(d/12, 0))
				if fill == violet {
					a = col(0x939afd).mix(col(violet), u/float64(w)).mix(col(0xff91ed), sq(u/float64(w)))
				}
				a = a.mix(col(white), (.75*glow(d/1.8, 0)+.24*glow(d/7, 0))*(.35+.65*math.Abs(u/float64(w)+v/float64(h)-1)))
				c.blend(x+i, y+j, a, .5-d)
			} else {
				c.blend(x+i, y+j, a, alpha*clip(.5-d))
			}
		}
	}
}
func (c canvas) panel(x, y, w, h, r int) { c.box(x, y, w, h, r, 0xf3f5fc, .42, true) }
func (c canvas) line(x, y, u, v, w, n int) {
	steps := max(1, abs(x-u), abs(y-v))
	for k := 0; k <= steps; k++ {
		c.box(x+(u-x)*k/steps-w/2, y+(v-y)*k/steps-w/2, w, w, w/2, n, 1, false)
	}
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

//go:embed atlas.png
var atlas []byte

//go:embed widths.bin
var widths []byte
var font = sync.OnceValue(func() *image.Gray {
	a, e := png.Decode(bytes.NewReader(atlas))
	if e != nil {
		panic(e)
	}
	return a.(*image.Gray)
})

func (c canvas) text(x, y, size, n, limit int, bold bool, s string) {
	c.aligned(x, y, size, n, limit, bold, s, false)
}
func (c canvas) aligned(x, y, size, n, limit int, bold bool, s string, leading bool) {
	if pilotBuild {
		defer measureDraw("Text")()
	}
	if len(s) > 128 {
		s = s[:125] + "..."
	}
	glyph := func(r rune) int {
		if r < 32 || r > 126 {
			r = '?'
		}
		if bold {
			return int(r) + 64
		}
		return int(r) - 32
	}
	width := func() int {
		w := 0
		for _, r := range s {
			w += int(widths[glyph(r)])
		}
		return w * size / 64
	}
	for size > 16 && width() > limit {
		size--
	}
	if width() > limit {
		for len(s) > 3 && width() > limit-18 {
			s = s[:len(s)-1]
		}
		s += "..."
	}
	left := float64(x - width()/2)
	if leading {
		left = float64(x)
	}
	a := font()
	for _, r := range s {
		k := glyph(r)
		scale := 64 / float64(size)
		for j := 0; j*64 < 80*size; j++ {
			for i := 0; i*64 < 80*size; i++ {
				f := 0
				for _, dy := range [2]float64{.25, .75} {
					for _, dx := range [2]float64{.25, .75} {
						f += int(a.GrayAt(k%16*80+int((float64(i)+dx)*scale), k/16*80+int((float64(j)+dy)*scale)).Y)
					}
				}
				if f > 0 {
					c.blend(int(left+.5)+i-5*size/64, y+j-37*size/64, col(n), float64(f)/1020)
				}
			}
		}
		left += float64(widths[k]) / scale
	}
}
