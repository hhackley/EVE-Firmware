//go:build linux && payload && eve_native && tsv01_pilot && !eve_glass_primary

package main

import (
	"image"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
)

func TestSoftformLayers(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		now := time.Date(2026, 12, 19, 14, 35, 0, 0, time.UTC)
		m := glass.Model{Portrait: portrait, Day: &glass.Daily{ClockValid: true}}
		m.Prefs.Native = true
		m.Viewer.Enabled = true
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
		rows, cols := 2, 4
		if portrait {
			rows, cols = 4, 2
		}
		if first, end := src.VisibleBands(0); first != 0 || end != rows || src.Bounds.Dy() != rows*src.BandHeight-16 {
			t.Fatalf("initial grid bounds %v show bands [%d,%d), want %d complete rows", src.Bounds, first, end, rows)
		}
		view := nativeViewport{source: src}
		for i := 0; i < min(src.Bands, 5); i++ {
			view.slots[i] = viewportBand{tile: glass.PilotViewportBand(src, i), index: i, key: src.BandKey(i)}
		}
		// The last complete row and the trailing edge of its last card are actionable.
		last := view.slots[rows-1].tile
		pt := src.Bounds.Max.Sub(image.Pt(24, (src.BandHeight-16)/2))
		if got, _ := last.Hit(pt, src.Bounds, 0); got != "cameras" {
			t.Fatalf("%d-column grid, final card at %v selected %q", cols, pt, got)
		}
		nav := v.Viewport().Overlays[1]
		if nav.Rect.Min.X < 20 || v.Rect.Max.Y-nav.Rect.Max.Y != 20 || nav.Rect.Min.Y < src.Bounds.Max.Y {
			t.Fatalf("navigation reaches the grid or display edge: %v", nav.Rect)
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

func TestSoftformConversationLayers(t *testing.T) {
	now := time.Date(2026, 12, 19, 14, 35, 0, 0, time.UTC)
	for _, portrait := range []bool{false, true} {
		m := glass.Model{Portrait: portrait, Day: &glass.Daily{ClockValid: true}, Known: true, Voice: true}
		m.Prefs.Native, m.Prefs.Enabled = true, true
		m.Apply("Conversation")
		paint := func() *glass.View { return glass.PilotDrawLayered(m, now, nil, new(atomic.Bool), nil) }
		idle := paint()
		viewport := nativeViewport{source: idle.Viewport()}
		center := idle.SoftOrbBounds.Min.Add(idle.SoftOrbBounds.Size().Div(2))
		talk, _ := viewport.hit(center)
		if talk != "Talk" || m.Apply(talk) != "Talk" {
			t.Fatal("idle Orb did not enter voice flow")
		}
		var previous *glass.View
		for _, phase := range []string{"Listening", "Thinking", "Speaking", "Follow-up listening", "Error"} {
			m.Phase = phase
			v := paint()
			if v.SoftAtlas == nil || v.SoftAtlas != idle.SoftAtlas || len(v.Pix) != 0 {
				t.Fatalf("%s did not reuse the GPU Orb", phase)
			}
			if previous != nil {
				changed := 0
				for i, layer := range v.Viewport().Overlays {
					if layer.ViewportTile != previous.Viewport().Overlays[i].ViewportTile {
						changed++
					}
				}
				if changed < 1 || changed > 2 {
					t.Fatalf("%s changed %d GPU layers", phase, changed)
				}
			}
			effect := "Stop"
			if phase == "Error" {
				effect = "Talk"
			}
			if copy := m; copy.Apply("Talk") != effect {
				t.Fatalf("%s did not preserve %s action", phase, effect)
			}
			previous = v
		}
		m.Reduced = true
		if m.PilotOrbVisible(now) || paint().SoftOrbBounds.Empty() {
			t.Fatal("reduced motion removed the static Orb or allowed animation")
		}
		m.Connect(true, true, true)
		viewport.source = paint().Viewport()
		if action, _ := viewport.hit(center); action != "" || m.Apply("Talk") != "" {
			t.Fatal("muted microphone allowed touch-to-talk")
		}
		m.Apply("Settings")
		m.Apply("Back")
		if m.Page != "Conversation" {
			t.Fatal("Settings Back did not return to Conversation")
		}
		m.Apply("soft/open/timers")
		if m.Page != "timers" {
			t.Fatal("Conversation shortcut did not open local timers")
		}
	}
}

func TestSoftformSettingsRestoredControls(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := glass.Model{Portrait: portrait, Admin: glass.Administration{Enabled: true}}
		m.Prefs = glass.Preferences{Native: true, Enabled: true, Speaker: true, Board: true, Timeout: "2m"}
		m.Apply("Settings")
		m.Apply("category/Display")
		m.Apply("pref/after")
		paint := func() *glass.View { return glass.PilotDrawLayered(m, time.Time{}, nil, new(atomic.Bool), nil) }
		for _, action := range []string{"Less", "More", "Cancel"} {
			v := nativeViewport{source: paint().Viewport()}
			x, y := 356, 228
			if portrait {
				x, y = 28, 272
			}
			points := map[string]image.Point{
				"Less": image.Pt(x+56, y+216), "More": image.Pt(x+126, y+216), "Cancel": image.Pt(x+96, y+270),
			}
			hit, _ := v.hit(points[action])
			if hit != action {
				t.Fatalf("portrait=%t wanted idle editor action %s, got %q", portrait, action, hit)
			}
			m.Apply(hit)
		}
		if m.UI.Editing.Key != "" || m.Prefs.Timeout != "2m" {
			t.Fatal("Cancel changed the configured timeout")
		}
		m.Apply("category/Device status")
		source := paint().Viewport()
		tile := glass.PilotViewportBand(source, 3)
		hit, _ := tile.Hit(tile.Rect.Min.Add(image.Pt(40, 30)), source.Bounds, 0)
		if hit != "pref/More preferences" {
			t.Fatalf("additional settings destination missing: %q", hit)
		}
		m.Apply(hit)
		if m.Nav.Stack[1] != "More preferences" || paint().Viewport().Bands != 1 {
			t.Fatal("additional settings availability page missing")
		}
		m.Apply("Back")
		if m.Nav.Depth != 1 || m.Nav.Stack[0] != "Device status" {
			t.Fatal("Back did not restore Diagnostics")
		}
		m.Apply("category/Audio")
		source = paint().Viewport()
		if source.Bands != 6 || source.MaxOffset == 0 {
			t.Fatal("Sound readouts must include scrollable speaker status")
		}
	}
}

func TestSoftformHouseControlsAndCachedScroll(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := glass.Model{Portrait: portrait}
		m.Prefs.Native = true
		lab := house.Fixture()
		m.ObserveHouse(lab.Discover(), false)
		m.Apply("house")
		m.Apply("All devices")
		paint := func() *glass.View { return glass.PilotDrawLayered(m, time.Now(), nil, new(atomic.Bool), nil) }
		grid := paint()
		if !grid.Soft || len(grid.Pix) != 0 || grid.Viewport().MaxOffset == 0 {
			t.Fatal("expected a scrollable device list over cached chrome")
		}
		v := nativeViewport{source: grid.Viewport()}
		first, end := v.source.VisibleBands(0)
		sink := new(nativeSink)
		sub := submission{Sink: sink}
		for i := first; i < min(v.source.Bands, end+2); i++ {
			v.ready = viewportBand{tile: glass.PilotViewportBand(v.source, i), index: i, key: v.source.BandKey(i)}
			_, _, err := sub.composeViewport(&v, grid.Rect.Dx(), grid.Rect.Dy(), grid.Rect.Size(), nil, nil)
			if err != nil {
				t.Fatal(err)
			}
		}
		before := sink.uploaded
		v.move(30, time.Time{})
		_, _, err := sub.composeViewport(&v, grid.Rect.Dx(), grid.Rect.Dy(), grid.Rect.Size(), nil, nil)
		if err != nil || sink.uploaded != before {
			t.Fatal("cached household movement uploaded textures", err)
		}
		v.displayed = v.offset
		pt := v.source.Bounds.Min.Add(image.Pt(110, 15))
		if action, bounds := v.hit(pt); action != "device/light.desk" || !bounds.In(v.source.Bounds) {
			t.Fatalf("clipped viewport hit %q at %v", action, bounds)
		}
		m.Apply("Lighting")
		m.Apply("device/light.desk")
		light := paint()
		x, y := 440, 456
		if portrait {
			x, y = 72, 688
		}
		track := light.HouseSliderAt(image.Pt(x+20, y))
		if track.Empty() {
			t.Fatal("light has no brightness track")
		}
		action := light.SliderRelease(track.Min, image.Pt(track.Max.X-1, y))
		if action != "set/1/100" {
			t.Fatalf("brightness release = %q", action)
		}
		m.Apply(action)
		if m.House.Result != house.Requested {
			t.Fatal("brightness command bypassed its draft")
		}
		drafted := paint()
		draftView := nativeViewport{source: drafted.Viewport()}
		cx, cy := 1170, 316
		if portrait {
			cx, cy = 680, 499
		}
		if hit, _ := draftView.hit(image.Pt(cx, cy)); hit != "submit" {
			t.Fatalf("confirm target = %q", hit)
		}
		m.Apply("submit")
		m.Advance(lab)
		d, _ := m.House.Catalog.Find("light.desk")
		if m.House.Result != house.Accepted || d.Controls[house.Brightness].Current != 60 {
			t.Fatal("acceptance was presented as a confirmed observation")
		}
		lab.Observe(m.House.Request)
		m.ObserveHouse(lab.Discover(), false)
		m.Advance(lab)
		if m.House.Result != house.Confirmed {
			t.Fatal("observed change did not confirm the action")
		}
		m.Apply("Overview")
		m.Apply("Sensors")
		m.Apply("device/binary_sensor.window")
		sensor := paint()
		if sensor.SliderRelease(track.Min, track.Min) != "" {
			t.Fatal("sensor retained a control")
		}
	}
}
