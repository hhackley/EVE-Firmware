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
				items := m.tiles()
				for i, a := range items {
					if i >= appsPerPage {
						break
					}
					r := launcherRect(i+1, min(len(items), appsPerPage)+1, p)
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

func TestHomeLauncherLayout(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := sample()
		m.Portrait = portrait
		m.Day = &Daily{ClockValid: true, Connected: true}
		m.Media.Enabled = true
		m.Prefs.Enabled = true
		var v View
		check := func() {
			t.Helper()
			v.Draw(m, instant)
			for i, r := range v.targets {
				if r.Dx() < targetSize || r.Dy() < targetSize || !r.In(v.Rect) {
					t.Fatal(portrait, m.Page, r)
				}
				for _, other := range v.targets[:i] {
					if r.Overlaps(other.Rectangle) {
						t.Fatal(portrait, m.Page, r, other)
					}
				}
			}
		}
		check()
		if v.Tap(choose(portrait, 212, 244), choose(portrait, 800, 338)) != "weather" {
			t.Fatal("weather card")
		}
		m.Day = &Daily{ClockValid: true, Connected: true, Count: 1}
		m.Media.Active = true
		check()
		for _, action := range []string{"weather", "timers", "media", "clock"} {
			if !findTap(&v, action) {
				t.Fatal(action)
			}
		}
		m.Apply("Apps")
		check()
		r := launcherRect(1, appsPerPage+1, portrait)
		if v.Tap(r.Min.X+60, r.Min.Y+60) != "media" || !findTap(&v, "More apps") {
			t.Fatal("first page")
		}
		m.Apply("More apps")
		check()
		if !findTap(&v, "Earlier apps") {
			t.Fatal("pagination")
		}
		m.Apply("Home")
		m.Reduced = true
		check()
		if v.OrbOnly() || !bytes.Equal(v.Pix, Render(m, instant.Add(time.Second)).Pix) {
			t.Fatal("reduced motion")
		}
	}
}

func TestHomeShortcuts(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := sample()
		m.Portrait = portrait
		m.Day = &Daily{ClockValid: true, Connected: true}
		m.Line.Enabled = true
		m.Media.Enabled = true
		m.Viewer.Enabled = true
		m.House.Apps = [8]string{"admin", "alarms", "alarms", "media", "cameras"}
		v := Render(m, instant)
		for i, id := range []string{"alarms", "media", "cameras", "intercom", "weather", "Conversation", "Settings", "Apps"} {
			r := homeTile(i, 8, portrait)
			action := v.Tap(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
			if action != id {
				t.Fatalf("tile %d: got %q, want %q", i, action, id)
			}
			next := m
			if effect := next.Apply(action); effect != "" || next.Page != id {
				t.Fatal(id, next.Page, effect)
			}
		}
		m.Viewer.Enabled = false
		m.Line.Enabled = false
		m.Media.Enabled = false
		m.Day = nil
		v.Draw(m, instant)
		for _, id := range []string{"admin", "cameras", "intercom", "weather", "media", "alarms"} {
			if findTap(v, id) || m.Apply(id) != "" || m.Page != "" {
				t.Fatal("unavailable shortcut", id)
			}
		}
		m.Demo = Fixtures(instant, 1)
		v.Draw(m, instant)
		for i, r := range v.targets {
			for _, other := range v.targets[:i] {
				if r.Overlaps(other.Rectangle) {
					t.Fatal("notice overlap", r, other)
				}
			}
		}
	}
}

func TestLauncherPages(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := sample()
		m.Page = "Apps"
		m.Portrait = portrait
		m.Reduced = true
		m.Prefs.Enabled = true
		m.Line.Enabled = true
		m.Media.Enabled = true
		m.Media.Providers = [5]bool{true, true, true, true, true}
		m.Day = &Daily{Connected: true, Weather: Conditions{Title: "partly cloudy", Temperature: "68 F"}}
		m.House.Apps = [8]string{"timers"}
		items := m.tiles()
		if items[0].id != "timers" {
			t.Fatal("favorite order")
		}
		quiet := false
		for _, a := range items {
			if quiet && !a.quiet() {
				t.Fatal("available app after unavailable", a)
			}
			quiet = a.quiet()
		}
		var v View
		for first := 0; first < len(items); first += appsPerPage {
			v.Draw(m, instant)
			if v.OrbOnly() || !bytes.Equal(v.Pix, Render(m, instant.Add(time.Second)).Pix) {
				t.Fatal("motion on launcher")
			}
			for i, r := range v.targets {
				if !r.In(v.Rect) || r.Dx() < targetSize || r.Dy() < targetSize {
					t.Fatal(r)
				}
				for _, other := range v.targets[:i] {
					if r.Overlaps(other.Rectangle) {
						t.Fatal(r, other)
					}
				}
			}
			page := items[first:min(first+appsPerPage, len(items))]
			for i, a := range page {
				r := launcherRect(i+1, len(page)+1, portrait)
				pt := r.Min.Add(r.Size().Div(2))
				if a.enabled && v.Tap(pt.X, pt.Y) != a.id {
					t.Fatal(a)
				}
			}
			if !findTap(&v, "Home") || !findTap(&v, "Conversation") || findTap(&v, "Earlier apps") != (first > 0) || findTap(&v, "More apps") != (first+len(page) < len(items)) {
				t.Fatal("navigation", first)
			}
			m.Apply("More apps")
		}
		m.Launcher = 99
		m.Apply("Earlier apps")
		if m.Launcher != (len(items)-1)/appsPerPage-1 {
			t.Fatal("stale page")
		}
		m.Event(0, "Listening")
		v.Draw(m, instant)
		if !findTap(&v, "Cancel voice") || !findTap(&v, "Conversation") {
			t.Fatal("active controls")
		}
		m.Connect(false, true, true)
		v.Draw(m, instant)
		if findTap(&v, "Cancel voice") || findTap(&v, "Talk") {
			t.Fatal("voice control after mute")
		}
	}
}
