package glass

import (
	"bytes"
	"crypto/sha256"
	"image"
	"math"
	"testing"
	"time"
)

func TestFoundationLayouts(t *testing.T) {
	var v View
	for _, portrait := range []bool{false, true} {
		for _, s := range []Sheet{Components, Symbols, Fields, Accessible, Dialog} {
			v.Showcase(s, portrait)
			if v.Rect.Dx()*v.Rect.Dy() != W*H || (v.Rect.Dx() == H) != portrait {
				t.Fatal(v.Rect)
			}
			g := layoutSheet(v.Rect, s)
			for i := range g.cols * g.rows {
				if !g.cell(i).In(v.Rect) {
					t.Fatal(s, i)
				}
			}
			for i, a := range v.targets {
				if a.Dx() < 60 || a.Dy() < 60 || !a.In(v.Rect) || v.Tap(a.Min.X, a.Min.Y) != a.action {
					t.Fatal(s, a)
				}
				for _, b := range v.targets[:i] {
					if b.Overlaps(a.Rectangle) {
						t.Fatal(a, b)
					}
				}
			}
			if s == Dialog && (len(v.targets) != 2 || v.Tap(100, 100) != "") {
				t.Fatal("modal leak")
			}
			if s == Components || s == Accessible {
				if len(v.targets) != 14 {
					t.Fatal(v.targets)
				}
				r := g.cell(1)
				if v.Tap(r.Min.X+50, r.Min.Y+260) != "" {
					t.Fatal("disabled target")
				}
			}
		}
	}
}
func TestFoundationReuse(t *testing.T) {
	var v View
	first := sha256.Sum256(v.Showcase(Components, false).Pix)
	pixels := &v.Pix[0]
	for _, s := range []Sheet{Components, Accessible, Symbols, Fields} {
		v.Showcase(s, s == Symbols)
		if (first == sha256.Sum256(v.Pix)) != (s == Components) {
			t.Fatal("stale", s)
		}
	}
	v.Draw(adminModel(), time.Time{})
	if first != sha256.Sum256(v.Showcase(Components, false).Pix) || pixels != &v.Pix[0] {
		t.Fatal("reuse")
	}
	layers.Lock()
	defer layers.Unlock()
	if cap(layers.base.Pix)+cap(layers.composed.Pix) > 8192000 {
		t.Fatal("cap")
	}
	for _, id := range []fieldID{daylight, night, daylight} {
		layers.load(layerKey{field: id, portrait: true})
		if layers.key.field != id || !layers.key.portrait {
			t.Fatal(layers.key)
		}
	}
}

func TestSymbolInventory(t *testing.T) {
	ids := map[string]bool{}
	hashes := map[[32]byte]bool{}
	for _, s := range symbols {
		c := canvas{image.NewRGBA(rect(0, 0, 96, 96))}
		c.symbolAt(s, 48, 48, 74)
		sum := sha256.Sum256(c.Pix)
		if hashes[sum] || ids[s.id] || s.label == "" {
			t.Fatal(s)
		}
		hashes[sum], ids[s.id] = true, true
	}
	for _, a := range applications {
		if !ids[a.id] {
			t.Fatal(a.id)
		}
	}
	for _, a := range registry {
		if !ids[a.id] {
			t.Fatal(a.id)
		}
	}
	for _, p := range providers {
		if !ids[p] {
			t.Fatal(p)
		}
	}
}
func TestFoundationAccess(t *testing.T) {
	for _, p := range []quality{balanced, high, performance} {
		if p.transition(false, false, false) != 0 || p.transition(true, true, false) != 0 || p.transition(true, false, true) != 0 {
			t.Fatal("motion gate")
		}
	}
	if balanced.transition(true, false, false) <= 0 || performance.transition(true, false, false) != 0 {
		t.Fatal("profiles")
	}
	var v View
	v.resize(W, H)
	for _, s := range []uiState{pending, disabled, unavailable} {
		v.actionButton(control{rect(50, 50, 160, 60), "Test", "unexpected", s})
	}
	if len(v.targets) > 0 {
		t.Fatal("inactive")
	}
	// Measure the rasterized fills behind the main label pairs.
	lum := func(a rgb) float64 {
		linear := func(q float64) float64 {
			q /= 255
			if q <= .04045 {
				return q / 12.92
			}
			return math.Pow((q+.055)/1.055, 2.4)
		}
		return .2126*linear(a.r) + .7152*linear(a.g) + .0722*linear(a.b)
	}
	for _, portrait := range []bool{false, true} {
		if portrait {
			v.resize(H, W)
		}
		for _, solid := range []bool{false, true} {
			v.fieldFill(v.Rect, dawn, 0)
			v.sheetBase(Components, solid)
			g := layoutSheet(v.Rect, Components)
			// Sample text interiors only. Outside them the opaque fallback has
			// a dark outline which deliberately contrasts with its light fill.
			for _, r := range []image.Rectangle{g.cell(0).Inset(20), materialRow(g.cell(2), 0).Inset(12), materialRow(g.cell(2), 1).Inset(12), materialRow(g.cell(2), 2).Inset(12)} {
				for y := r.Min.Y; y < r.Max.Y; y += 4 {
					for x := r.Min.X; x < r.Max.X; x += 4 {
						if (lum(v.at(x, y))+.05)/(lum(col(secondary))+.05) < 4.5 {
							t.Fatal("contrast", x, y)
						}
					}
				}
			}
		}
	}
	for _, pair := range [][2]int{{white, violet}, {white, accent}, {mutedInk, 0xdce0eb}, {green, frost}, {red, frost}, {amber, frost}} {
		a, b := lum(col(pair[0])), lum(col(pair[1]))
		if (max(a, b)+.05)/(min(a, b)+.05) < 4.5 {
			t.Fatal(pair)
		}
	}
}

func BenchmarkFoundation(b *testing.B) {
	for _, p := range []bool{false, true} {
		name := "Landscape"
		if p {
			name = "Portrait"
		}
		var v View
		for _, s := range []Sheet{Components, Symbols, Fields, Accessible, Dialog} {
			b.Run(name+[]string{"Components", "Symbols", "Fields", "Accessible", "Dialog"}[s], func(b *testing.B) {
				v.Showcase(s, p)
				b.ReportAllocs()
				for b.Loop() {
					v.Showcase(s, p)
				}
			})
		}
	}
}

func TestOpaqueCoverage(t *testing.T) {
	a := canvas{image.NewRGBA(rect(0, 0, 128, 96))}
	b := canvas{image.NewRGBA(a.Rect)}
	a.fieldFill(a.Rect, dawn, 0)
	copy(b.Pix, a.Pix)
	a.solidPanel(rect(10, 8, 101, 74), 32, frost)
	b.box(10, 8, 101, 74, 32, frost, 1, false)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("opaque coverage")
	}
}

// Each run starts in a fresh process with an empty layer cache.
func BenchmarkColdSheet(b *testing.B) {
	var v View
	b.ReportAllocs()
	for b.Loop() {
		v.Showcase(Components, false)
	}
}
