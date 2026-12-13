package glass

import (
	"testing"
	"time"
)

func directoryModel() Model {
	m := Model{Page: "Apps", Known: true, Line: Line{Enabled: true, Camera: true, Count: 3}}
	m.Line.Rooms[0] = Room{ID: "a", Name: "Atrium", Available: true, Video: true, Broadcast: true}
	m.Line.Rooms[1] = Room{ID: "b", Name: "Library", Available: true}
	m.Line.Rooms[2] = Room{ID: "c", Name: "Studio"}
	return m
}
func findTap(v *View, a string) bool {
	for _, r := range v.targets {
		if r.action == a && v.Tap((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2) == a {
			return true
		}
	}
	return false
}
func TestIntercomTouchAndBack(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := directoryModel()
		m.Portrait = portrait
		var v View
		for _, a := range []string{"intercom", "Rooms", "room0", "Video call", "Back", "room1", "Audio call", "Back", "room2", "Back", "Back", "Call settings", "Auto-answer", "Automatic", "Back", "Back", "Back", "Broadcast", "room0", "Confirm", "Home"} {
			v.Draw(m, time.Time{})
			if !findTap(&v, a) {
				t.Fatalf("portrait %v: %s on %q %v", portrait, a, m.Page, m.Nav)
			}
			if m.Nav.Selected == "b" && findTap(&v, "Video call") {
				t.Fatal("audio only")
			}
			if m.Nav.Selected == "c" && findTap(&v, "Audio call") {
				t.Fatal("unavailable")
			}
			if e := m.Apply(a); a == "Confirm" && e != "Record" {
				t.Fatal(e)
			}
		}
		if m.Page != "" || m.Nav != (Navigation{}) {
			t.Fatal("leaked navigation")
		}
	}
}
func TestCallOverlayAndPrivacy(t *testing.T) {
	m := directoryModel()
	m.Page = "Settings"
	l := m.Line
	l.ID = "first"
	l.State = "ringing"
	l.Video = true
	l.Camera = false
	m.Observe(l)
	m.Observe(l)
	v := Render(m, time.Time{})
	if findTap(v, "Answer video") || !findTap(v, "Answer audio") || !findTap(v, "End") || findTap(v, "Device settings") {
		t.Fatal("incoming targets")
	}
	m.Apply("Home")
	l.State = "talking"
	l.CameraOff = true
	m.Muted = true
	m.Observe(l)
	v.Draw(m, time.Time{})
	if findTap(v, "Mute") || findTap(v, "Camera") || !findTap(v, "End") {
		t.Fatal("hardware override")
	}
	m.Observe(Line{Enabled: true})
	m.Apply("Done")
	if m.Page != "Settings" || m.Nav.Result != "" {
		t.Fatal("lost route")
	}
}
func TestAudienceChangeAndMissingDevice(t *testing.T) {
	m := directoryModel()
	for _, a := range []string{"intercom", "Broadcast", "All rooms"} {
		m.Apply(a)
	}
	l := m.Line
	l.Rooms[0].ID = "new"
	m.Observe(l)
	if m.Nav.Sheet != "" || m.Apply("Confirm") != "" {
		t.Fatal("audience changed")
	}
	m.Apply("Done")
	m.Apply("Back")
	m.Apply("Rooms")
	m.Apply("room0")
	l.Count = 0
	m.Observe(l)
	if findTap(Render(m, time.Time{}), "Audio call") {
		t.Fatal("vanished room")
	}
	m = directoryModel()
	m.Line.Enabled = false
	m.Apply("intercom")
	if m.Page != "Apps" {
		t.Fatal("disabled")
	}
}
