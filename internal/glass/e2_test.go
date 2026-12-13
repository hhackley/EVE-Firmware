package glass

import (
	"bytes"
	"crypto/sha256"
	"image"
	"strings"
	"testing"
	"time"
)

var instant = time.Date(2026, 12, 12, 10, 54, 0, 0, time.UTC)

func TestOrbIdentity(t *testing.T) {
	seen := map[[32]byte]bool{}
	for _, s := range []string{"", "Listening", "Thinking", "Speaking", "Confirm on a private device", "Error", "success", "offline", "mute"} {
		m := sample()
		switch s {
		case "success":
			m.Event(0, "Listening")
			m.Confirmed(0, instant)
		case "offline":
			m.Voice = false
		case "mute":
			m.Muted = true
		default:
			m.Phase = s
		}
		v := Render(m, instant)
		var shape []byte
		for y := 121; y < 420; y += 3 {
			for x := 490; x < 818; x += 3 {
				p := v.RGBAAt(x, y)
				shape = append(shape, byte((int(p.R)+int(p.G)+int(p.B))/120))
			}
		}
		h := sha256.Sum256(shape)
		if seen[h] {
			t.Fatal(s)
		}
		seen[h] = true
	}
}
func TestNotificationIsolation(t *testing.T) {
	m := sample()
	m.Event(0, "Listening")
	m.Demo = Fixtures(instant, 1)
	n := notice{key: 4, occurrence: 1, source: "delivery", title: "Arrival", kind: banner, at: instant}
	if !m.Demo.arrive(n) || m.bannerAt(instant).key != 0 || m.Status() != "Listening" {
		t.Fatal("interrupted")
	}
	m.Cancel()
	if m.bannerAt(instant).key != 4 || m.bannerAt(instant.Add(5*time.Second)).key != 0 {
		t.Fatal("timing")
	}
	m.Connect(true, true, true)
	n.key = 5
	n.kind = urgent
	if !m.Demo.arrive(n) || m.Status() != "Microphone muted" || m.Apply("Talk") != "" {
		t.Fatal("mute")
	}
	if first, k := m.Demo.pending(""); first.key != 5 || k != 3 {
		t.Fatal("priority")
	}
	if Render(m, instant).Tap(660, 550) != "" {
		t.Fatal("mic")
	}
	var zero Demo
	if zero.arrive(n) {
		t.Fatal("production fixture")
	}
}
func TestLifecycleAndBounds(t *testing.T) {
	d := Fixtures(instant, 3)
	n := d.drawer()
	for range 100 {
		if d.arrive(n) {
			t.Fatal("repeat")
		}
	}
	m := sample()
	m.Demo = d
	m.Apply("Notifications")
	m.Apply("Ack/" + n.id())
	if p, k := m.Demo.pending(""); k != 3 || !p.acknowledged {
		t.Fatal("ack")
	}
	m.Apply("Dismiss/" + n.id())
	if _, k := m.Demo.pending(""); k != 2 || m.Demo.drawer().resolved {
		t.Fatal("dismiss")
	}
	m.Apply("litter")
	m.Apply("Resolve")
	if !m.Demo.drawer().resolved || m.Demo.arrive(n) {
		t.Fatal("stale")
	}
	n.occurrence++
	if !m.Demo.arrive(n) || m.Demo.count != 3 || !m.Demo.drawer().pending() {
		t.Fatal("recurrence")
	}
	m.Apply("Back")
	m.Apply("Dismiss/1.1")
	if !m.Demo.drawer().pending() {
		t.Fatal("stale tap")
	}
	for i := 4; i <= 25; i++ {
		n.key = uint32(i)
		if m.Demo.arrive(n) != (i <= 24) {
			t.Fatal("capacity")
		}
	}
	for range 10 {
		m.Apply("Next")
	}
	if m.Demo.offset != 21 {
		t.Fatal("pagination")
	}
	m.Apply("Previous")
	if m.Demo.offset != 18 {
		t.Fatal("previous")
	}
	n.source = "unknown"
	if m.Demo.arrive(n) {
		t.Fatal("unknown")
	}
}
func TestRoutes(t *testing.T) {
	for _, route := range []string{"", "Notifications", "Apps"} {
		m := sample()
		m.Demo = Fixtures(instant, 1)
		m.Page = route
		x, y := map[string]int{"": 130, "Notifications": 230, "Apps": 125}[route], map[string]int{"": 445, "Notifications": 240, "Apps": 260}[route]
		if m.Apply(Render(m, instant).Tap(x, y)) != "" || m.Page != "litter" {
			t.Fatal(route)
		}
		m.Demo.Stale = true
		m.Apply("Resolve")
		if m.Demo.drawer().resolved || Render(m, instant).Tap(1010, 540) == "Resolve" {
			t.Fatal("stale")
		}
		m.Demo.Stale = false
		m.Apply(Render(m, instant).Tap(1010, 540))
		if _, k := m.Demo.pending(""); k != 0 {
			t.Fatal("unresolved")
		}
		m.Apply("Back")
		if m.Page != route {
			t.Fatal("back")
		}
	}
	m := sample()
	m.Apply("Apps")
	for _, bad := range []string{"unknown", "litter", "lights", "<script>", "file:///etc"} {
		if m.Apply(bad) != "" || m.Page != "Apps" {
			t.Fatal("route")
		}
	}
	m.Page = "remote-html"
	if Render(m, instant).Tap(645, 351) != "" {
		t.Fatal("unsupported")
	}
}
func TestPages(t *testing.T) {
	var v View
	for _, page := range []string{"", "Apps", "Notifications", "litter", "laundry", "delivery", "Settings", "System", "Enrollment", "Microphone", "Recovery", "Conversation"} {
		m := sample()
		m.Demo = Fixtures(instant, 3)
		m.Page = page
		m.Management.Config.Name = strings.Repeat("W", 48)
		m.Demo.items[0].title = strings.Repeat("W", 60)
		v.Draw(m, instant)
		for i, r := range v.targets {
			if !r.In(v.Bounds()) || r.Dx() < 60 || r.Dy() < 60 || v.Tap(r.Min.X+1, r.Min.Y+1) != r.action {
				t.Fatal(page, r)
			}
			for _, q := range v.targets[:i] {
				if q.Overlaps(r.Rectangle) {
					t.Fatal(page, r, q)
				}
			}
		}
	}
	m := sample()
	m.Page = "Notifications"
	m.Demo = Fixtures(instant, 0)
	if v.Draw(m, instant).Tap(550, 474) != "Load demo" {
		t.Fatal("empty")
	}
	before := append([]byte(nil), v.Pix...)
	v.text(640, 300, 35, ink, 100, true, strings.Repeat("W", 10000))
	for y := range H {
		for x := range W {
			if image.Pt(x, y).In(image.Rect(587, 275, 693, 325)) {
				continue
			}
			i := v.PixOffset(x, y)
			if before[i] != v.Pix[i] {
				t.Fatal("overflow")
			}
		}
	}
}
func TestBudgetAndCancellation(t *testing.T) {
	m := sample()
	m.FPS = 30
	m.Event(0, "Listening")
	var b Budget
	for i := range 6 {
		if b.Adapt(m, time.Second) != []int{30, 30, 15, 15, 15, 4}[i] {
			t.Fatal(i)
		}
	}
	m.Reduced = true
	if m.FrameActive() || m.Frame(instant) != 0 {
		t.Fatal("reduced")
	}
	m.Cancel()
	m.Confirmed(0, instant)
	m.Event(0, "Listening")
	if m.successAt(instant) || m.Phase != "" {
		t.Fatal("old event")
	}
	m.Event(1, "Listening")
	m.Confirmed(1, instant)
	if !m.successAt(instant) || m.successAt(instant.Add(1200*time.Millisecond)) {
		t.Fatal("expiry")
	}
	m.Event(1, "Thinking")
	if m.Phase != "" {
		t.Fatal("completed")
	}
}
func TestReuse(t *testing.T) {
	m := sample()
	m.Phase = "Thinking"
	m.FPS = 15
	v := Render(m, instant)
	first := &v.Pix[0]
	at := instant.Add(500 * time.Millisecond)
	v.Draw(m, at)
	if &v.Pix[0] != first || !bytes.Equal(v.Pix, Render(m, at).Pix) {
		t.Fatal("stale pixels")
	}
	if n := testing.AllocsPerRun(5, func() { v.Draw(m, instant) }); n > 4 {
		t.Fatal(n)
	}
}
func BenchmarkReuse(b *testing.B) {
	for _, phase := range []string{"Home", "Listening", "Thinking", "Speaking"} {
		b.Run(phase, func(b *testing.B) {
			m := sample()
			if phase != "Home" {
				m.Phase = phase
			}
			m.FPS = 15
			v := Render(m, instant)
			b.ReportAllocs()
			b.ResetTimer()
			i := 0
			for b.Loop() {
				v.Draw(m, instant.Add(time.Duration(i%45)*67*time.Millisecond))
				i++
			}
		})
	}
}

func TestAppStop(t *testing.T) {
	m := sample()
	m.Demo = Fixtures(instant, 1)
	m.Event(0, "Listening")
	m.Apply("Apps")
	if m.Apply("Talk") != "" || m.Phase != "Listening" {
		t.Fatal("app activated voice")
	}
	v := Render(m, instant)
	if m.Apply(v.Tap(675, 55)) != "Stop" {
		t.Fatal("cancel")
	}
	m.Event(0, "Thinking")
	if m.Phase != "" {
		t.Fatal("late")
	}
	m.Apply("Settings")
	m.Apply("Stale")
	if !m.Demo.Stale {
		t.Fatal("offline")
	}
	m.Apply("Reload")
	if m.Demo.count != 3 || m.Demo.Stale {
		t.Fatal("reload")
	}
}
