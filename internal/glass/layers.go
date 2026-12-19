package glass

import (
	"image"
	"math"
	"sync"
)

// Each recipe fixes the clip, scale, spacing, radii and panel effects.
// The foundation supplies a public field and a surface treatment.
type recipe uint8

const (
	plain recipe = iota
	chrome
	homeShell
	launcherShell
	grid
	showcase
	weatherShell
	forecastShell
	musicShell
	timeShell
	clockShell
	centerShell
	directoryShell
	sessionShell
	everydayShell
	smartShell
	cameraShell
	cameraDetailShell
	litterShell
	litterCollectionShell
	settingsShell
	guidanceShell
	recordShell
)

type layerKey struct {
	layout                            recipe
	field                             fieldID
	sheet                             Sheet
	opaque                            bool
	cards                             int
	portrait                          bool
	theme, material, source, audience uint64
}

// One pinned base plus one replaceable dependent (the only eviction
// candidate). No references escape the lock. Neither contains user data.
type layerCache struct {
	sync.Mutex
	base, composed *image.RGBA
	key            layerKey
}

var layers layerCache

func (v *View) resize(w, h int) {
	if v.RGBA == nil {
		v.RGBA = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if v.Rect.Dx() != w {
		v.Rect = image.Rect(0, 0, w, h)
		v.Stride = w * 4
		v.previous = Model{}
	}
}

func (c canvas) background(layout recipe, n int) {
	layers.Lock()
	defer layers.Unlock()
	src := layers.load(layerKey{layout: layout, cards: n, portrait: c.Rect.Dx() == H})
	copy(c.Pix, src.Pix)
}

// load requires the lock through the last read, including orb sampling.
func (l *layerCache) load(k layerKey) *image.RGBA {
	if pilotBuild {
		defer measureDraw("Background")()
		// A cancelled shader may have filled only part of either surface.
		defer func() {
			if interrupted() {
				l.base = nil
				l.composed = nil
				l.key = layerKey{}
			}
		}()
	}
	if l.base == nil || k.field != l.key.field || k.source != l.key.source || k.theme != l.key.theme || k.audience != l.key.audience {
		if l.base == nil {
			l.base = image.NewRGBA(image.Rect(0, 0, W, H))
		}
		l.base.Rect = image.Rect(0, 0, W, H)
		l.base.Stride = W * 4
		if k.field == 0 {
			paintWallpaper(canvas{l.base})
		} else {
			canvas{l.base}.fieldFill(l.base.Rect, k.field, 0)
		}
		l.key = layerKey{field: k.field, source: k.source, theme: k.theme, audience: k.audience}
	}
	if l.composed == nil && (k.layout != plain || k.portrait) {
		l.composed = image.NewRGBA(l.base.Rect)
	}
	if k.portrait != l.key.portrait {
		// Evict the composition first and transpose into its storage.
		a, b := l.base, l.composed
		w, h := a.Rect.Dx(), a.Rect.Dy()
		b.Rect = image.Rect(0, 0, h, w)
		b.Stride = h * 4
		for y := range h {
			for x := range w {
				b.SetRGBA(y, x, a.RGBAAt(x, y))
			}
		}
		l.base, l.composed = b, a
		l.key = layerKey{field: k.field, portrait: k.portrait, source: k.source, theme: k.theme, audience: k.audience}
	}
	if k.layout == plain {
		return l.base
	}
	if k != l.key {
		c := canvas{l.composed}
		c.Rect, c.Stride = l.base.Rect, l.base.Stride
		copy(c.Pix, l.base.Pix)
		switch k.layout {
		case settingsShell:
			c.settingsBase(k.portrait)
		case guidanceShell:
			c.guidanceBase(k.portrait, k.cards%2 == 1, k.cards >= 2)
		case litterShell, litterCollectionShell:
			c.litterBase(k.portrait, k.layout == litterShell)
		case cameraShell, cameraDetailShell:
			c.cameraBase(k.portrait, k.layout == cameraDetailShell)
		case smartShell:
			c.smartBase(k.portrait)
		case everydayShell:
			w, h := c.Rect.Dx(), c.Rect.Dy()
			inset := (h - H) / 5
			c.veil(rect(52, 136+inset, w-104, h-248-3*inset), 44)
		case directoryShell:
			c.directoryBase(k.cards)
		case sessionShell:
			w, h := c.Rect.Dx(), c.Rect.Dy()
			span := min(w-68, 940)
			c.veil(rect((w-span)/2, h/2-321, span, 642), 50)
		case centerShell:
			c.centerBase(k.cards)
		case timeShell, clockShell:
			c.timeBase(k.layout, k.cards)
		case chrome:
			paintChrome(c)
		case homeShell, launcherShell:
			c.primaryBase(k)
		case weatherShell, forecastShell:
			c.weatherBase(k.field, k.layout == forecastShell)
		case recordShell:
			w, h := c.Rect.Dx(), c.Rect.Dy()
			for y := range h {
				t := float64(y) / float64(h)
				for x := range w {
					u := float64(x) / float64(w)
					c.put(x, y, col(0xd5e5fa).mix(col(0xb0bcfa), .25+.7*u).mix(col(0xf5c5e8), .83*glow((u-.84)*2, (t-.8)*2)).mix(col(0xf3f5fc), .52*glow((u-.26)*3, t*2)))
				}
			}
			if !k.portrait {
				c.panel(24, 100, 225, 568, 32)
			}
		case musicShell:
			c.veil(rect(40, 132, c.Rect.Dx()-80, c.Rect.Dy()-172), 48)
		case showcase:
			c.sheetBase(k.sheet, k.opaque)
		case grid:
			c.paintGrid(k.cards)
		}
		l.key = k
	}
	return l.composed
}

func gridSize(w int) (cols, dx, dy int) {
	cols, dy = 3, 161
	if w == H {
		cols, dy = 2, 192
	}
	return cols, (w - 54) / cols, dy
}

// Evaluate the panel shader once per local pixel across the grid. Descending
// local y then x preserves row-major painting at overlapping shadows. At a
// shared pixel the upper panel has larger local y, the left one larger x.
// The fixed 34px inset keeps the full 32px effect inside the opaque canvas.
func (c canvas) paintGrid(n int) {
	if n == 0 {
		return
	}
	cols, dx, dy := gridSize(c.Rect.Dx())
	var origins [9]int
	for i := range n {
		origins[i] = c.PixOffset(34+i%cols*dx, 154+i/cols*dy)
	}
	w, h := float64(dx-16), float64(dy-16)
	for j := dy + 15; j >= -32; j-- {
		if pilotBuild && j&7 == 0 && interrupted() {
			return
		}
		v := float64(j) + .5
		for i := dx + 15; i >= -32; i-- {
			u := float64(i) + .5
			x, y := math.Abs(u-w/2)-w/2+34, math.Abs(v-h/2)-h/2+34
			d := math.Sqrt(sq(max(x, 0))+sq(max(y, 0))) + min(max(x, y), 0) - 34
			var tint, shine, coverage float64
			if d > 1 {
				coverage = .13 * glow(d/17, 0) * clip(v/h+.1)
			} else {
				tint = .42 + .12*sq(1-v/h) + .13*glow(d/12, 0)
				shine = (.75*glow(d/1.8, 0) + .24*glow(d/7, 0)) * (.35 + .65*math.Abs(u/w+v/h-1))
				coverage = .5 - d
			}
			for _, origin := range origins[:n] {
				at := origin + j*c.Stride + i*4
				p := c.Pix[at : at+3]
				base := rgb{float64(p[0]), float64(p[1]), float64(p[2])}
				a := col(0x4d4aa3)
				if d <= 1 {
					a = base.mix(col(0xf3f5fc), tint).mix(col(white), shine)
				}
				a = base.mix(a, coverage)
				p[0], p[1], p[2] = uint8(a.r+.5), uint8(a.g+.5), uint8(a.b+.5)
			}
		}
	}
}
