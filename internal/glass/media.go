package glass

import (
	"image"
	"image/draw"
	"strconv"
	"strings"
)

type Playback struct {
	Stations, StationIDs                                              [4]string
	Tuning                                                            string
	Online, Pending                                                   bool
	Providers                                                         [5]bool
	Levels                                                            [5]int
	Board, Helper, Sync                                               bool
	Air, Blue, Cast                                                   string
	Enabled, Active, Paused, Muted, Radio, Music, Seek, Shuffle, Loop bool
	Source, Title, Artist, Album, Repeat                              string
	Volume, Elapsed, Length, Count                                    int
	Cover                                                             *image.RGBA
	Queue                                                             [64]string
	Selectable                                                        [64]bool
	Pause, Stop, Previous, Next, CanShuffle, CanRepeat                bool
}

func (b Playback) Allows(a string) bool {
	if !b.Enabled {
		return false
	}
	if i, e := strconv.Atoi(strings.TrimPrefix(a, "Preset ")); strings.HasPrefix(a, "Preset ") && e == nil {
		return b.Radio && b.Online && !b.Pending && i >= 0 && i < len(b.StationIDs) && b.StationIDs[i] != ""
	}
	switch a {
	case "Mixer":
		return b.Board
	case "AirPlay":
		return b.Board && b.Helper
	case "Bluetooth", "Output", "Services", "DIAL":
		return b.Board
	case "Radio":
		return b.Radio
	case "Music Assistant":
		return b.Music
	case "Lower":
		return b.Volume > 0
	case "Raise":
		return b.Volume < 100
	case "Mute":
		return !b.Muted
	case "Unmute":
		return b.Muted
	}
	if !b.Active {
		return false
	}
	switch a {
	case "Play":
		return b.Pause && b.Paused
	case "Pause":
		return b.Pause && !b.Paused
	case "End":
		return b.Stop
	case "Previous":
		return b.Previous
	case "Next":
		return b.Next
	case "-15 s", "+15 s":
		return b.Seek
	case "Shuffle":
		return b.CanShuffle
	case "Repeat":
		return b.CanRepeat
	}
	i, e := strconv.Atoi(strings.TrimPrefix(a, "Track "))
	return strings.HasPrefix(a, "Track ") && e == nil && i >= 0 && i < b.Count && b.Selectable[i]
}
func (m *Model) mediaAction(a string) string {
	n := &m.Nav
	switch a {
	case "Back":
		n.pop()
	case "Queue", "Sources", "Volume", "Presets":
		n.push(a)
	case "Later":
		if n.Offset+5 < m.Media.Count {
			n.Offset += 5
		}
	case "Earlier":
		n.Offset = max(0, n.Offset-5)
	default:
		if m.Media.Allows(a) {
			return "player/" + a
		}
	}
	return ""
}
func (v *View) media(m Model) {
	b := m.Media
	c := v.Rect.Dx() / 2
	x := c - 342
	y := 144 + (v.Rect.Dy()-800)/3
	route := m.Nav.route()
	v.button(44, 40, 152, "< Back", "Back")
	v.button(c*2-196, 40, 152, "Home", "Home")
	v.text(c, 72, 32, ink, 360, true, fallback(route, "Media"))
	v.panel(x-22, y-18, 728, 612, 48)
	key := func(i, j int, title, a string) { v.key(x+i*230, y+j, 224, title, choose(b.Allows(a), a, ""), violet) }
	switch route {
	case "Queue":
		if b.Count == 0 {
			v.text(c, y+155, 26, secondary, 600, true, "Queue empty or unavailable")
		}
		for i := 0; i < 5 && m.Nav.Offset+i < b.Count; i++ {
			k := m.Nav.Offset + i
			a := "Track " + strconv.Itoa(k)
			v.button(x, y+30+82*i, 684, b.Queue[k], choose(b.Allows(a), a, ""))
		}
		v.button(x, y+493, 210, "Earlier", choose(m.Nav.Offset > 0, "Earlier", ""))
		v.button(x+464, y+493, 210, "Later", choose(m.Nav.Offset+5 < b.Count, "Later", ""))
	case "Presets":
		for i, name := range b.Stations {
			if name != "" {
				a := "Preset " + strconv.Itoa(i)
				v.button(x, y+22+i*89, 684, name, choose(b.Allows(a), a, ""))
			}
		}
		status := b.Tuning
		if !b.Online {
			status = "Home Assistant unavailable"
		} else if b.Stations[0] == "" {
			status = "No saved stations"
		}
		v.text(c, y+416, 21, secondary, 650, true, status)
		key(1, 488, "Browse radio", "Radio")
	case "Sources":
		v.text(c, y+60, 24, ink, 630, true, "Browse in native apps")
		key(0, 134, "Radio", "Radio")
		key(1, 134, "Music Assistant", "Music Assistant")
		key(2, 134, "Services", "Services")
		key(0, 246, "AirPlay", "AirPlay")
		key(1, 246, "Bluetooth", "Bluetooth")
		key(2, 246, "BT output", "Output")
		key(0, 358, "DIAL", "DIAL")
		v.button(x+230, y+358, 224, "Presets", choose(b.Radio, "Presets", ""))
		v.text(c+226, y+388, 18, ink, 209, true, "Sendspin   "+state(b.Sync))
		if b.Board {
			for i, s := range []string{"AirPlay    " + b.Air, "Bluetooth    " + b.Blue, "Cast    " + b.Cast} {
				v.text(c, y+456+38*i, 20, secondary, 650, false, s)
			}
		} else {
			v.text(c, y+470, 21, secondary, 640, true, "Receiver capabilities unavailable")
		}
	case "Volume":
		if m.Bulletins.Health != "" {
			v.button(x+178, y+12, 320, "Announcements", "Announcements")
		}
		v.text(c, y+101, 29, ink, 610, true, "Media   "+strconv.Itoa(b.Volume)+"%")
		v.progress(x+36, y+143, 612, b.Volume, violet)
		key(0, 214, "- 5", "Lower")
		a := choose(b.Muted, "Unmute", "Mute")
		key(1, 214, a, a)
		key(2, 214, "+ 5", "Raise")
		for i, label := range []string{"Speaker", "Media", "Assistant", "Alerts", "Feedback"} {
			v.text(x+68+i*137, y+340, 18, secondary, 132, true, label)
			v.text(x+68+i*137, y+381, 24, ink, 128, true, strconv.Itoa(b.Levels[i])+"%")
		}
		key(0, 474, "Mixer and EQ", "Mixer")
		key(1, 474, "BT output", "Output")
		key(2, 474, "Services", "Services")
	default:
		v.box(x+6, y+10, 164, 164, 30, violet, .16, false)
		if b.Cover != nil {
			draw.Draw(v.RGBA, image.Rect(x+6, y+10, x+170, y+174), b.Cover, image.Point{}, draw.Over)
		} else {
			v.wave(x+88, y+91, violet)
		}
		v.text(c+84, y+26, 20, violet, 470, true, fallback(b.Source, "Local speaker"))
		v.text(c+84, y+76, 31, ink, 470, true, fallback(b.Title, choose(b.Active, "Audio", "Nothing playing")))
		v.text(c+84, y+123, 22, secondary, 470, false, b.Artist)
		v.text(c+84, y+157, 18, secondary, 470, false, b.Album)
		if b.Length > 0 {
			v.progress(x+12, y+201, 660, b.Elapsed*100/b.Length, violet)
			v.text(c, y+238, 18, secondary, 600, false, duration(b.Elapsed)+"   /   "+duration(b.Length))
		}
		a := choose(b.Paused, "Play", "Pause")
		key(0, 264, "Previous", "Previous")
		key(1, 264, a, a)
		key(2, 264, "Next", "Next")
		key(0, 344, "-15 s", "-15 s")
		key(1, 344, "Stop", "End")
		key(2, 344, "+15 s", "+15 s")
		key(0, 424, "Shuffle  "+state(b.Shuffle), "Shuffle")
		v.button(x+230, y+424, 224, "Queue", "Queue")
		key(2, 424, "Repeat  "+b.Repeat, "Repeat")
		v.button(x, y+504, 332, "Sources", "Sources")
		v.button(x+346, y+504, 332, "Volume   "+strconv.Itoa(b.Volume)+"%", "Volume")
	}
}

var providers = [5]string{"YouTube", "YouTube TV", "Plex", "Jellyfin", "Twitch"}

func (b Playback) Provider(a string) int {
	for i, p := range providers {
		if b.Enabled && b.Providers[i] && a == "Open "+p {
			return i
		}
	}
	return -1
}
