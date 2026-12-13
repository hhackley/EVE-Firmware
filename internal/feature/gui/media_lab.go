//go:build eve_synthetic

package gui

import (
	"bytes"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/feature/apps"
	ha "github.com/ygelfand/LANovo/internal/feature/homeassistant"
	"github.com/ygelfand/LANovo/internal/feature/media"
	"github.com/ygelfand/LANovo/internal/feature/radio"
	"github.com/ygelfand/LANovo/internal/feature/volume"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/libcountertop/pkg/homeassistant"
	np "github.com/ygelfand/libcountertop/pkg/media/nowplaying"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var providerIDs = [5]string{schema.AppYouTube, schema.AppTV, schema.AppPlex, schema.AppJellyfin, schema.AppTwitch}

type mediaBridge struct {
	sampled time.Time
	cached  glass.Playback
	tuning  chan bool
	result  string
	owner   np.Source
	art     uint64
	cover   *image.RGBA
}

func cover(data []byte) *image.RGBA {
	if len(data) == 0 || len(data) > 2<<20 {
		return nil
	}
	c, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || c.Width > 2048 || c.Height > 2048 {
		return nil
	}
	im, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, 164, 164))
	for y := range 164 {
		for x := range 164 {
			out.Set(x, y, im.At(x*c.Width/164, y*c.Height/164))
		}
	}
	return out
}
func sameOwner(a, b np.Source) bool { return a != nil && reflect.ValueOf(a).Comparable() && a == b }
func (m *mediaBridge) snapshot() glass.Playback {
	if time.Since(m.sampled) < 250*time.Millisecond {
		return m.cached
	}
	t, _ := media.Get().Transport().(np.Source)
	if t == nil {
		return glass.Playback{}
	}
	n := t.Now()
	if !sameOwner(m.owner, t) || n.ArtID != m.art {
		m.art = n.ArtID
		m.cover = cover(n.Art)
	}
	m.owner = t
	b := describe(t, n)
	b.Cover = m.cover
	select {
	case ok := <-m.tuning:
		m.tuning = nil
		m.result = "Station requested"
		if !ok {
			m.result = "Unable to tune. Select a station to retry."
		}
	default:
	}
	b.Tuning = m.result
	b.Pending = m.tuning != nil
	b.Online = radioReady()
	for i, s := range radio.Get().Settings().Favorites {
		if i >= len(b.Stations) {
			break
		}
		b.Stations[i] = s.Title
		b.StationIDs[i] = s.ID
	}
	receivers(&b, t, n)
	v := volume.Get()
	b.Volume = v.Level(config.StreamMedia)
	b.Muted = v.Muted(config.StreamMedia)
	for i, s := range config.Streams() {
		b.Levels[i] = v.Level(s)
	}
	for _, app := range apps.Get().List() {
		if app.Open == nil {
			continue
		}
		for i, id := range providerIDs {
			if app.ID == id {
				b.Providers[i] = true
			}
		}
		switch app.ID {
		case schema.AppMusic:
			b.Music = true
		case schema.AppRadio:
			b.Radio = true
		}
	}
	m.sampled = time.Now()
	m.cached = b
	return b
}
func describe(t np.Source, n np.Now) glass.Playback {
	s, seek := t.(np.Seeker)
	_, shuffle := t.(np.Shuffler)
	_, repeat := t.(np.Repeater)
	b := glass.Playback{Enabled: true, Source: t.Label(), Active: n.Playing || n.Paused, Paused: n.Paused, Title: n.Title, Artist: n.Artist, Album: n.Album, Elapsed: int(n.Elapsed / time.Second), Length: int(n.Length / time.Second), Pause: n.Can.Has(np.CanPause), Stop: n.Can.Has(np.CanStop), Previous: n.Can.Has(np.CanPrevious), Next: n.Can.Has(np.CanNext), Seek: seek && s.CanSeek() && n.Length > 0 && n.Edge == 0, CanShuffle: shuffle && n.Can.Has(np.CanShuffle), CanRepeat: repeat && n.Can.Has(np.CanRepeat), Shuffle: n.Shuffle, Repeat: string(n.Repeat)}
	b.Count = min(len(n.Queue), len(b.Queue))
	for i, q := range n.Queue[:b.Count] {
		b.Queue[i] = q.Title + "   " + q.Artist
		b.Selectable[i] = q.Play != nil
	}
	return b
}
func (m *mediaBridge) effect(effect string, old glass.Playback) bool {
	if name, ok := strings.CutPrefix(effect, "stream/"); ok {
		if i := old.Provider(name); i >= 0 {
			for _, app := range apps.Get().List() {
				if app.ID == providerIDs[i] && app.Open != nil {
					app.Open()
					break
				}
			}
		}
		return true
	}
	a, ok := strings.CutPrefix(effect, "player/")
	if !ok {
		return false
	}
	m.sampled = time.Time{}
	if !old.Allows(a) {
		return true
	}
	switch a {
	case "Preset 0", "Preset 1", "Preset 2", "Preset 3":
		i := int(a[len(a)-1] - 48)
		saved := radio.Get().Settings().Favorites
		if radioReady() && m.tuning == nil && i < len(saved) && saved[i].ID == old.StationIDs[i] {
			ch := make(chan bool, 1)
			m.tuning = ch
			m.result = "Tuning..."
			station := saved[i]
			go func() { ch <- radio.Get().Play(station) == nil }()
		}
	case "Radio", "Music Assistant":
		for _, app := range apps.Get().List() {
			if app.Open != nil && (a == "Radio" && app.ID == schema.AppRadio || a == "Music Assistant" && app.ID == schema.AppMusic) {
				app.Open()
				break
			}
		}
	case "Lower", "Raise", "Mute", "Unmute":
		v := volume.Get()
		s := config.StreamMedia
		switch a {
		case "Lower":
			v.Set(s, max(0, v.Level(s)-5))
		case "Raise":
			v.Set(s, min(100, v.Level(s)+5))
		default:
			v.Mute(s, a == "Mute")
		}
	default:
		t, _ := media.Get().Transport().(np.Source)
		if sameOwner(t, m.owner) {
			mediaControl(t, old, a)
		}
	}
	return true
}
func mediaControl(t np.Source, old glass.Playback, a string) {
	n := t.Now()
	b := describe(t, n)
	if !old.Allows(a) || !b.Allows(a) || old.Title != b.Title || old.Artist != b.Artist || old.Queue != b.Queue || old.Source != b.Source {
		return
	}
	switch a {
	case "Play":
		t.Play()
	case "Pause":
		t.Pause()
	case "Next":
		t.Next()
	case "Previous":
		t.Previous()
	case "End":
		t.Stop()
	case "Shuffle":
		t.(np.Shuffler).SetShuffle(!n.Shuffle)
	case "Repeat":
		t.(np.Repeater).SetRepeat(n.Repeat.Next())
	case "-15 s", "+15 s":
		d := 15 * time.Second
		if a[0] == '-' {
			d = -d
		}
		t.(np.Seeker).Seek(max(n.Earliest, min(n.Length, n.Elapsed+d)))
	default:
		if i, e := strconv.Atoi(strings.TrimPrefix(a, "Track ")); e == nil {
			n.Queue[i].Play()
		}
	}
}
func radioReady() bool { return ha.Get().Connected() && ha.Get().Access() == homeassistant.Allowed }
