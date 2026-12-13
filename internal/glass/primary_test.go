package glass

import (
	"bytes"
	"testing"
	"time"
)

func TestPrimary(t *testing.T) {
	var v View
	m := sample()
	m.Day = &Daily{ClockValid: true, Count: 1}
	m.Media.Enabled = true
	m.Media.Active = true
	m.Prefs.Enabled = true
	for _, p := range []bool{false, true} {
		m.Portrait = p
		for _, page := range []string{"", "Conversation", "Apps"} {
			m.Page = page
			v.Draw(m, instant)
			if v.Rect.Dx() != choose(p, H, W) {
				t.Fatal("orientation")
			}
			for i, r := range v.targets {
				if r.Dx() < 60 || r.Dy() < 60 || !r.In(v.Bounds()) {
					t.Fatal(page, r)
				}
				for _, b := range v.targets[:i] {
					if r.Overlaps(b.Rectangle) {
						t.Fatal(page, r, b)
					}
				}
			}
			if page == "Apps" {
				for i, a := range m.tiles() {
					if i >= 12 {
						break
					}
					r := tileRect(i, p)
					if (v.Tap(r.Min.X+10, r.Min.Y+10) == a.id) != a.enabled {
						t.Fatal(a)
					}
				}
				continue
			}
			for _, phase := range []string{"", "Listening", "Thinking", "Speaking", "Replying", "Follow-up listening"} {
				m.Phase = phase
				v.Draw(m, instant)
				at := instant.Add(time.Second)
				v.Draw(m, at)
				if !v.OrbOnly() || !bytes.Equal(v.Pix, Render(m, at).Pix) {
					t.Fatal(page, p, phase)
				}
			}
			m.Phase = ""
			m.Reduced = true
			v.Draw(m, instant)
			if v.OrbOnly() || !bytes.Equal(v.Pix, Render(m, instant.Add(time.Second)).Pix) {
				t.Fatal("motion")
			}
			m.Reduced = false
		}
	}
	m.Page = ""
	for _, hour := range []int{0, 6, 13, 19} {
		now := instant.Add(time.Duration(hour-instant.Hour()) * time.Hour)
		v.Draw(m, now)
		if v.field != homeField(m, now) || v.OrbOnly() {
			t.Fatal(hour)
		}
	}
}
func BenchmarkPrimary(b *testing.B) {
	m := sample()
	m.Day = &Daily{ClockValid: true}
	m.Prefs.Enabled = true
	m.Admin.Enabled = true
	m.Media.Enabled = true
	m.Line.Enabled = true
	m.Reduced = true
	var v View
	for _, page := range []string{"Home", "Apps", "Conversation"} {
		m.Page = choose(page == "Home", "", page)
		for _, p := range []bool{false, true} {
			m.Portrait = p
			b.Run(page+choose(p, "Portrait", "Landscape"), func(b *testing.B) {
				v.Draw(m, instant)
				b.ReportAllocs()
				for b.Loop() {
					v.Draw(m, instant)
				}
			})
		}
	}
}

func BenchmarkPrimaryCold(b *testing.B) {
	m := sample()
	b.ReportAllocs()
	for b.Loop() {
		Render(m, instant)
	}
}
func BenchmarkPrimaryRotate(b *testing.B) {
	m := sample()
	v := Render(m, instant)
	b.ReportAllocs()
	for b.Loop() {
		m.Portrait = !m.Portrait
		v.Draw(m, instant)
	}
}
func TestPrimaryTransitions(t *testing.T) {
	m := sample()
	var budget Budget
	m.FPS = 30
	if budget.Adapt(m, 0) != 4 {
		t.Fatal("idle cadence")
	}
	m.Event(0, "Listening")
	if budget.Adapt(m, 0) != 30 {
		t.Fatal("active cadence")
	}
	v := Render(m, instant)
	m.Event(0, "Thinking")
	m.Event(0, "Confirm on a private device")
	if m.successAt(instant) || m.Status() == "Success" {
		t.Fatal("pending")
	}
	m.Confirmed(0, instant)
	if findTap(v.Draw(m, instant), "Talk") {
		t.Fatal("completion offers stale control")
	}
	at := instant.Add(1500 * time.Millisecond)
	if !bytes.Equal(v.Draw(m, at).Pix, Render(m, at).Pix) || v.OrbOnly() {
		t.Fatal("result expiry")
	}
	m.Connect(true, true, true)
	if findTap(v.Draw(m, at), "Talk") || m.FrameActive() {
		t.Fatal("mute")
	}
	m.Connect(true, false, true)
	m.Event(0, "Speaking")
	if m.Phase != "" {
		t.Fatal("stale")
	}
	m.Page = "Apps"
	for _, id := range []string{"admin", "cameras", "house", "litter", "Open Plex"} {
		if findTap(v.Draw(m, at), id) || m.Apply(id) != "" || m.Page != "Apps" {
			t.Fatal(id)
		}
	}
}
