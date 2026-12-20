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

//go:embed softform/DejaVuSansCondensed-Bold.ttf
var boldFont []byte

//go:embed softform/Quicksand-Bold.ttf
var uiBold []byte

//go:embed softform/Quicksand-Medium.ttf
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
	if id == "memory" {
		id = "research"
	}
	i := slices.Index(spriteIDs, id)
	if i < 0 {
		i = slices.Index(spriteIDs, "video")
	}
	src := rect(i%8*128, i/8*128, 128, 128)
	xd.ApproxBiLinear.Scale(dst.RGBA, rect(x-size/2, y-size/2, size, size), sprite(), src, draw.Over, nil)
}

// Navigation uses the same silhouettes at small sizes. Lift dark contours off
// the violet surface, or tint them violet on the light selection pill.
type navSpriteKey struct {
	id       string
	selected bool
}

var navSprites = map[navSpriteKey]*image.RGBA{}

func softNavArt(v *View, id string, x, y, size int, selected bool) {
	key := navSpriteKey{id, selected}
	icon := navSprites[key]
	if icon == nil {
		icon = image.NewRGBA(rect(0, 0, 48, 48))
		dst := View{canvas: canvas{icon}}
		softArt(&dst, id, 24, 24, 48)
		for i := 0; i < len(icon.Pix); i += 4 {
			px := icon.Pix[i : i+4]
			if px[3] == 0 {
				continue
			}
			if int(px[0])*255 < 115*int(px[3]) {
				tone := softColor(choose(selected, 0x5334c7, 0xfff6ff))
				for j, c := range []uint8{tone.R, tone.G, tone.B} {
					px[j] = uint8(int(c) * int(px[3]) / 255)
				}
			} else if !selected {
				px[0], px[1], px[2] = uint8(int(px[3])*164/255), uint8(int(px[3])*145/255), uint8(int(px[3])*204/255)
			}
		}
		navSprites[key] = icon
	}
	xd.ApproxBiLinear.Scale(v.RGBA, rect(x-size/2, y-size/2, size, size), icon, icon.Rect, draw.Over, nil)
}

type faceKey struct {
	size int
	bold bool
}

var faces = map[faceKey]xfont.Face{} // accessed under the pilot painter lock
var softFonts = sync.OnceValue(func() [3]*opentype.Font {
	var fs [3]*opentype.Font
	for i, b := range [][]byte{bodyFont, boldFont, uiBold} {
		f, e := opentype.Parse(b)
		if e != nil {
			panic(e)
		}
		fs[i] = f
	}
	return fs
})

func softColor(n int) color.RGBA { return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255} }
func softFace(size int, bold bool) xfont.Face {
	k := faceKey{size, bold}
	f := faces[k]
	if f == nil {
		var err error
		fonts := softFonts()
		face := fonts[0]
		if bold {
			// Condensed display type leaves room for long titles. Small controls
			// use the wider, more open counters of the UI bold.
			face = choose(size <= 25, fonts[2], fonts[1])
		}
		f, err = opentype.NewFace(face, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: xfont.HintingFull})
		if err != nil {
			panic(err)
		}
		faces[k] = f
	}
	return f
}

// Split short card text using the same glyph advances used to paint it.
func softWrap(text string, size, width int, bold bool) (string, string) {
	text = strings.TrimSpace(text)
	line, rest, _ := strings.Cut(text, "\n")
	f := softFace(size, bold)
	if softWidth(f, line) <= width {
		return line, rest
	}
	// Break at whitespace when possible and inside a single long token when
	// needed. The remaining text keeps its explicit paragraph breaks.
	end := softPrefix(f, line, "", width)
	head := strings.TrimRight(line[:end], " ")
	if i := strings.LastIndexByte(head, ' '); i > 0 && end < len(line) && line[end] != ' ' && line[end-1] != ' ' {
		end = i
	}
	return strings.TrimSpace(line[:end]), strings.TrimSpace(text[end:])
}

func softWidth(f xfont.Face, text string) int {
	b, advance := xfont.BoundString(f, text)
	return max(advance, b.Max.X).Ceil() - min(0, b.Min.X).Floor()
}

func softPrefix(f xfont.Face, text, suffix string, width int) int {
	last := 0
	for i := range text {
		if softWidth(f, text[:i]+suffix) > width {
			return last
		}
		last = i
	}
	if softWidth(f, text+suffix) <= width {
		return len(text)
	}
	return last
}

func softLines(v *View, x, y, size, width, tone int, text string) {
	first, rest := softWrap(text, size, width, false)
	label(v, x, y, size, width, false, false, tone, first)
	if rest != "" {
		label(v, x, y+size+5, size, width, false, false, tone, rest)
	}
}

// softParagraph wraps to the available width and ellipsizes only its last
// visible line. The rectangle also clips the actual glyph ink vertically.
func softParagraph(v *View, r image.Rectangle, size, tone int, bold bool, text string) {
	clip := r.Intersect(v.Rect)
	if clip.Empty() {
		return
	}
	dst := View{canvas: canvas{v.RGBA.SubImage(clip).(*image.RGBA)}}
	step := size + 5
	for y := r.Min.Y + size/2; y+size/2 <= r.Max.Y && text != ""; y += step {
		line, rest := text, ""
		if y+step+size/2 <= r.Max.Y {
			line, rest = softWrap(text, size, r.Dx(), bold)
		}
		label(&dst, r.Min.X, y, size, r.Dx(), bold, false, tone, line)
		text = rest
	}
}
func label(v *View, x, y, size, width int, bold, center bool, tone int, s string) {
	f := softFace(size, bold)
	if width < 1 || s == "" {
		return
	}
	if first, _, split := strings.Cut(s, "\n"); split {
		s = first + "…"
	}
	if softWidth(f, s) > width {
		if softWidth(f, "…") > width {
			return
		}
		s = strings.TrimRight(s[:softPrefix(f, s, "…", width)], " ") + "…"
	}
	left := x
	if center {
		left -= width / 2
		x -= softWidth(f, s) / 2
	}
	b, _ := xfont.BoundString(f, s)
	x -= min(0, b.Min.X.Floor())
	clip := image.Rect(left, v.Rect.Min.Y, left+width, v.Rect.Max.Y).Intersect(v.Rect)
	d := xfont.Drawer{Dst: v.RGBA.SubImage(clip).(*image.RGBA), Face: f, Src: image.NewUniform(softColor(tone))}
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
	v.box(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), r.Dy()/2, choose(selected, 0x4932c7, 0xd5c4e3), 1, false)
	v.box(r.Min.X+2, r.Min.Y+2, r.Dx()-4, r.Dy()-5, r.Dy()/2-2, choose(selected, violet, 0xf2eaf6), 1, false)
	label(v, r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-1, size, r.Dx()-12, true, true, choose(selected, white, softInk), text)
	v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), action)
}

func softCard(v *View, r image.Rectangle, tone int) {
	x, y, w, h := r.Min.X, r.Min.Y, r.Dx(), r.Dy()
	accent := 0x976ac9
	switch tone {
	case softPeach:
		accent = 0xce8548
	case softRose:
		accent = 0xcb6596
	case softSkyBlue, softAqua:
		accent = 0x6489c4
	case softMint:
		accent = 0x5d9e83
	}
	v.box(x+5, y+6, w-5, h-6, 26, accent, 1, false)
	v.box(x, y, w-5, h-6, 26, 0x4b3859, 1, false)
	// The worker bakes the rounded gradient into the existing tile texture.
	face := rect(x+2, y+2, w-9, h-10)
	top := col(tone).mix(col(white), .28)
	bottom := col(tone).mix(col(accent), .15)
	radius := min(24., float64(min(face.Dx(), face.Dy()))/2)
	clip := face.Intersect(v.Rect)
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		row := y - face.Min.Y
		dy := max(0., radius-float64(min(row, face.Dy()-1-row))-.5)
		inset := radius - math.Sqrt(radius*radius-dy*dy)
		whole := int(math.Ceil(inset))
		shade := top.mix(bottom, float64(row)/float64(max(1, face.Dy()-1)))
		left, right := face.Min.X+whole, face.Max.X-whole
		start, end := max(left, clip.Min.X), min(right, clip.Max.X)
		pixel := [4]byte{byte(shade.r), byte(shade.g), byte(shade.b), 255}
		for i, last := v.PixOffset(start, y), v.PixOffset(end, y); i < last; i += 4 {
			copy(v.Pix[i:i+4], pixel[:])
		}
		if whole > 0 {
			coverage := float64(whole) - inset
			v.blend(left-1, y, shade, coverage)
			v.blend(right, y, shade, coverage)
		}
	}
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
			// Music's frame omits daily data, while the live model still
			// verifies that Weather is available when the dock is tapped.
			if id == "weather" && (m.KitchenMusic() || m.KitchenContent()) && m.Day == nil {
				list = append(list, softLink{id, "Weather", "", "soft/open/weather"})
				continue
			}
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
	p := s.m.Portrait
	inset, height := choose(p, 20, 24), choose(p, 90, 76)
	bar := rect(inset, h-20-height, w-2*inset, height)
	s.layer(bar, [2]string{selected, linkKey(links)}, func(v *View) {
		v.box(bar.Min.X, bar.Min.Y, bar.Dx(), height, 28, 0x443563, 1, false)
		for i, l := range links {
			x := bar.Min.X + 8 + i*(bar.Dx()-16)/len(links)
			right := bar.Min.X + 8 + (i+1)*(bar.Dx()-16)/len(links)
			c, cy := (x+right)/2, bar.Min.Y+height/2
			fg := white
			if l.id == selected {
				v.box(x+4, bar.Min.Y+5, right-x-8, height-10, 22, 0xfffbf6, 1, false)
				fg = 0x5133c9
			}
			softNavArt(v, l.id, c, cy-13, choose(p, 40, 44), l.id == selected)
			size := choose(p, 18, 20)
			if p && l.id == "house" {
				size = 17
			}
			label(v, c, cy+20, size, right-x-2, true, true, fg, l.name)
			v.hit(x, bar.Min.Y, right-x, height, l.action)
		}
	})
}
func (s *softScene) header(w int) {
	m := s.m
	_, count := m.Tools.Inbox.pending("")
	voiceStop := !m.SoftformApp() && !m.KitchenMusic() && !m.KitchenHouse() && !m.KitchenContent() && !m.KitchenPetsWeather() && !m.KitchenCalendar() && !m.KitchenCommunication() && !m.KitchenTime() && !m.KitchenDevice() && !m.KitchenSecondary() && m.Phase != "" && m.Voice && !m.Muted && m.Known
	page := ""
	if m.SoftformApp() {
		page = m.Page
	} else if m.KitchenMusic() {
		page = "media"
	} else if m.KitchenHouse() {
		page = "house"
	} else if m.KitchenContent() {
		page = m.Page
	} else if m.KitchenPetsWeather() {
		page = choose(m.Page == "litter", "Pets", "Weather")
	} else if m.KitchenCalendar() {
		page = choose(m.Page == "calendar-view", "Calendar", "Agenda")
	} else if m.KitchenCommunication() {
		page = choose(m.Page == "cameras", "Cameras", "Intercom")
	} else if m.KitchenTime() {
		page = appTimeTitle(m.Page)
	} else if m.KitchenDevice() {
		page = choose(m.Page == "diagnostics", "Diagnostics", m.Page)
	} else if m.KitchenAnnouncementDetail() {
		page = "Intercom"
	} else if m.KitchenSecondary() {
		page = m.Page
		if m.KitchenMemory() {
			page = "Memory"
		}
		if m.KitchenReminders() {
			page = "Reminders"
		} else if m.Page == "admin" {
			page = "Administration"
		}
	}
	key := struct {
		count       int
		muted, stop bool
		page        string
	}{count, m.Muted, voiceStop, page}
	entry := &sharedHeader[choose(m.Portrait, 1, 0)]
	if page != "" {
		entry = &s.cache[s.slot]
		s.slot++
	}
	s.cachedLayer(entry, rect(0, 0, w, 86), key, func(v *View) {
		v.ring(59, 50, 29, 3, violet)
		v.box(57, 18, 100, 64, 0, softCanvas, 1, false)
		label(v, 48, 49, 32, 100, true, false, softInk, "E V E")
		if voiceStop {
			softChip(v, rect(w-512, 23, 154, 55), "Stop voice", "Cancel voice", 20, true)
		}
		if page != "" {
			softChip(v, rect(147, 23, 80, 54), "‹ Back", "Back", 19, false)
			if page != "media" && page != "house" && !m.KitchenContent() {
				label(v, 240, 49, choose(m.Portrait, choose(page == "Administration", 24, 29), 32), w-598, true, false, softInk, page)
			}
		}
		for i, id := range []string{"System", "Conversation", "Notifications", "Microphone", "Settings"} {
			x := w - 324 + i*68
			if id == page {
				v.box(x-26, 23, 52, 54, 18, softLavender, 1, false)
			}
			softArt(v, id, x, 50, 48)
			v.hit(x-30, 19, 60, 62, id)
			if id == "Notifications" && count > 0 {
				v.box(x+12, 24, 13, 13, 7, violet, 1, false)
			}
			if id == "Microphone" && m.Muted {
				v.line(x-17, 68, x+17, 32, 4, red)
			}
		}
	})
}

func softSolidCard(v *View, r image.Rectangle, tone int) {
	x, y, w, h := r.Min.X, r.Min.Y, r.Dx(), r.Dy()
	v.solidRounded(rect(x+3, y+4, w-3, h-4), 22, 0xc4b4cc)
	v.solidRounded(rect(x, y, w-3, h-4), 22, 0x594467)
	v.solidRounded(rect(x+2, y+2, w-7, h-8), 20, tone)
}

// Softform tiles use offset RGBA rectangles, where the legacy box painter
// evaluates the rounded distance per pixel. Fill the large straight span
// at once and calculate one inset for each pair of curved scanlines.
func (v *View) solidRounded(r image.Rectangle, radius, tone int) {
	d := min(radius, min(r.Dx(), r.Dy())/2)
	if r.Empty() {
		return
	}
	fill := image.NewUniform(softColor(tone))
	middle := image.Rect(r.Min.X, r.Min.Y+d, r.Max.X, r.Max.Y-d)
	draw.Draw(v.RGBA, middle, fill, image.Point{}, draw.Src)
	for i := 0; i < d; i++ {
		dy := float64(d-i) - .5
		edge := float64(d) - math.Sqrt(float64(d*d)-dy*dy)
		inset := int(math.Ceil(edge))
		for _, y := range []int{r.Min.Y + i, r.Max.Y - 1 - i} {
			draw.Draw(v.RGBA, rect(r.Min.X+inset, y, r.Dx()-2*inset, 1), fill, image.Point{}, draw.Src)
			v.blend(r.Min.X+inset-1, y, col(tone), float64(inset)-edge)
			v.blend(r.Max.X-inset, y, col(tone), float64(inset)-edge)
		}
	}
}
