package glass

import (
	"bytes"
	"image"
	"testing"
)

func BenchmarkMusic(b *testing.B) {
	for _, p := range []bool{false, true} {
		b.Run(choose(p, "Portrait", "Landscape"), func(b *testing.B) {
			m := Model{Page: "media", Portrait: p, Reduced: true, Media: Playback{Enabled: true, Active: true, Title: "Afterglow", Artist: "June", Album: "Dusk", Source: "Radio", Length: 240, Pause: true, Next: true, Previous: true, Seek: true, Cover: image.NewRGBA(image.Rect(0, 0, 448, 448))}}
			var v View
			v.Draw(m, instant)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m.Media.Elapsed = i
				v.Draw(m, instant)
			}
		})
	}
}

func TestMusicStates(t *testing.T) {
	for _, p := range []bool{false, true} {
		m := Model{Page: "Apps", Portrait: p, Media: Playback{Enabled: true, Active: true, Pause: true, Seek: true, Length: 90, Title: "Private"}}
		m.Apply("media")
		v := Render(m, instant)
		x, y := choose(p, 400, 900), choose(p, 1004, 537)
		for _, fps := range []int{5, 15, 30} {
			m.FPS = fps
			for _, reduced := range []bool{true, false} {
				m.Reduced = reduced
				if m.FrameActive() {
					t.Fatal("unexpected music ticker")
				}
			}
		}
		if v.Tap(x+112, y) != "" || v.Tap(x+224, y) != "+15 s" || m.Apply(v.Tap(x, y)) != "player/Pause" || m.Media.Paused {
			t.Fatal("capability or optimistic state")
		}
		m.Media.Paused = true
		if v.Draw(m, instant).Tap(x, y) != "Play" {
			t.Fatal("paused")
		}
		m.Line.State = "ringing"
		v.Draw(m, instant)
		for _, h := range v.targets {
			if m.Media.Allows(h.action) {
				t.Fatal("modal leak", h.action)
			}
		}
		m.Line = Line{}
		m.Media.Active = false
		m.Media.Cover = image.NewRGBA(rect(0, 0, 448, 448))
		m.Media.Queue[0] = "private"
		m.Media.Count = 1
		for _, enabled := range []bool{true, false} {
			m.Media.Enabled = enabled
			v.Draw(m, instant)
			clean := m
			clean.Media = Playback{Enabled: enabled}
			if !bytes.Equal(v.Pix, Render(clean, instant).Pix) {
				t.Fatal("stale pixels")
			}
			if v.Tap(x, y) == "Play" {
				t.Fatal("stale control")
			}
		}
		m.Apply("Home")
		if m.Page != "" {
			t.Fatal("exit")
		}
	}
}
