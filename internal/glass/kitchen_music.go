package glass

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"time"
)

var shelves = []struct{ label, path string }{
	{"Listen now", "home"}, {"Playlists", "shelf://playlists"}, {"Albums", "shelf://albums"}, {"Artists", "shelf://artists"}, {"Tracks", "shelf://tracks"}, {"Favorites", "favorites"}, {"Radio", "radio"}, {"Providers", ""},
}

func (m Model) MusicOutput() AppPlayer {
	h := m.HouseApps
	if h.Reply != nil {
		for _, p := range h.Reply.Players {
			if p.ID == h.Player {
				return p
			}
		}
	}
	return AppPlayer{}
}

func (m Model) MusicLoad() string {
	h := m.HouseApps
	id := h.Player
	if m.Page != "media" || !m.MusicOutput().MusicAssistant {
		return ""
	}
	switch r := m.Nav.route(); r {
	case "":
		return "app/music-browse/" + id + "/home"
	case "Music library":
		return "app/music-browse/" + id + "/providers"
	case "Music queue":
		return "app/music-queue/" + id
	default:
		if path, ok := strings.CutPrefix(r, "Music folder/"); ok {
			return "app/music-browse/" + id + "/" + path
		}
		if q, ok := strings.CutPrefix(r, "Station results/"); ok {
			return "app/music-browse/" + id + "/stations://query/" + q
		}
		if q, ok := strings.CutPrefix(r, "Music results/"); ok {
			return "app/music-search/" + id + "/" + q
		}
	}
	return ""
}

func (m Model) legacyMusicCount() int {
	r := m.Nav.route()
	if r == "" {
		return choose(m.Portrait, 7, 8)
	}
	if r == "Music library" || strings.HasPrefix(r, "Music folder/shelf://") && !strings.HasSuffix(r, "tracks") {
		return choose(m.Portrait, 9, 10)
	}
	return choose(m.Portrait, 10, 6)
}

func (m *Model) musicAction(a string) (string, bool) {
	h, n := &m.HouseApps, &m.Nav
	open := func(route, title string) (string, bool) {
		if n.Depth == len(n.Stack) {
			// Keep the root reachable even after a long chain of provider folders.
			copy(n.Stack[:], n.Stack[1:])
			copy(n.Offsets[1:], n.Offsets[2:])
			copy(h.MusicTitles[:], h.MusicTitles[1:])
			copy(h.MusicCollections[:], h.MusicCollections[1:])
			copy(h.MusicPages[1:], h.MusicPages[2:])
			n.Depth--
		}
		if route != "" {
			h.MusicTitles[n.Depth] = title
			h.MusicCollections[n.Depth] = MusicItem{}
			n.push(route)
		}
		h.MusicPages[n.Depth] = 0
		h.MusicList, h.Status, h.Draft, h.Shift = nil, "", "", false
		h.MusicEditing = route == "Music search" || route == "Station search"
		return m.MusicLoad(), true
	}
	if i, ok := everydayIndex(a, "shelf/", 0, len(shelves)); ok {
		*n = Navigation{}
		h.MusicCollections = [8]MusicItem{}
		if i == 0 {
			return open("", "")
		}
		if i == 7 {
			return open("Music library", "Providers")
		}
		return open("Music folder/"+shelves[i].path, shelves[i].label)
	}
	switch a {
	case "Music retry":
		return m.MusicLoad(), true
	case "Music playing", "Music queue", "Music search", "Station search", "Music library":
		if n.route() == a {
			if a == "Music search" || a == "Station search" {
				h.MusicEditing = true
			}
			return "", true
		}
		return open(a, strings.TrimPrefix(a, "Music "))
	case "More", "Earlier":
		if (h.MusicList == nil && h.MusicPages[n.Depth] == 0) || m.MusicLoad() == "" {
			return "", false
		}
		n.MusicRemainder = 0
		count := m.musicLayout().count()
		page := &h.MusicPages[n.Depth]
		if a == "More" && h.MusicList == nil {
			return "", true
		}
		if a == "More" {
			if n.Offset+count+m.musicListStart() < len(h.MusicList.MusicItems) {
				n.Offset += count
				return "", true
			}
			if !h.MusicList.MoreMusic {
				return "", true
			}
			if h.MusicList.NextMusicOffset > 0 {
				*page = h.MusicList.NextMusicOffset
			} else {
				*page += 60
			}
		} else {
			if n.Offset > 0 {
				n.Offset = max(0, n.Offset-count)
				return "", true
			}
			if *page == 0 {
				return "", true
			}
			*page -= 60
		}
		n.Offset = 0
		return m.MusicLoad(), true
	}
	if m.MusicSearch() {
		switch a {
		case "Music clear":
			h.Draft = ""
			h.MusicEditing = true
			return "", true
		case "Music edit":
			if h.Draft == "" {
				_, h.Draft, _ = strings.Cut(n.route(), "/")
			}
			h.MusicEditing = true
			return "", true
		case "Music dismiss":
			h.MusicEditing = false
			return "", true
		}
		if k, ok := strings.CutPrefix(a, "key/"); ok && len(k) == 1 && len(h.Draft) < 64 {
			h.Draft += choose(h.Shift, strings.ToUpper(k), k)
			return "", true
		}
		if a == "Send" && strings.TrimSpace(h.Draft) != "" {
			query := strings.TrimSpace(h.Draft)
			station := strings.HasPrefix(n.route(), "Station ")
			route := choose(station, "Station results/", "Music results/") + query
			if n.route() == route {
				h.MusicEditing = false
				return "", true
			}
			if strings.Contains(n.route(), " results/") {
				n.pop()
			}
			return open(route, choose(station, "Radio stations", "Results for "+query))
		}
	}
	if h.MusicList != nil && !h.Busy {
		if i, ok := everydayIndex(a, "music-item/", 0, len(h.MusicList.MusicItems)); ok {
			item := h.MusicList.MusicItems[i]
			if item.ID == "stations://search" {
				return open("Station search", "Search stations")
			}
			switch item.Kind {
			case "album", "artist", "playlist", "folder":
				effect, handled := open("Music folder/"+item.ID, item.Name)
				h.MusicCollections[n.Depth-1] = item
				return effect, handled
			case "queue":
				return "app/music-jump/" + h.Player + "/" + item.ID, true
			default:
				h.MusicPick = item
				return open("Music selection", item.Name)
			}
		}
	}
	return "", false
}

func (m Model) MusicSearch() bool {
	r := m.Nav.route()
	return r == "Music search" || r == "Station search" ||
		strings.HasPrefix(r, "Music results/") || strings.HasPrefix(r, "Station results/")
}

func (m Model) MusicKeyboard() bool { return m.MusicSearch() && m.HouseApps.MusicEditing }

func (v *View) note(x, y, c int) {
	v.line(x-6, y+8, x-6, y-8, 3, c)
	v.line(x-6, y-8, x+10, y-12, 4, c)
	v.line(x+10, y-12, x+10, y+5, 3, c)
	v.box(x-15, y+5, 11, 9, 4, c, 1, false)
	v.box(x+1, y+1, 11, 9, 4, c, 1, false)
}
func (v *View) sleeve(x, y, d int, im *image.RGBA, name string) {
	r := min(d/5, 20)
	v.box(x, y+4, d, d, r, ink, .09, false)
	if im != nil {
		// Crop to the square and preserve the glass at the corners.
		w, h := im.Rect.Dx(), im.Rect.Dy()
		side := min(w, h)
		for j := 0; j < d; j++ {
			inset := 0
			for k := r - min(j, d-1-j); k > 0 && (r-inset)*(r-inset)+k*k > r*r; {
				inset++
			}
			sy := (h-side)/2 + j*side/d
			for i := inset; i < d-inset; i++ {
				v.SetRGBA(x+i, y+j, im.RGBAAt((w-side)/2+i*side/d, sy))
			}
		}
		return
	}
	seed := 0
	for _, ch := range name {
		seed = (seed*31 + int(ch)) % 997
	}
	palette := [...]int{0x6246ea, 0x375d92, 0xb15698, 0x226d80, 0x524488, 0x8f4165}
	v.box(x, y, d, d, r, palette[seed%len(palette)], 1, false)
	for i := 1; i < 5; i++ {
		v.ring(x+d/2, y+d/2, d*(5+i)/21, 2, 0xc4c9f5)
	}
	v.note(x+d/2, y+d/2, white)
}
func (v *View) musicChip(x, y, w int, label, action string, active bool) {
	v.box(x, y, w, 56, 24, choose(active, violet, white), choose(active, .94, .47), false)
	v.text(x+w/2, y+28, 21, choose(active, white, ink), w-16, true, label)
	v.hit(x, y, w, 56, action)
}
func (v *View) arrow(x, y, d, c int) {
	v.line(x-5*d, y-10, x+5*d, y, 3, c)
	v.line(x+5*d, y, x-5*d, y+10, 3, c)
}
func (v *View) kitchenMusic(m Model) bool {
	h, n, p := m.HouseApps, m.Nav, m.MusicOutput()
	if !p.MusicAssistant && p.ID != "" && m.Nav.route() != "Destinations" {
		return false
	}
	w, b := v.Rect.Dx(), v.Rect.Dy()
	port := m.Portrait
	layers.Lock()
	copy(v.Pix, layers.load(layerKey{layout: recordShell, portrait: port, field: dawn}).Pix)
	layers.Unlock()
	r := n.route()
	v.panel(24, 22, 60, 60, 30)
	v.arrow(53, 52, -1, ink)
	v.hit(24, 22, 60, 60, "Back")
	v.aligned(104, 51, 36, ink, 140, true, "Music", true)
	v.musicChip(w-540, 24, 138, "Search", "Music search", r == "Music search")
	v.musicChip(w-392, 24, 118, "Queue", "Music queue", r == "Music queue")
	v.musicChip(w-264, 24, 152, choose(p.Grouped && slices.Contains(p.Controls, "queue"), p.Name+" group", fallback(p.Name, "Devices")), "Destinations", r == "Destinations")
	v.panel(w-94, 22, 68, 60, 30)
	v.line(w-76, 52, w-60, 38, 4, ink)
	v.line(w-60, 38, w-44, 52, 4, ink)
	v.box(w-71, 50, 22, 15, 3, ink, 1, false)
	v.box(w-63, 56, 6, 9, 1, white, 1, false)
	v.hit(w-94, 22, 68, 60, "Home")
	x, y, width := 269, 100, w-293
	if port {
		x, y, width = 24, 246, w-48
	}
	for i, s := range shelves {
		xx, yy, ww := 36, 112+i*69, 201
		if port {
			ww = 181
			xx = 24 + i%4*190
			yy = 103 + i/4*66
		}
		on := r == "" && i == 0 || r == "Music folder/"+s.path || i == 7 && r == "Music library"
		if on || port {
			v.box(xx, yy, ww, 58, 21, choose(on, violet, white), choose(on, .91, .41), false)
		}
		c := choose(on, white, ink)
		if !port {
			v.shelfIcon(xx+29, yy+29, i, choose(on, white, violet))
			v.aligned(xx+56, yy+29, 22, c, ww-62, true, s.label, true)
		} else {
			v.text(xx+ww/2, yy+29, 21, c, ww-12, true, s.label)
		}
		v.hit(xx, yy, ww, 58, "shelf/"+strconv.Itoa(i))
	}
	bottom := b - 132
	active := p.Title != ""
	status := h.Status
	if p.Offline && status == "" {
		status = fallback(h.Reply.MusicProblem, "Speaker unavailable")
	}
	if r == "Destinations" && !p.MusicAssistant {
		active = false
	}
	if r == "Music playing" && active {
		v.fullPlayer(m, p, x, y, width, b-y-28)
	} else {
		if active {
			v.panel(24, b-113, w-48, 93, 32)
			v.sleeve(40, b-102, 70, h.Art, p.Title)
			v.aligned(132, b-80, 25, ink, w-474, true, p.Title, true)
			v.aligned(132, b-51, 19, secondary, w-474, false, fallback(p.Artist, p.Name), true)
			v.hit(24, b-113, w-350, 93, "Music playing")
			v.deck(p, h.Busy, w-180, b-67, false, violet)
		} else {
			v.panel(24, b-112, w-48, 88, 30)
			v.note(68, b-68, violet)
			v.aligned(104, b-68, 22, secondary, w-350, true, choose(p.ID == "", "Connecting to Music Assistant", choose(p.Offline, "Choose an available speaker", "Choose music to play on "+p.Name)), true)
			if play := command(p, h.Busy, "play"); play != "" {
				v.musicChip(w-222, b-96, 177, "Resume", play+"0", true)
			} else {
				v.musicChip(w-222, b-96, 177, "Devices", "Destinations", false)
			}
		}
		switch {
		case r == "Destinations" && h.Reply != nil:
			v.musicRows(m, p, x, y, width, bottom, "Play on", true)
		case r == "Music playing":
			v.text(x+width/2, y+180, 29, ink, width-32, true, choose(status == "Starting playback", status, "Nothing playing"))
			v.musicChip(x+width/2-110, y+245, 220, "Browse music", "shelf/0", true)
		case p.ID == "":
			v.musicChip(x+width/2-120, y+210, 240, "Load speakers", "Reload", true)
		case r == "Music search" || r == "Station search":
			v.musicKeys(h, x, y, width, bottom, choose(r == "Station search", "Station name", "Song, artist, album or playlist"))
		case r == "Music selection":
			v.pick(m, p, x, y, width, bottom)
		default:
			title := "Recently played"
			if n.Depth > 0 {
				title = h.MusicTitles[n.Depth-1]
			}
			if r == "Music queue" {
				title = "Up next"
			}
			if h.MusicList != nil && h.MusicList.Heading != "" {
				title = h.MusicList.Heading
			}
			v.musicRows(m, p, x, y, width, bottom, title, false)
		}
	}
	if status != "" && status != "Loading..." {
		paint := func(dst *View) {
			dst.box(w/2-270, b-176, 540, 54, 23, ink, .95, false)
			dst.text(w/2, b-149, 21, white, 510, true, status)
		}
		if vp := v.viewport; vp != nil {
			vp.Overlays = append(vp.Overlays, ViewportOverlay{
				ViewportTile: viewportTile(image.Rect(w/2-271, b-177, w/2+271, b-121), paint),
				Through:      vp.MaxOffset,
			})
		} else {
			paint(v)
		}
	}
	return true
}
func (v *View) shelfIcon(x, y, i, c int) {
	line := func(a, b, d, e int) { v.line(x+a, y+b, x+d, y+e, 3, c) }
	switch i {
	case 0:
		for j, h := range []int{5, 10, 14, 7, 4} {
			line(j*6-12, -h, j*6-12, h)
		}
	case 1:
		for j := -1; j <= 1; j++ {
			line(-11, j*8, 11, j*8)
		}
	case 2:
		v.ring(x, y, 12, 3, c)
		v.ring(x, y, 4, 2, c)
	case 3:
		v.ring(x, y-6, 6, 3, c)
		line(-11, 11, -6, 4)
		line(-6, 4, 6, 4)
		line(6, 4, 11, 11)
	case 4:
		v.note(x, y, c)
	case 5:
		line(0, 11, -12, -2)
		line(-12, -2, -8, -10)
		line(-8, -10, 0, -5)
		line(0, -5, 8, -10)
		line(8, -10, 12, -2)
		line(12, -2, 0, 11)
	case 6:
		v.ring(x, y, 12, 2, c)
		v.ring(x, y, 7, 2, c)
		line(0, 0, 0, 13)
	case 7:
		for j := 0; j < 4; j++ {
			v.box(x-12+j%2*14, y-12+j/2*14, 10, 10, 3, c, 1, false)
		}
	}
}

func musicTime(seconds int) string {
	stamp := duration(seconds)
	if seconds < 3600 {
		return stamp[3:]
	}
	return stamp
}
func command(p AppPlayer, busy bool, op string) string {
	if busy || p.Offline || !slices.Contains(p.Controls, op) {
		return ""
	}
	return "app/music-control/" + p.ID + "/" + op + "/"
}
func (v *View) deck(p AppPlayer, busy bool, c, y int, full bool, tone int) {
	v.musicTransport(p, c, y, full, choose(full, 46, 35), tone, func(op string) string { return command(p, busy, op) })
}

func (v *View) musicTransport(p AppPlayer, c, y int, full bool, primaryRadius, tone int, actionFor func(string) string) {
	step := choose(full, 107, 92)
	for i, op := range []string{"previous_track", choose(p.State == "playing", "pause", "play"), "next_track"} {
		x := c + (i-1)*step
		action := actionFor(op)
		col := choose(action == "", 0x969bb8, ink)
		if i == 1 {
			r := primaryRadius
			v.box(x-r, y-r, 2*r, 2*r, r, choose(action == "", 0x969bb8, tone), 1, false)
			col = white
		}
		if op == "pause" {
			for _, dx := range []int{-12, 4} {
				v.box(x+dx, y-15, 8, 30, 3, col, 1, false)
			}
		} else {
			d := choose(i == 0, -1, 1)
			for j := 0; j < 24; j++ {
				h := 16 - j*2/3
				v.box(x+d*(j-10), y-h, 1, 2*h, 0, col, 1, false)
			}
			if i != 1 {
				v.line(x+d*14, y-14, x+d*14, y+14, 4, col)
			}
		}
		if action != "" {
			target := choose(i == 1, max(24, primaryRadius), 26)
			v.hit(x-target, y-target, 2*target, 2*target, action+"0")
		}
	}
	if !full {
		return
	}
	for i, op := range []string{"shuffle", "repeat"} {
		x := c + (2*i-1)*204
		on := choose(i == 0, p.Shuffle, p.Repeat == "one" || p.Repeat == "all")
		col := choose(on, tone, secondary)
		if on {
			v.box(x-32, y-32, 64, 64, 28, tone, .13, false)
		}
		for _, d := range []int{-1, 1} {
			if i == 0 {
				v.line(x-17, y-d*10, x-10, y-d*10, 3, col)
				v.line(x-10, y-d*10, x+8, y+d*10, 3, col)
				v.line(x+8, y+d*10, x+17, y+d*10, 3, col)
				v.line(x+11, y+d*10-6, x+17, y+d*10, 3, col)
				v.line(x+11, y+d*10+6, x+17, y+d*10, 3, col)
			} else {
				v.line(x-d*16, y+d*4, x-d*16, y-d*10, 3, col)
				v.line(x-d*16, y-d*10, x+d*12, y-d*10, 3, col)
				v.line(x+d*6, y-d*16, x+d*12, y-d*10, 3, col)
				v.line(x+d*6, y-d*4, x+d*12, y-d*10, 3, col)
			}
		}
		if i == 1 && p.Repeat == "one" {
			v.text(x, y, 16, col, 15, true, "1")
		}
		val := choose(i == 0, choose(p.Shuffle, 0, 1), choose(p.Repeat == "all", 2, choose(p.Repeat == "one", 0, 1)))
		if a := actionFor(op); a != "" {
			v.hit(x-35, y-35, 70, 70, a+strconv.Itoa(val))
		}
	}
}
func (v *View) musicBar(x, y, w, pos, total, tone int, prefix string) {
	pos = min(total, max(pos, 0))
	d := pos * w / max(1, total)
	v.box(x, y-4, w, 8, 4, ink, .14, false)
	if d > 8 {
		v.box(x, y-4, d, 8, 4, tone, 1, false)
	}
	if prefix != "" {
		v.box(x+d-12, y-11, 24, 24, 12, tone, 1, false)
		v.box(x+d-8, y-7, 16, 16, 8, white, 1, false)
		v.sliders[v.sliderCount] = houseSlider{Rectangle: rect(x, y-28, w+1, 56), step: 1, steps: total}
		v.musicSliders[v.sliderCount] = prefix
		v.sliderCount++
	}
}
func (v *View) fullPlayer(m Model, p AppPlayer, x, y, w, h int) {
	a := m.HouseApps
	tone := violet
	if a.Art != nil {
		tone = CoverAccent(a.Art)
	}
	v.panel(x, y, w, h, 36)
	d, ax, ay, c, t := 406, x+28, y+95, x+710, y+91
	if m.Portrait {
		d, ax, ay, c, t = 420, x+(w-420)/2, y+26, x+w/2, y+484
	}
	v.box(ax-9, ay-9, d+18, d+18, 28, tone, .17, false)
	v.sleeve(ax, ay, d, a.Art, p.Title)
	state := map[string]string{"playing": "Now playing", "paused": "Paused", "idle": "Stopped", "buffering": "Buffering"}[p.State]
	v.text(c, t, 21, tone, 470, true, fallback(state, "Connecting")+"   /   "+p.Name)
	v.text(c, t+63, 44, ink, 484, true, p.Title)
	v.text(c, t+114, 28, ink, 470, false, p.Artist)
	v.text(c, t+150, 21, secondary, 470, false, p.Album)
	pos := p.Position
	if at, err := time.Parse(time.RFC3339, p.At); err == nil && p.State == "playing" {
		pos += max(0, int(v.lastDraw.Sub(at).Seconds()))
	}
	if p.Duration > 0 {
		pos = min(pos, p.Duration)
		v.musicBar(c-224, t+208, 448, pos, p.Duration, tone, command(p, a.Busy, "seek"))
		v.text(c-194, t+244, 19, secondary, 90, true, musicTime(pos))
		v.text(c+193, t+244, 19, secondary, 90, true, "-"+musicTime(p.Duration-pos))
	} else {
		v.text(c, t+212, 22, tone, 450, true, "Live audio")
	}
	v.deck(p, a.Busy, c, t+318, true, tone)
	if p.Volume >= 0 {
		yy := t + 422
		v.box(c-219, yy-6, 9, 12, 2, tone, 1, false)
		for i := 0; i < 10; i++ {
			v.line(c-210+i, yy-5-i, c-210+i, yy+5+i, 1, tone)
		}
		v.musicBar(c-176, yy, 330, p.Volume, 100, tone, command(p, a.Busy, "volume"))
		v.text(c+202, yy, 21, tone, 72, true, strconv.Itoa(p.Volume)+"%")
	}
	if !slices.Contains(p.Controls, "queue") {
		v.text(c, t+476, 19, secondary, 475, true, "Group controls unavailable")
	}
}
func enqueue(p AppPlayer, h HouseApps, id string, mode int) string {
	if p.Offline || h.Busy || !slices.Contains(p.Controls, "browse") || mode != 0 && !slices.Contains(p.Controls, "queue") {
		return ""
	}
	return "app/music-enqueue/" + p.ID + "/" + strconv.Itoa(mode) + "/" + id
}
func (v *View) pick(m Model, p AppPlayer, x, y, w, end int) {
	h := m.HouseApps
	it := h.MusicPick
	v.panel(x, y, w, end-y, 32)
	c, t := x+702, y+106
	if m.Portrait {
		c, t = x+w/2, y+476
	}
	v.sleeve(choose(m.Portrait, c-196, x+42), choose(m.Portrait, y+34, y+87), 392, it.Image, it.Name)
	v.text(c, t, 37, ink, 448, true, it.Name)
	v.text(c, t+49, 24, secondary, 448, false, fallback(it.Detail, it.Kind))
	for i, label := range []string{"Play now", "Play next", "Add to queue"} {
		if a := enqueue(p, h, it.ID, i); a != "" {
			v.musicChip(c-156, t+112+i*79, 312, label, a, i == 0)
		}
	}
	if !slices.Contains(p.Controls, "queue") {
		message := "Select a local queue to add tracks"
		if p.Grouped && p.ID == "kitchen" {
			message = "Play now leaves the group on Kitchen only"
		}
		v.text(c, t+230, 20, secondary, 451, true, message)
	}
}
func (v *View) musicKeys(h HouseApps, x, y, w, end int, prompt string) {
	v.panel(x, y, w, end-y, 35)
	c := x + w/2
	step := min(88, (w-32)/10)
	dy := choose(w < 800, 106, 79)
	top := y + (end-y-5*dy-100)/2
	v.box(x+32, top, w-64, 78, 28, white, .7, false)
	v.ring(x+74, top+35, 13, 4, violet)
	v.line(x+84, top+45, x+97, top+58, 4, violet)
	v.aligned(x+120, top+39, 29, ink, w-165, false, fallback(h.Draft, prompt), true)
	top += 105
	for i, row := range []string{"1234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm'-"} {
		for j, ch := range row {
			xx, yy := c-step*len(row)/2+j*step, top+i*dy
			v.box(xx, yy, step-7, dy-10, 18, white, .71, false)
			v.text(xx+(step-7)/2, yy+(dy-10)/2, 29, ink, 50, true, choose(h.Shift, strings.ToUpper(string(ch)), string(ch)))
			v.hit(xx, yy, step-4, dy-5, "key/"+string(ch))
		}
	}
	for i, k := range []string{"Shift", "Space", "Erase", "Search"} {
		v.musicChip(c-5*step+i*step*5/2, top+4*dy, step*5/2-7, k, []string{"Shift", "key/ ", "Erase", "Send"}[i], i == 3 || i == 0 && h.Shift)
	}
}

func (v *View) musicRows(m Model, p AppPlayer, x, y, w, end int, title string, devices bool) {
	h, n := m.HouseApps, m.Nav
	list := h.MusicList
	count := m.legacyMusicCount()
	r := n.route()
	if devices {
		list = &AppReply{}
		for _, out := range h.Reply.Players {
			list.MusicItems = append(list.MusicItems, MusicItem{Name: out.Name, ID: out.ID, Kind: "speaker", Detail: choose(out.Offline, "Offline", choose(out.MusicAssistant, "Music Assistant", "Home Assistant")), Current: p.ID == out.ID})
		}
		count = 4
	}
	v.panel(x, y, w, end-y, 32)
	v.aligned(x+26, y+41, 33, ink, w-380, true, title, true)
	if path, ok := strings.CutPrefix(r, "Music folder/"); ok && (strings.Contains(path, "://album/") || strings.Contains(path, "://playlist/")) {
		if a := enqueue(p, h, path, 0); a != "" {
			v.musicChip(x+w-356, y+13, 140, "Play all", a, true)
		}
	}
	if list == nil || len(list.MusicItems) == 0 {
		msg := "Loading music..."
		if list != nil {
			msg = fallback(list.Problem, choose(r == "Music queue", "Your queue is empty", "No music found"))
		}
		if h.Status != "" {
			msg = h.Status
		}
		if r == "Music queue" && !slices.Contains(p.Controls, "queue") {
			msg = "No authorized queue on " + p.Name
		}
		v.shelfIcon(x+w/2, y+181, 4, violet)
		v.text(x+w/2, y+237, 26, secondary, w-65, true, msg)
		if h.MusicPages[n.Depth] > 0 {
			v.musicChip(x+w/2-80, y+285, 160, "Previous", "Earlier", true)
		} else if r == "" {
			v.musicChip(x+w/2-110, y+285, 220, "Browse providers", "shelf/7", true)
		} else {
			v.musicChip(x+w/2-80, y+285, 160, "Refresh", "Music retry", true)
		}
		return
	}
	items := list.MusicItems

	start := min(n.Offset, len(items)-1)
	last := min(start+count, len(items))
	if start > 0 || last < len(items) || list.MoreMusic || h.MusicPages[n.Depth] > 0 {
		for i, a := range []string{"Earlier", "More"} {
			xx := x + w - 130 + i*72
			if i == 0 && start == 0 && h.MusicPages[n.Depth] == 0 || i == 1 && last == len(items) && !list.MoreMusic {
				continue
			}
			v.box(xx-28, y+13, 56, 56, 26, white, .64, false)
			v.arrow(xx, y+41, 2*i-1, violet)
			v.hit(xx-30, y+11, 60, 60, a)
		}
	}
	v.musicRowContents(m, p, x, y, w, end, devices, items, start, last, count)
}

func (v *View) musicRowContents(m Model, p AppPlayer, x, y, w, end int, devices bool, items []MusicItem, start, last, count int) {
	h, n := m.HouseApps, m.Nav
	r := n.route()
	grid := r == "" || count == choose(m.Portrait, 9, 10)
	cols := choose(m.Portrait, 3, 5)
	if r != "" && !devices {
		original := v.RGBA
		v.RGBA = original.SubImage(image.Rect(x, y+78, x+w, end-10)).(*image.RGBA)
		defer func() { v.RGBA = original }()
		if n.MusicRemainder > 0 {
			last = min(last+choose(grid, cols, 1), len(items))
		}
	}
	for j, it := range items[start:last] {
		act := "music-item/" + strconv.Itoa(start+j)
		if devices {
			act = "player/" + it.ID
		}
		if grid {
			cw, ch := (w-30)/cols, (end-y-80)/choose(m.Portrait, 3, 2)
			d := min(cw-22, ch-65)
			if r == "" && j == 0 {
				span := 3*cw - 18
				xx, yy := x+24, y+80
				tone := choose(it.Image != nil, CoverAccent(it.Image), violet)
				v.box(xx, yy, span, ch-14, 26, tone, .91, false)
				side := ch - 42
				v.sleeve(xx+14, yy+14, side, it.Image, it.Name)
				tx := xx + side + 36
				limit := span - side - 56
				v.aligned(tx, yy+39, 18, white, limit, true, strings.ToUpper(it.Kind), true)
				v.aligned(tx, yy+82, 32, white, limit, true, it.Name, true)
				v.aligned(tx, yy+119, 22, white, limit, false, it.Detail, true)
				if play := enqueue(p, h, it.ID, 0); play != "" {
					v.box(tx, yy+ch-90, 128, 56, 26, white, .98, false)
					for k := range 17 {
						v.line(tx+24+k, yy+ch-73+k*2/3, tx+24+k, yy+ch-51-k*2/3, 1, tone)
					}
					v.text(tx+79, yy+ch-62, 22, tone, 72, true, "Play")
					v.hit(tx, yy+ch-90, 128, 56, play)
				}
				v.hit(xx, yy, span, ch-14, act)
				continue
			}
			if r == "" {
				j += 2
			}
			xx, yy := x+15+j%cols*cw, y+80+j/cols*ch-n.MusicRemainder
			v.musicTile(it, act, xx, yy, cw, ch, d)
			continue
		}
		ch := (end - y - 88) / count
		yy := y + 78 + j*ch - n.MusicRemainder
		v.musicListRow(h, p, it, act, x, yy, w, ch, devices, j > 0)
	}
}

func (v *View) musicTile(it MusicItem, act string, x, y, w, h, d int) {
	v.sleeve(x+(w-d)/2, y, d, it.Image, it.Name)
	v.text(x+w/2, y+d+23, 21, ink, w-14, true, it.Name)
	v.text(x+w/2, y+d+47, 17, secondary, w-14, false, fallback(it.Detail, it.Kind))
	v.hit(x, y, w, h, act)
}

func (v *View) musicListRow(h HouseApps, p AppPlayer, it MusicItem, act string, x, yy, w, ch int, devices, divider bool) {
	detail := fallback(it.Detail, it.Kind)
	d := min(68, ch-10)
	if it.Current {
		v.box(x+12, yy, w-24, ch-2, 20, violet, .14, false)
	} else if divider {
		v.box(x+106, yy, w-140, 1, 0, ink, .12, false)
	}
	if devices {
		v.shelfIcon(x+55, yy+ch/2, 6, violet)
	} else {
		v.sleeve(x+24, yy+4, d, it.Image, it.Name)
	}
	if it.Current {
		detail = choose(devices, "Selected", "Now playing") + "   /   " + detail
	}
	v.aligned(x+106, yy+ch/2-13, 23, ink, w-332, true, it.Name, true)
	v.aligned(x+106, yy+ch/2+15, 18, secondary, w-332, false, detail, true)
	tag := it.Kind
	if tag == "queue" {
		tag = ""
	}
	if it.Seconds > 0 {
		tag += "   " + musicTime(it.Seconds)
	}
	if devices {
		tag = ""
	}
	v.text(x+w-144, yy+ch/2, 18, secondary, 152, true, tag)
	if it.Kind == "queue" && !it.Current && !h.Busy && slices.Contains(p.Controls, "queue") {
		v.box(x+w-71, yy+ch/2-23, 46, 46, 23, white, .6, false)
		v.line(x+w-58, yy+ch/2, x+w-38, yy+ch/2, 3, secondary)
		v.hit(x+w-81, yy, 64, ch, "app/music-remove/"+p.ID+"/"+it.ID)
	} else if a := enqueue(p, h, it.ID, 2); a != "" && it.Kind == "track" {
		v.box(x+w-71, yy+ch/2-23, 46, 46, 23, white, .6, false)
		v.text(x+w-48, yy+ch/2, 34, violet, 45, true, "+")
		v.hit(x+w-81, yy, 64, ch, a)
	} else {
		v.arrow(x+w-48, yy+ch/2, 1, violet)
	}
	v.hit(x+14, yy, w-28, ch, act)
}

func (m Model) MusicWindow() (int, int) {
	if m.HouseApps.MusicList == nil {
		return 0, 0
	}
	end := len(m.HouseApps.MusicList.MusicItems)
	layout := m.musicLayout()
	start := m.Nav.Offset + m.musicListStart()
	if m.Nav.Offset == 0 {
		start = 0 // Fetch the featured item's artwork along with the first shelf.
	}
	return min(end, start), min(end, start+layout.count()+2*layout.columns+1)
}

func (m Model) musicListStart() int {
	return choose(m.Nav.route() == "" && m.HouseApps.MusicList != nil && len(m.HouseApps.MusicList.MusicItems) > 0, 1, 0)
}

// LayeredMusic reports whether the native Music projection has a scrolling
// list. Special presentations (including calls and alerts) keep their own UI.
func (m Model) LayeredMusic() bool {
	if !m.KitchenMusic() || m.Line.busy() || m.alerting() || m.Nav.Result != "" {
		return false
	}
	list := m.HouseApps.MusicList
	return list != nil && len(list.MusicItems) > 0 && m.MusicLoad() != ""
}

func (m Model) musicScrollGeometry() (row, columns, limit int) {
	l := m.musicLayout()
	return l.row, l.columns, l.limit(len(m.HouseApps.MusicList.MusicItems) - m.musicListStart())
}

func (m Model) MusicPosition() int {
	if !m.LayeredMusic() {
		return 0
	}
	row, columns, limit := m.musicScrollGeometry()
	return min(limit, max(0, m.Nav.Offset/columns*row+m.Nav.MusicRemainder))
}

// ScrollMusic moves within the loaded catalog in logical pixels.
func (m *Model) ScrollMusic(delta int) bool {
	if !m.LayeredMusic() {
		return false
	}
	row, columns, limit := m.musicScrollGeometry()
	position := min(limit, max(0, m.MusicPosition()+delta))
	m.Nav.Offset, m.Nav.MusicRemainder = position/row*columns, position%row
	return true
}

// KitchenMusic is the native Music presentation, including authorized HA outputs.
func (m Model) KitchenMusic() bool {
	return m.Page == "media" && m.Prefs.Native && !m.Media.Enabled
}

type musicLayout struct {
	list         image.Rectangle
	row, columns int
}

func (l musicLayout) count() int {
	return max(1, l.list.Dy()/l.row) * l.columns
}

func (l musicLayout) limit(items int) int {
	rows := (items + l.columns - 1) / l.columns
	if l.columns > 1 {
		return max(0, rows*l.row-l.list.Dy())
	}
	return max(0, (rows-l.count()/l.columns)*l.row)
}

func (m Model) musicCollection() bool {
	path, folder := strings.CutPrefix(m.Nav.route(), "Music folder/")
	return folder && (strings.Contains(path, "://album/") || strings.Contains(path, "://playlist/") ||
		m.Nav.Depth > 0 && (m.HouseApps.MusicCollections[m.Nav.Depth-1].Kind == "album" || m.HouseApps.MusicCollections[m.Nav.Depth-1].Kind == "playlist"))
}

func (m *Model) MusicCollectionCover() *MusicItem {
	if m.musicCollection() && m.Nav.Depth > 0 {
		return &m.HouseApps.MusicCollections[m.Nav.Depth-1]
	}
	return nil
}

func (m Model) musicLayout() musicLayout {
	p, route := m.Portrait, m.Nav.route()
	x, width, end := choose(p, 28, 32), choose(p, 744, 1216), choose(p, 1068, 602)
	l := musicLayout{list: rect(x, 222, width, end-222), row: 80, columns: 1}
	switch {
	case route == "":
		l.list = rect(668, 270, 580, 332)
		if p {
			l = musicLayout{list: rect(28, 584, 744, 484), row: 80, columns: 1}
		}
	case route == "Music queue" || route == "Destinations" || route == "Playback device":
		l.list.Min.Y = 250
	case m.musicCollection():
		l.list = rect(388, 158, 860, 444)
		if p {
			l.list = rect(28, 428, 744, 640)
		}
	case m.MusicSearch():
		l.list.Min.Y = 282
		if m.MusicKeyboard() {
			l.list.Min.Y = 222
			l.list.Max.Y = choose(p, 552, 322)
		}
	case route == "Music library" || strings.HasPrefix(route, "Music folder/shelf://") && !strings.HasSuffix(route, "tracks"):
		l.columns, l.row = choose(p, 2, 4), choose(p, 231, 204)
	}
	return l
}
