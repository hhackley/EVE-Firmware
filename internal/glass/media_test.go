package glass

import (
	"testing"
	"time"
)

func TestMedia(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := Model{Page: "Apps", Portrait: portrait, Media: Playback{Enabled: true, Radio: true, Volume: 50}}
		m.Apply("media")
		if m.Page != "media" || m.Apply("Pause") != "" {
			t.Fatal("inactive")
		}
		m.Media.Active = true
		m.Media.Pause = true
		v := Render(m, time.Time{})
		if m.Apply(v.Tap(choose(portrait, 400, 900), choose(portrait, 1004, 537))) != "player/Pause" {
			t.Fatal("tap")
		}
		m.Apply("Sources")
		if m.Apply("Radio") != "player/Radio" || m.Apply("Music Assistant") != "" {
			t.Fatal("handoff")
		}
		m.Apply("Back")
		m.Apply("Volume")
		if m.Apply("Mute") != "player/Mute" || m.Apply("Raise") != "player/Raise" {
			t.Fatal("volume")
		}
	}
}
func TestStream(t *testing.T) {
	m := Model{Page: "Apps", Media: Playback{Enabled: true}}
	for i, p := range providers {
		a := "Open " + p
		if m.Apply(a) != "" {
			t.Fatal("missing provider")
		}
		m.Media.Providers[i] = true
		if m.Apply(a) != "stream/"+a || m.Media.Provider(a) != i {
			t.Fatal(p)
		}
	}
	if m.Apply("Open arbitrary") != "" {
		t.Fatal("unknown")
	}
}
