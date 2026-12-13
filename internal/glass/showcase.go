package glass

import (
	"image"
	"time"
)

// Sheet selects a synthetic review fixture. No fixture is a launcher route.
type Sheet uint8

const (
	Components Sheet = iota
	Symbols
	Fields
	Accessible
	Dialog
)

type gridLayout struct {
	bounds            image.Rectangle
	cols, rows, space int
}

func (g gridLayout) cell(i int) image.Rectangle {
	w := (g.bounds.Dx() + g.space) / g.cols
	h := (g.bounds.Dy() + g.space) / g.rows
	return rect(g.bounds.Min.X+i%g.cols*w, g.bounds.Min.Y+i/g.cols*h, w-g.space, h-g.space)
}
func layoutSheet(r image.Rectangle, s Sheet) gridLayout {
	g := gridLayout{image.Rect(margin, 108, r.Dx()-margin, r.Dy()-margin), 3, 2, gap}
	portrait := r.Dx() < r.Dy()
	if portrait {
		g.cols, g.rows = 2, 3
	}
	switch s {
	case Symbols:
		g.cols, g.rows = 7, 4
		if portrait {
			g.cols, g.rows = 4, 7
		}
	case Fields:
		g.cols, g.rows = 4, 4
		if portrait {
			g.cols, g.rows = 2, 8
		}
	}
	return g
}

func (c canvas) sheetBase(s Sheet, solid bool) {
	g := layoutSheet(c.Rect, s)
	for i := range g.cols * g.rows {
		r := g.cell(i)
		m := glassBase
		if solid {
			m = opaque
		}
		switch s {
		case Fields:
			c.fieldFill(r, fieldID(i+1), controlRadius)
			c.surface(rect(r.Min.X+12, r.Max.Y-54, r.Dx()-24, 42), 18, overlay)
		case Symbols:
			c.surface(r, controlRadius, m)
			c.symbolAt(symbols[i], r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-16, 74)
		default:
			c.surface(r, cardRadius, m)
			if i == 2 {
				for j, t := range []material{glassBase, raised, tinted} {
					if solid {
						t = opaque
					}
					c.surface(materialRow(r, j), 18, t)
				}
			}
		}
	}
}

func materialRow(r image.Rectangle, i int) image.Rectangle {
	return rect(r.Min.X+inset, r.Min.Y+64+(r.Dy()-306)/2+i*78, r.Dx()-2*inset, 64)
}

// Showcase reuses the caller's mutable target just like Draw. The test
// action names have no Model dispatch and cannot enable real applications.
func (v *View) Showcase(s Sheet, portrait bool) *View {
	if s > Dialog {
		s = Components
	}
	w, h := W, H
	if portrait {
		w, h = H, W
	}
	v.resize(w, h)
	v.previous, v.lastDraw = Model{}, time.Time{}
	v.targets = v.targets[:0]
	solid := s == Accessible
	k := layerKey{layout: showcase, field: dawn, sheet: s, opaque: solid, portrait: portrait}
	layers.Lock()
	copy(v.Pix, layers.load(k).Pix)
	layers.Unlock()
	titles := [...]string{"Components", "Icon library", "Color fields", "Accessibility", "Dialog"}
	v.masthead(titles[s], portrait)
	g := layoutSheet(v.Rect, s)
	switch s {
	case Symbols:
		for i, item := range symbols {
			r := g.cell(i)
			v.label(rect(r.Min.X+5, r.Max.Y-49, r.Dx()-10, 36), unitRole, ink, item.label)
		}
	case Fields:
		for i, item := range fields[1:] {
			r := g.cell(i)

			v.label(rect(r.Min.X+12, r.Max.Y-54, r.Dx()-24, 42), unitRole, ink, item.name)
		}
	default:
		v.specimens(g, solid)
		if s == Dialog {
			v.dialog("Discard changes?", "Your saved settings will stay the same.", control{title: "Cancel", action: "sample.cancel", state: focused}, control{title: "Discard", action: "sample.discard"})
		}
	}
	return v
}
func (v *View) masthead(title string, portrait bool) {
	v.ring(66, 54, 23, 3, accent)
	v.ring(69, 52, 17, 2, accent)
	v.heading(104, 54, titleRole, ink, "EVE")
	v.box(194, 30, 2, 48, 1, secondary, .5, false)
	v.heading(216, 42, sectionRole, ink, title)
	v.heading(216, 72, captionRole, secondary, "P3   /   Synthetic preview")
	swatches := [...]struct {
		name  string
		color int
	}{{"Lavender", lavender}, {"Ice blue", ice}, {"Soft rose", rose}, {"Violet", violet}, {"Glass", frost}, {"Ink", ink}}
	step := 98
	if portrait {
		step = 48
	}
	for i, s := range swatches {
		x := v.Rect.Dx() - margin - (6-i)*step + step/2
		y := 40
		if portrait {
			y = 54
		}
		v.well(rect(x-(step-12)/2, y-18, step-12, 36), 13, s.color, s.color)
		if !portrait {
			v.label(rect(x-step/2, 66, step, 26), captionRole, ink, s.name)
		}
	}
}

func (v *View) specimens(g gridLayout, solid bool) {
	for i, t := range []string{"Typography", "Buttons", "Glass cards", "Controls", "Navigation", "Status & activity"} {
		r := g.cell(i)
		x, y, w := r.Min.X+inset, r.Min.Y, r.Dx()-2*inset
		v.heading(x, y+32, sectionRole, ink, t)
		// Center the control group in the taller portrait row.
		y += (r.Dy() - 306) / 2
		switch i {
		case 0:
			v.heading(x, y+94, displayRole, ink, "Aa")
			v.heading(x+96, y+87, valueRole, ink, "DejaVu Sans")
			v.heading(x+96, y+116, captionRole, secondary, "Regular  /  Bold")
			for j, a := range []struct {
				role         textRole
				text, detail string
			}{{titleRole, "Title", "32  Bold"}, {bodyRole, "Body text", "20  Regular"}, {captionRole, "Caption", "17  Regular"}} {
				cy := y + 166 + j*52
				v.box(x, cy-26, w, 1, 0, secondary, .22, false)
				v.heading(x, cy, a.role, ink, a.text)
				v.label(rect(x+w-110, cy-18, 110, 36), captionRole, secondary, a.detail)
			}
		case 1:
			for j, b := range []control{
				{title: "Primary", action: "sample.primary", state: selected}, {title: "Secondary", action: "sample.secondary"},
				{title: "Pressed", action: "sample.pressed", state: pressed}, {title: "Focused", action: "sample.focus", state: focused},
				{title: "Disabled", state: disabled}, {title: "Unavailable", state: unavailable}} {
				b.bounds = rect(x+j%2*(w+16)/2, y+66+j/2*78, (w-16)/2, 62)
				v.actionButton(b)
			}
		case 2:
			for j, name := range []string{"Standard", "Raised", "Accent"} {
				rr := materialRow(r, j)
				v.heading(x+16, rr.Min.Y+32, unitRole, ink, name)
				desc := []string{"Base surface", "Extra depth", "Context tint"}[j]
				if solid {
					desc = "Opaque"
				}
				v.label(rect(rr.Max.X-149, rr.Min.Y, 142, 64), captionRole, secondary, desc)
			}
		case 3:
			v.switchRow(control{rect(x, y+53, w, 60), "Reduce motion", "sample.motion", normal}, solid)
			v.switchRow(control{rect(x, y+115, w, 60), "High contrast", "sample.contrast", normal}, solid)
			v.heading(x, y+213, bodyRole, ink, "Volume")
			v.label(rect(x+w-60, y+192, 60, 42), unitRole, ink, "65%")
			v.track(control{rect(x, y+234, w, 60), "Volume", "sample.volume", normal}, 65)
		case 4:
			for j, id := range []int{0, 1, 12, 3} {
				sx := x + j*w/4
				v.symbolAt(symbols[id], sx+w/8, y+97, 56)
				v.register(control{rect(sx, y+60, w/4, 104), symbols[id].label, [...]string{"sample.home", "sample.cameras", "sample.clock", "sample.music"}[j], normal})
				v.label(rect(sx, y+133, w/4, 28), captionRole, ink, symbols[id].label)
			}
			v.box(x, y+175, w, 1, 0, secondary, .24, false)
			v.segment(rect(x, y+202, w, 72), []control{{title: "All", action: "sample.all"}, {title: "Unread", action: "sample.unread", state: selected}, {title: "Saved", action: "sample.saved"}})
		case 5:
			for j, item := range []struct {
				name, mark string
				tone       int
			}{{"Connected", "OK", green}, {"Pending", "...", amber}, {"Offline", "!", red}} {
				v.notice(rect(x, y+56+j*56, w, 48), item.name, item.mark, item.tone, solid)
			}
			v.heading(x, y+250, captionRole, ink, "Progress")
			v.label(rect(x+w-66, y+232, 66, 36), unitRole, ink, "72%")
			v.progressBar(rect(x, y+275, w, 10), 72)
		}
	}
}
