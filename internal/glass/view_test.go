package glass

import (
	"github.com/ygelfand/LANovo/internal/terminal"
	"image"
	"testing"
	"time"
)

func sample() Model {
	return Model{Voice: true, Known: true, Management: terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{Zone: "America/Chicago", Locale: "en-US", Indicator: "pulse", Name: "EVE-01", Room: "Studio"}}}
}
func TestStatus(t *testing.T) {
	m := sample()
	if m.Status() != "Ready when you are" {
		t.Fatal("idle")
	}
	for _, s := range []string{"Listening", "Thinking", "Speaking", "Confirm on a private device"} {
		m.Event(0, s)
		if m.Status() != s {
			t.Fatal(s)
		}
	}
	if m.Apply("Talk") != "Stop" {
		t.Fatal("stop")
	}
	m.Event(0, "Listening")
	if m.Phase != "" {
		t.Fatal("stale")
	}
	m.Event(1, "Error")
	if m.Status() != "Please try again" {
		t.Fatal("error")
	}
	m.Connect(true, true, true)
	if m.Status() != "Microphone muted" || m.Apply("Talk") != "" {
		t.Fatal("mute")
	}
	m.Connect(false, false, true)
	if m.Status() != "Offline" || m.Management.State != terminal.Connected {
		t.Fatal("HA")
	}
	m.Connect(true, false, true)
	m.Management.State = terminal.Offline
	if m.Apply("Talk") != "Talk" {
		t.Fatal("independence")
	}
	m.Management.State = terminal.Unenrolled
	if m.Status() != "Welcome to EVE" {
		t.Fatal("welcome")
	}
	m.Connect(true, false, false)
	if m.Status() != "Voice unavailable" {
		t.Fatal("unknown")
	}
}
func TestClock(t *testing.T) {
	cfg := sample().Management.Config
	at := time.Date(2026, 12, 12, 16, 54, 0, 0, time.UTC)
	if h, d := clockText(cfg, at); h != "10:54 AM" || d != "Saturday, December 12" {
		t.Fatal(h, d)
	}
	cfg.Locale = "en-GB"
	if h, d := clockText(cfg, at); h != "10:54" || d != "Saturday, 12 December" {
		t.Fatal(h, d)
	}
	if h, _ := clockText(cfg, time.Time{}); h != "--:--" {
		t.Fatal(h)
	}
}
func TestTouch(t *testing.T) {
	m := sample()
	for _, p := range []string{"", "Settings", "System", "Enrollment", "Microphone", "Conversation"} {
		m.Page = p
		v := Render(m, time.Time{})
		if v.Bounds() != image.Rect(0, 0, W, H) || v.Tap(-1, 8) != "" || v.Tap(choose(p == "", 640, 942), 700) != "Settings" {
			t.Fatal(p)
		}
		for i, r := range v.targets {
			if !r.In(v.Bounds()) || r.Dx() < 60 || r.Dy() < 60 || v.Tap(r.Min.X, r.Min.Y) != r.action {
				t.Fatal(r)
			}
			for _, q := range v.targets[:i] {
				if q.Overlaps(r.Rectangle) {
					t.Fatal("overlap")
				}
			}
		}
		if p == "Settings" && m.Apply(v.Tap(500, 275)) != "Device settings" {
			t.Fatal("recovery")
		}
		if p == "" {
			if v.Tap(651, 551) != "Talk" {
				t.Fatal("mic")
			}
			m.Management.Config.Room = "Other"
			alt := Render(m, time.Time{})
			if !imageEqual(v, alt, v.Bounds()) {
				t.Fatal("room assignment changed shared Home pixels")
			}
		}
	}
}
func imageEqual(a, b *View, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}
func TestMotion(t *testing.T) {
	m := sample()
	m.Phase = "Listening"
	for i := range 60 {
		if m.Frame(time.UnixMilli(int64(i)*100)) != i*100/250%12 {
			t.Fatal(i)
		}
	}
	m.Apply("Motion")
	if m.Frame(time.UnixMilli(500)) != 0 {
		t.Fatal("reduced")
	}
	m.Reduced = false
	m.Management.Config.Indicator = "unexpected"
	if m.Frame(time.UnixMilli(500)) != 0 {
		t.Fatal("fallback")
	}
}
func BenchmarkHome(b *testing.B) {
	m := sample()
	now := time.Now()
	Render(m, now)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		Render(m, now)
	}
}

func TestStateFrames(t *testing.T) {
	m := sample()
	now := time.Unix(1, 0)
	home := Render(m, now)
	for _, s := range []string{"Listening", "Thinking", "Speaking", "Confirm on a private device", "Error", "Muted", "Offline"} {
		a := m
		switch s {
		case "Muted":
			a.Muted = true
		case "Offline":
			a.Voice = false
		default:
			a.Phase = s
		}
		v := Render(a, now)
		if imageEqual(home, v, image.Rect(470, 101, 850, 500)) {
			t.Fatal(s)
		}
		if (s == "Muted" || s == "Offline") && v.Tap(650, 540) != "" {
			t.Fatal("false talk")
		}
	}
}
func BenchmarkThinking(b *testing.B) {
	m := sample()
	m.Phase = "Thinking"
	now := time.Now()
	Render(m, now)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		Render(m, now)
	}
}
