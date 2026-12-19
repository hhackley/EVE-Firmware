//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"slices"
	"strings"
	"sync"

	xd "golang.org/x/image/draw"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	softCanvas   = 0xfaf5ee
	softInk      = 0x18132f
	softNav      = 0x514378
	softLavender = 0xdfd1fa
	softPeach    = 0xfbe2ce
	softSkyBlue  = 0xd2e9fa
	softRose     = 0xf6d5e5
	softMint     = 0xd2eedc
	softSun      = 0xf9ce57
	softAqua     = 0xbfe7ee
)

//go:embed softform/icons.png
var artPNG []byte

//go:embed softform/icons.txt
var artNames string

//go:embed softform/Quicksand-Bold.ttf
var boldFont []byte

//go:embed softform/Quicksand-Regular.ttf
var bodyFont []byte

var sprite = sync.OnceValue(func() image.Image {
	im, err := png.Decode(bytes.NewReader(artPNG))
	if err != nil {
		panic(err)
	}
	return im
})
var spriteIDs = strings.Fields(artNames)

func softArt(dst *View, id string, x, y, size int) {
	i := slices.Index(spriteIDs, id)
	if i < 0 {
		i = slices.Index(spriteIDs, "video")
	}
	src := rect(i%8*128, i/8*128, 128, 128)
	xd.ApproxBiLinear.Scale(dst.RGBA, rect(x-size/2, y-size/2, size, size), sprite(), src, draw.Over, nil)
}

type faceKey struct {
	size int
	bold bool
}

var faces = map[faceKey]xfont.Face{} // accessed under the pilot painter lock
var softFonts = sync.OnceValue(func() [2]*opentype.Font {
	var fs [2]*opentype.Font
	for i, b := range [][]byte{bodyFont, boldFont} {
		f, e := opentype.Parse(b)
		if e != nil {
			panic(e)
		}
		fs[i] = f
	}
	return fs
})

func softColor(n int) color.RGBA { return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255} }
func label(v *View, x, y, size, width int, bold, center bool, tone int, s string) {
	k := faceKey{size, bold}
	f := faces[k]
	if f == nil {
		var err error
		f, err = opentype.NewFace(softFonts()[choose(bold, 1, 0)], &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: xfont.HintingFull})
		if err != nil {
			panic(err)
		}
		faces[k] = f
	}
	d := xfont.Drawer{Dst: v.RGBA, Face: f, Src: image.NewUniform(softColor(tone))}
	if d.MeasureString(s).Ceil() > width {
		rs := []rune(s)
		for len(rs) > 0 && d.MeasureString(string(rs)+"…").Ceil() > width {
			rs = rs[:len(rs)-1]
		}
		s = string(rs) + "…"
	}
	if center {
		x -= d.MeasureString(s).Round() / 2
	}
	d.Dot = fixed.P(x, y+(f.Metrics().Ascent-f.Metrics().Descent).Round()/2)
	d.DrawString(s)
}
func swatch(id string) int {
	switch id {
	case "recipes", "delivery", "timers", "shopping":
		return softPeach
	case "weather", "cameras", "photos", "clock":
		return softSkyBlue
	case "house", "intercom", "admin":
		return softMint
	case "litter", "reminders", "alarms":
		return softRose
	case "climate", "diagnostics":
		return softAqua
	case "lights":
		return softSun
	}
	return softLavender
}
func softChip(v *View, r image.Rectangle, text, action string, size int, selected bool) {
	v.box(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), r.Dy()/2, choose(selected, violet, 0xefe8f4), 1, false)
	label(v, r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-1, size, r.Dx()-12, true, true, choose(selected, white, softInk), text)
	v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), action)
}

func softCard(v *View, r image.Rectangle, tone int) {
	x, y, w, h := r.Min.X, r.Min.Y, r.Dx(), r.Dy()
	v.box(x+2, y+4, w-2, h-4, 20, 0xbcaace, 1, false)
	v.box(x, y, w-2, h-5, 20, softNav, 1, false)
	v.box(x+1, y+1, w-4, h-7, 19, tone, 1, false)
}

type softCacheEntry struct {
	key  any
	tile *ViewportTile
}

// One generation per functional layer, page and orientation. Immutable results
// may also be held by the already bounded navigation cache.
type softLayerCache [12]softCacheEntry

var sharedHeader [2]softCacheEntry

type softScene struct {
	m     Model
	vp    *Viewport
	cache *softLayerCache
	slot  int
}

func (s *softScene) layer(bounds image.Rectangle, key any, paint func(*View)) {
	entry := &s.cache[s.slot]
	s.slot++
	s.cachedLayer(entry, bounds, key, paint)
}

func (s *softScene) cachedLayer(entry *softCacheEntry, bounds image.Rectangle, key any, paint func(*View)) {
	if entry.tile == nil || entry.tile.Rect != bounds || entry.key != key {
		tile := viewportTile(bounds, paint)
		if interrupted() {
			return
		}
		entry.tile = tile
		entry.key = key
	}
	s.vp.Overlays = append(s.vp.Overlays, ViewportOverlay{entry.tile, 0, math.MaxInt})
}

type softLink struct{ id, name, detail, action string }

func softLinks(m Model, ids []string) []softLink {
	ts := m.tiles()
	list := make([]softLink, 0, len(ids))
	for _, id := range ids {
		name := id
		action := id
		detail := ""
		switch id {
		case "Home", "Apps", "Conversation", "Settings":
		default:
			i := slices.IndexFunc(ts, func(t tile) bool { return t.id == id })
			if i < 0 {
				continue
			}
			t := ts[i]
			name = t.name
			detail = t.status
			if t.enabled {
				action = "soft/open/" + id
			} else {
				action = ""
			}
		}
		if id == "litter" {
			name = "Pets"
		}
		list = append(list, softLink{id, name, detail, action})
	}
	return list
}
func linkKey(links []softLink) string {
	var b strings.Builder
	for _, l := range links {
		for _, part := range []string{l.id, l.name, l.detail, l.action} {
			b.WriteString(part)
			b.WriteByte(0)
		}
	}
	return b.String()
}
func (s *softScene) navigation(w, h int) {
	links := softLinks(s.m, []string{"Home", "Apps", "media", "house", "litter", "calendar-view", "weather"})
	selected := fallback(s.m.Page, "Home")
	s.layer(rect(0, h-100, w, 100), [2]string{selected, linkKey(links)}, func(v *View) {
		v.box(0, h-100, w, 132, 32, softNav, 1, false)
		for i, l := range links {
			step := (w - 28) / len(links)
			x := 14 + i*step
			c := x + step/2
			on := l.id == selected
			fg := white
			if on {
				v.box(x+3, h-89, step-6, 80, 22, softCanvas, 1, false)
				fg = softInk
			}
			softArt(v, l.id, c, h-61, 42)
			label(v, c, h-25, choose(s.m.Portrait, 16, 20), step-7, true, true, fg, l.name)
			v.hit(x, h-98, step, 96, l.action)
		}
	})
}
func (s *softScene) header(w int) {
	m := s.m
	_, count := m.Tools.Inbox.pending("")
	s.cachedLayer(&sharedHeader[choose(m.Portrait, 1, 0)], rect(0, 0, w, 86), [3]int{count, choose(m.Muted, 1, 0), choose(m.Phase != "" && m.Voice && !m.Muted && m.Known, 1, 0)}, func(v *View) {
		v.ring(51, 43, 25, 2, violet)
		v.box(48, 14, 82, 58, 0, softCanvas, 1, false)
		label(v, 44, 43, 29, 100, true, false, softInk, "E V E")
		if m.Phase != "" && m.Voice && !m.Muted && m.Known {
			softChip(v, rect(w-472, 16, 134, 54), "Stop voice", "Cancel voice", 20, true)
		}
		for i, id := range []string{"System", "Conversation", "Notifications", "Microphone", "Settings"} {
			x := w - 292 + i*60
			softArt(v, id, x, 43, 38)
			v.hit(x-28, 12, 56, 62, id)
			if id == "Notifications" && count > 0 {
				v.box(x+10, 16, 12, 12, 6, violet, 1, false)
			}
			if id == "Microphone" && m.Muted {
				v.line(x-15, 59, x+15, 28, 4, red)
			}
		}
	})
}
