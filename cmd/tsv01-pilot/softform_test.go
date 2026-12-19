//go:build linux && payload && eve_native && tsv01_pilot && !eve_glass_primary

package main

import (
	"image"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
)

func TestSoftformLayers(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		now := time.Date(2026, 12, 19, 14, 35, 0, 0, time.UTC)
		m := glass.Model{Portrait: portrait, Day: &glass.Daily{ClockValid: true}}
		m.Prefs.Native = true
		paint := func(at time.Time) *glass.View { return glass.PilotDrawLayered(m, at, nil, new(atomic.Bool), nil) }
		home := paint(now)
		next := paint(now.Add(time.Minute))
		a, b := home.Viewport().Overlays, next.Viewport().Overlays
		changed := 0
		for i := range a {
			if a[i].ViewportTile != b[i].ViewportTile {
				changed++
			}
		}
		if changed != 1 || len(home.Pix) != 0 || home.SoftAtlas == nil {
			t.Fatalf("Home localized update changed %d layers", changed)
		}
		m.Reduced = true
		if m.PilotOrbVisible(now) || paint(now).SoftOrbBounds.Empty() {
			t.Fatal("reduced motion should keep the prepared Orb only")
		}
		m.Reduced = false
		m.Page = "Apps"
		v := paint(now)
		if a[0].ViewportTile != v.Viewport().Overlays[0].ViewportTile {
			t.Fatal("Apps repainted the shared Home header")
		}
		src := v.Viewport()
		if src.MaxOffset == 0 || len(v.Pix) > 0 {
			t.Fatal("expected tiled Apps")
		}
		view := nativeViewport{source: src}
		for i := 0; i < min(src.Bands, 5); i++ {
			view.slots[i] = viewportBand{tile: glass.PilotViewportBand(src, i), index: i, key: src.BandKey(i)}
		}
		sink := new(nativeSink)
		s := submission{Sink: sink}
		for _, y := range []int{0, 24, 81} {
			view.move(y, time.Time{})
			_, _, err := s.composeViewport(&view, v.Rect.Dx(), v.Rect.Dy(), v.Rect.Size(), nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if y == 0 {
				sink.uploaded = 0
			}
			view.displayed = y
		}
		if sink.uploaded != 0 {
			t.Fatalf("warm scroll uploaded %d bytes", sink.uploaded)
		}
		id, _ := view.hit(src.Bounds.Min.Add(image.Pt(60, 15)))
		m.Apply(id)
		if m.Page != "media" {
			t.Fatalf("partial tile selected %q", id)
		}
		m.Page = "Apps"
		m.Apply("soft/filter/3")
		if m.AppCategory != 3 || paint(now).Viewport().Bands == 0 {
			t.Fatal("Media filter")
		}
		m.Page = ""
		m.Apply("soft/open/calendar-view")
		if m.Page != "calendar-view" {
			t.Fatal("Home direct route")
		}
	}
}
