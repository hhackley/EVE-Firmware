package glass

import (
	"bytes"
	"runtime"
	"testing"
	"time"
)

func communicationModel(s string) Model {
	m := directoryModel()
	m.Apply("intercom")
	switch s {
	case "empty":
		m.Line.Count = 0
	case "multiple":
		m.Line.Rooms[1].Broadcast = true
		m.Apply("Broadcast")
		m.Apply("Multiple")
		m.Apply("room0")
		m.Apply("room1")
	case "duration":
		m.Line.State = "talking"
		m.Line.Timed = true
	case "rooms", "rotate":
	case "Broadcast", "compose":
		m.Apply("Broadcast")
		if s == "compose" {
			m.Apply("room0")
		}
	case "failed":
		m.Nav.Result = "Call did not connect"
	case "muted":
		m.Line.State = "talking"
		m.Line.Muted = true
	default:
		m.Line.State = s
	}
	return m
}
func BenchmarkCommunication(b *testing.B) {
	for _, s := range []string{"empty", "rooms", "calling", "ringing", "talking", "muted", "Broadcast", "compose", "recording", "sending", "failed", "rotate", "multiple", "duration"} {
		b.Run(s, func(b *testing.B) {
			m := communicationModel(s)
			var v View
			v.Draw(m, time.Time{})
			b.ResetTimer()
			for b.Loop() {
				if s == "duration" {
					m.Line.Seconds++
				}
				if s == "rotate" {
					m.Portrait = !m.Portrait
				}
				v.Draw(m, time.Time{})
			}
		})
	}
}
func TestCommunicationRetained(t *testing.T) {
	m := communicationModel("rooms")
	var v View
	for range 2 {
		for range 6 {
			m.Portrait = !m.Portrait
			v.Draw(m, time.Time{})
		}
		runtime.GC()
		var a runtime.MemStats
		runtime.ReadMemStats(&a)
		t.Log(a.HeapAlloc)
	}
	runtime.KeepAlive(&v)
}

func TestCommunicationSelection(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := communicationModel("empty")
		m.Portrait = portrait
		var v View
		v.Draw(m, time.Time{})
		if findTap(&v, "room0") {
			t.Fatal("empty")
		}
		m = communicationModel("Broadcast")
		m.Portrait = portrait
		m.Line.Rooms[1].Broadcast = true
		for _, a := range []string{"Multiple", "room0", "room1", "Review"} {
			v.Draw(m, time.Time{})
			if findTap(&v, "room2") || !findTap(&v, a) {
				t.Fatal(a)
			}
			m.Apply(a)
		}
		v.Draw(m, time.Time{})
		if m.Nav.Audience != 3 || !findTap(&v, "Confirm") || findTap(&v, "Home") {
			t.Fatal("modal")
		}
		m.Apply("Back")
		m.Apply("Review")
		l := m.Line
		l.Rooms[0].Available = false
		m.Observe(l)
		if m.Nav.Audience != 0 || m.Apply("Confirm") != "" {
			t.Fatal("revocation")
		}
	}
}
func TestCommunicationEvents(t *testing.T) {
	m := communicationModel("rooms")
	m.Reduced = true
	l := m.Line
	l.ID = "a"
	l.State = "calling"
	m.Observe(l)
	if m.Apply("End") != "End" || m.FrameActive() {
		t.Fatal("cancel")
	}
	m.Observe(Line{})
	if m.Nav.Result != "Call did not connect" {
		t.Fatal("failure")
	}
	l.State = "ringing"
	l.Restricted = true
	l.Name = "PRIVATE"
	m.Observe(l)
	v := Render(m, time.Time{})
	if findTap(v, "Answer audio") || !findTap(v, "End") {
		t.Fatal("restricted")
	}
	l.Name = ""
	m.Observe(l)
	if !bytes.Equal(v.Pix, Render(m, time.Time{}).Pix) {
		t.Fatal("caller leak")
	}
	l.State = "talking"
	l.Restricted = false
	l.Muted = true
	l.Timed = true
	l.Seconds = 20
	m.Observe(l)
	v.Draw(m, time.Time{})
	if !findTap(v, "Mute") || findTap(v, "Answer audio") {
		t.Fatal("talking")
	}
	m.Observe(Line{})
	m.Apply("Done")
	if m.Page != "intercom" {
		t.Fatal("restore")
	}
}
