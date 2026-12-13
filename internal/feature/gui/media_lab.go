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
	artworkVisible bool
	tuningRevision uint64
	sampled        time.Time
	cached         glass.Playback
	tuning         chan bool
	result         string
	owner          np.Source
	art, revision  uint64
	raw            []byte
	accent         int
	cover          *image.RGBA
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
	out := image.NewRGBA(image.Rect(0, 0, glass.CoverSize, glass.CoverSize))
	size := min(c.Width, c.Height)
	for y := range glass.CoverSize {
		for x := range glass.CoverSize {
			dx, dy := max(0, cornerInset(x)), max(0, cornerInset(y))
			if dx*dx+dy*dy <= 32*32 {
				out.Set(x, y, im.At((c.Width-size)/2+x*size/glass.CoverSize, (c.Height-size)/2+y*size/glass.CoverSize))
			}
		}
	}
	return out
}
func sameOwner(a, b np.Source) bool { return a != nil && reflect.ValueOf(a).Comparable() && a == b }
func cornerInset(x int) int         { return 32 - min(x, glass.CoverSize-1-x) }

// Check ownership even inside the sample interval. A vanished transport
// invalidates the last image and all callbacks bound to this generation.
func (m *mediaBridge) bind(t np.Source) {
	if sameOwner(m.owner, t) {
		return
	}
	m.revision++
	m.owner = t
	m.cached = glass.Playback{}
	m.sampled = time.Time{}
	m.raw, m.cover, m.accent, m.art = nil, nil, 0, 0
	m.result = ""
}

func (m *mediaBridge) playback(t np.Source, n np.Now) glass.Playback {
	b := describe(t, n)
	b.Revision = m.revision
	data := n.Art
	if !m.artworkVisible {
		if !b.Active || len(data) == 0 || n.ArtID != m.art {
			m.raw, m.cover, m.accent, m.art = nil, nil, 0, 0
		}
		return b
	}
	if !b.Active || len(data) > 2<<20 {
		data = nil
	}
	if len(data) == 0 {
		m.raw, m.cover, m.accent, m.art = nil, nil, 0, 0
	} else if n.ArtID != m.art || !bytes.Equal(data, m.raw) {
		m.raw = bytes.Clone(data)
		m.art = n.ArtID
		m.cover = cover(data)
		m.accent = glass.CoverAccent(m.cover)
	}
	b.Cover, b.Accent = m.cover, m.accent
	return b
}

func (m *mediaBridge) snapshot() glass.Playback { return m.sampleMedia(false) }
func (m *mediaBridge) sampleMedia(visible bool) glass.Playback {
	if m.artworkVisible != visible {
		m.sampled = time.Time{}
		m.artworkVisible = visible
	}
	t, _ := media.Get().Transport().(np.Source)
	m.bind(t)
	if t == nil {
		return glass.Playback{}
	}
	if time.Since(m.sampled) < 250*time.Millisecond && m.cached.Online == radioReady() {
		return m.cached
	}
	n := t.Now()
	b := m.playback(t, n)
	select {
	case ok := <-m.tuning:
		m.tuning = nil
		if m.tuningRevision == m.revision {
			m.result = "Station requested"
			if !ok {
				m.result = "Unable to tune. Select a station to retry."
			}
		}
	default:
	}
	b.Tuning = m.result
	b.Pending = m.tuning != nil
	b.Online = radioReady()
	if b.Online {
		for i, s := range radio.Get().Settings().Favorites {
			if i >= len(b.Stations) {
				break
			}
			b.Stations[i] = s.Title
			b.StationIDs[i] = s.ID
		}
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
	current, _ := media.Get().Transport().(np.Source)
	if !sameOwner(current, t) {
		m.bind(current)
		return glass.Playback{}
	}
	m.sampled = time.Now()
	m.cached = b
	return b
}
func describe(t np.Source, n np.Now) glass.Playback {
	if !n.Playing && !n.Paused {
		return glass.Playback{Enabled: true}
	}
	s, seek := t.(np.Seeker)
	_, shuffle := t.(np.Shuffler)
	_, repeat := t.(np.Repeater)
	b := glass.Playback{Enabled: true, ArtID: n.ArtID, Source: t.Label(), Active: n.Playing || n.Paused, Paused: n.Paused, Title: n.Title, Artist: n.Artist, Album: n.Album, Elapsed: int(n.Elapsed / time.Second), Length: int(n.Length / time.Second), Pause: n.Can.Has(np.CanPause), Stop: n.Can.Has(np.CanStop), Previous: n.Can.Has(np.CanPrevious), Next: n.Can.Has(np.CanNext), Seek: seek && s.CanSeek() && n.Length > 0 && n.Edge == 0, CanShuffle: shuffle && n.Can.Has(np.CanShuffle), CanRepeat: repeat && n.Can.Has(np.CanRepeat), Shuffle: n.Shuffle, Repeat: string(n.Repeat)}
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
	current, _ := media.Get().Transport().(np.Source)
	if !sameOwner(current, m.owner) || old.Revision != m.revision || !old.Allows(a) {
		return true
	}
	switch a {
	case "Preset 0", "Preset 1", "Preset 2", "Preset 3":
		i := int(a[len(a)-1] - 48)
		saved := radio.Get().Settings().Favorites
		if radioReady() && m.tuning == nil && i < len(saved) && saved[i].ID == old.StationIDs[i] {
			ch := make(chan bool, 1)
			m.tuningRevision = m.revision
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
		mediaControl(current, old, a)
	}
	return true
}
func mediaControl(t np.Source, old glass.Playback, a string) {
	n := t.Now()
	b := describe(t, n)
	if !old.Allows(a) || !b.Allows(a) || old.ArtID != b.ArtID || old.Album != b.Album || old.Title != b.Title || old.Artist != b.Artist || old.Queue != b.Queue || old.Source != b.Source {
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
