package glass

import (
	"image"
	"math"
	"time"
)

// Foundation primitives share the existing canvas, atlas and cache. Only
// public built-in fields can be selected. Zero retains the legacy wallpaper.
const (
	lavender      = 0xc4c9f5
	ice           = 0xd5e5fa
	rose          = 0xf5c5e8
	frost         = 0xf3f5fc
	accent        = 0x5335ce
	mutedInk      = 0x525b77
	inset         = 20
	margin        = 40
	gap           = 20
	cardRadius    = 32
	controlRadius = 24
	targetSize    = 60
)

type fieldID uint8

const (
	dawn fieldID = iota + 1
	daylight
	dusk
	sky
	clouds
	rain
	snow
	storm
	night
	musicField
	intercomField
	clockField
	smartField
	settingsField
	cameraField
	neutralField
	litterField
)

var fields = [...]struct {
	name               string
	left, right, bloom int
}{
	dawn:          {"Morning", 0xb3b9fa, 0xc3e0ff, 0xffcee9},
	daylight:      {"Daylight", lavender, ice, rose},
	dusk:          {"Evening", 0xa7a7eb, 0xd8d2fa, 0xffbfda},
	sky:           {"Clear", 0x8dc3fa, 0xe1f3ff, 0xffe7af},
	clouds:        {"Cloudy", 0xa2bad8, 0xe2edff, 0xf2eefb},
	rain:          {"Rain", 0x889dcf, 0xaccde4, 0xd0e6ff},
	snow:          {"Snow", 0xadcaf4, 0xf3faff, 0xe6defd},
	storm:         {"Storm", 0x868bbf, 0xb8c2de, 0xe6dafa},
	night:         {"Night", 0x8886c6, 0xadb9ef, 0xd5bff4},
	musicField:    {"Music", 0xc6a9f6, 0xf1c3ed, 0xffbad2},
	intercomField: {"Intercom", 0x86c9d8, 0xc9f2f5, 0xa5ebe1},
	clockField:    {"Clock", 0xf7b398, 0xffe6bf, 0xffcfad},
	smartField:    {"Smart home", 0xc3c5ed, 0xe1edda, 0xd0dfdf},
	settingsField: {"Settings", 0xadbed8, 0xd9e8fc, 0xe8e8f3},
	cameraField:   {"Cameras", 0x9ea5dd, 0xb7c5ee, 0xdcd1f1},
	litterField:   {"Litter-Robot", 0xa4afe8, 0xc3cff6, 0xe5d9fb},
	neutralField:  {"Fallback", 0xc2c9db, 0xe6edf9, 0xe5e2f5},
}

func (c canvas) fieldFill(r image.Rectangle, id fieldID, radius int) {
	if pilotBuild {
		defer measureDraw("Gradient")()
	}
	if id == 0 || int(id) >= len(fields) {
		id = neutralField
	}
	s := fields[id]
	if pilotBuild && radius == 0 && r == image.Rect(0, 0, W, H) {
		c.pilotField(id)
		return
	}
	w, h := r.Dx(), r.Dy()
	for j := range h {
		v := float64(j) / float64(h)
		for i := range w {
			u := float64(i) / float64(w)
			a := col(s.left).mix(col(s.right), u*.68+v*.32)
			a = a.mix(col(s.bloom), .78*glow((u-.36)*3, (v-.34)*2.8)+.74*glow((u-.89)*3, (v-.92)*3))
			a = a.mix(col(white), .29*glow((u-.08)*3, (v-.85)*3))
			x, y := i+r.Min.X, j+r.Min.Y
			if radius == 0 {
				c.put(x, y, a)
				continue
			}
			d := edge(i, j, w, h, radius)
			if d < .5 {
				c.blend(x, y, a.mix(col(white), .66*clip(d+1.5)), .5-d)
			}
		}
	}
}

type material uint8

const (
	glassBase material = iota
	raised
	tinted
	overlay
	opaque
)

var surfaces = [...]struct {
	fill  int
	alpha float64
}{
	{frost, .40}, {white, .60}, {0xd3c7ff, .69}, {frost, .86}, {frost, 1},
}

func rect(x, y, w, h int) image.Rectangle { return image.Rect(x, y, x+w, y+h) }
func (c canvas) surface(r image.Rectangle, radius int, m material) {
	s := surfaces[m]
	if m == opaque {
		c.solidPanel(r, radius, mutedInk)
		c.solidPanel(r.Inset(2), radius-2, s.fill)
		return
	}
	c.box(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), radius, s.fill, s.alpha, true)
}
func edge(i, j, w, h, r int) float64 {
	x := math.Abs(float64(i)+.5-float64(w)/2) - float64(w)/2 + float64(r)
	y := math.Abs(float64(j)+.5-float64(h)/2) - float64(h)/2 + float64(r)
	return math.Sqrt(sq(max(x, 0))+sq(max(y, 0))) + min(max(x, y), 0) - float64(r)
}

// Small controls and icon wells use a directional tint, hairline rim and
// local shadow. No blur buffer or retained component bitmaps.
func (c canvas) well(r image.Rectangle, radius, top, bottom int) {
	w, h := r.Dx(), r.Dy()
	for j := -2; j < h+10; j++ {
		for i := -6; i < w+6; i++ {
			d := edge(i, j, w, h, radius)
			x, y := r.Min.X+i, r.Min.Y+j
			if d > .5 {
				if d < 10 {
					c.blend(x, y, col(0x43308e), .085*sq(1-d/10)*clip(float64(j)/float64(h)))
				}
				continue
			}
			t := .68*float64(j)/float64(h) + .32*float64(i)/float64(w)
			a := col(top).mix(col(bottom), t).mix(col(white), .14*sq(1-t))
			c.blend(x, y, a.mix(col(white), clip(d+1.6)*(.78-.5*t)), .5-d)
		}
	}
}

type textRole uint8

const (
	displayRole textRole = iota
	titleRole
	sectionRole
	bodyRole
	valueRole
	captionRole
	unitRole
)

var styles = [...]struct {
	size int
	bold bool
}{
	{52, true}, {32, true}, {24, true}, {20, false}, {28, true}, {17, false}, {18, true},
}

func (c canvas) label(r image.Rectangle, role textRole, color int, s string) {
	f := styles[role]
	c.text(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2, f.size, color, r.Dx(), f.bold, s)
}
func (c canvas) heading(x, y int, role textRole, color int, s string) {
	f := styles[role]
	w := 0
	for _, ch := range s {
		if ch < 32 || ch > 126 {
			ch = '?'
		}
		i := int(ch) - 32
		if f.bold {
			i += 96
		}
		w += int(widths[i])
	}
	w = w * f.size / 64
	c.text(x+w/2, y, f.size, color, w, f.bold, s)
}

// Motion profiles only bound decorative work within existing admission
// and cadence. A zero duration requires the final state immediately.
type quality uint8

const (
	balanced quality = iota
	high
	performance
)

func (q quality) transition(visible, reduced, interrupted bool) time.Duration {
	if !visible || reduced || interrupted || q == performance {
		return 0
	}
	if q == high {
		return 200 * time.Millisecond
	}
	return 140 * time.Millisecond
}

type uiState uint8

const (
	normal uiState = iota
	selected
	pressed
	focused
	disabled
	unavailable
	pending
)

type control struct {
	bounds        image.Rectangle
	title, action string
	state         uiState
}

func (v *View) register(b control) {
	r := b.bounds
	if b.state >= disabled || b.action == "" || r.Dx() < targetSize || r.Dy() < targetSize || !r.In(v.Rect) {
		return
	}
	v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), b.action)
}
func (v *View) actionButton(b control) {
	r := b.bounds
	top, bottom, fg := white, 0xdfe4fa, ink
	switch b.state {
	case selected:
		top, bottom, fg = violet, accent, white
	case pressed:
		top, bottom, fg = 0x4529a4, 0x34227b, white
	case focused:
		v.box(r.Min.X-4, r.Min.Y-4, r.Dx()+8, r.Dy()+8, controlRadius+4, accent, 1, false)
	case unavailable, disabled, pending:
		top, bottom, fg = 0xe6e8f4, 0xdce0eb, mutedInk
	}
	v.well(r, controlRadius, top, bottom)
	v.label(r.Inset(8), unitRole, fg, b.title)
	v.register(b)
}
func (v *View) switchRow(b control, on bool) {
	r := b.bounds
	x, y := r.Max.X-78, r.Min.Y+r.Dy()/2
	n, dx, word := mutedInk, 20, "Off"
	if on {
		n, dx, word = violet, 56, "On"
	}
	v.heading(r.Min.X, y, bodyRole, ink, b.title)
	v.label(rect(x-62, y-20, 58, 40), unitRole, ink, word)
	v.box(x, y-20, 76, 40, 20, n, 1, false)
	v.box(x+dx-16, y-16, 32, 32, 16, white, 1, false)
	v.register(b)
}
func (v *View) track(b control, value int) {
	r := b.bounds
	x, y, w := r.Min.X+14, r.Min.Y+r.Dy()/2, r.Dx()-28
	n := w * min(100, max(0, value)) / 100
	v.progressBar(rect(x, y-5, w, 10), value)

	v.box(x+n-16, y-16, 32, 32, 16, accent, 1, false)
	v.well(rect(x+n-13, y-13, 26, 26), 13, white, frost)
	v.register(b)
}

func (v *View) segment(r image.Rectangle, items []control) {
	v.box(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), 26, white, .64, false)
	for i, b := range items {
		q := gridLayout{r.Inset(6), len(items), 1, 0}.cell(i)
		fg := ink
		if b.state == selected {
			v.well(q, 20, violet, accent)
			fg = white
			v.box(q.Min.X+q.Dx()/2-9, q.Max.Y-10, 18, 3, 1, white, 1, false)
		}
		v.label(q.Inset(4), unitRole, fg, b.title)
		b.bounds = q
		v.register(b)
	}
}
func (v *View) notice(r image.Rectangle, title, mark string, tone int, solid bool) {
	x, y := r.Min.X, r.Min.Y
	opacity := .65
	if solid {
		opacity = 1
	}
	v.box(x, y, r.Dx(), r.Dy(), 18, white, opacity, false)
	v.chip(rect(x+10, y+7, 42, 34), tone, mark)
	v.heading(x+66, y+24, bodyRole, tone, title)
}
func (v *View) dialog(title, detail string, cancel, confirm control) {
	v.targets = v.targets[:0]
	// Full-canvas opaque RGBA. Blend a 32% ink scrim in place.
	for i := 0; i < len(v.Pix); i += 4 {
		p := v.Pix[i : i+3]
		p[0] = byte((int(p[0])*68 + (ink>>16)*32 + 50) / 100)
		p[1] = byte((int(p[1])*68 + ((ink>>8)&255)*32 + 50) / 100)
		p[2] = byte((int(p[2])*68 + (ink&255)*32 + 50) / 100)
	}
	x, y := v.Rect.Dx()/2, v.Rect.Dy()/2
	v.surface(rect(x-255, y-142, 510, 284), 36, opaque)
	v.ring(x, y-89, 22, 3, accent)
	v.label(rect(x-20, y-110, 40, 42), sectionRole, accent, "!")
	v.label(rect(x-226, y-56, 452, 46), titleRole, ink, title)
	v.label(rect(x-226, y, 452, 38), bodyRole, secondary, detail)
	cancel.bounds = rect(x-220, y+56, 208, 62)
	v.actionButton(cancel)
	confirm.bounds = rect(x+12, y+56, 208, 62)
	v.actionButton(confirm)
}

func (c canvas) progressBar(r image.Rectangle, value int) {
	w, h := r.Dx(), r.Dy()
	n := w * min(100, max(0, value)) / 100
	c.box(r.Min.X, r.Min.Y, w, h, h/2, 0xb5bddc, 1, false)
	if n > 0 {
		c.box(r.Min.X, r.Min.Y, n, h, min(h, n)/2, violet, 1, false)
	}
}

// Most pixels of an opaque fallback need neither coverage nor blending.
// Keep the same subpixel coverage as box at each rounded corner.
func (c canvas) solidPanel(r image.Rectangle, radius, n int) {
	if !r.In(c.Rect) || radius <= 0 || min(r.Dx(), r.Dy()) < 2*radius {
		c.box(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), max(0, radius), n, 1, false)
		return
	}
	for y := range r.Dy() {
		pad := 0
		if y < radius || y >= r.Dy()-radius {
			pad = radius
			for x := range radius {
				d := edge(x, y, r.Dx(), r.Dy(), radius)
				c.blend(r.Min.X+x, r.Min.Y+y, col(n), .5-d)
				c.blend(r.Max.X-1-x, r.Min.Y+y, col(n), .5-d)
			}
		}
		i := c.PixOffset(r.Min.X+pad, r.Min.Y+y)
		row := c.Pix[i : i+4*(r.Dx()-2*pad)]
		for len(row) >= 4 {
			row[0], row[1], row[2], row[3] = byte(n>>16), byte(n>>8), byte(n), 255
			row = row[4:]
		}
	}
}

// Chips are read-only. Selectable options use segment and full hit bounds.
func (c canvas) chip(r image.Rectangle, tone int, mark string) {
	c.box(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), r.Dy()/2, tone, 1, false)
	c.label(r, unitRole, white, mark)
}
