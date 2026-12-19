//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (s *softScene) music(root *View, now time.Time) {
	m, p := s.m, s.m.MusicOutput()
	port, route := m.Portrait, m.Nav.route()
	x, width := choose(port, 28, 32), choose(port, 744, 1216)
	l := m.musicLayout()
	title := "Music"
	switch {
	case route == "Music playing":
		title = "Now playing"
	case route == "Music queue":
		title = "Queue"
	case route == "Destinations":
		title = "Play on"
	case route == "Playback device":
		title = "Playback source"
	case route == "Music search" || strings.HasPrefix(route, "Music results/"):
		title = "Search"
	case route == "Station search" || strings.HasPrefix(route, "Station results/"):
		title = "Radio search"
	case route == "Music selection":
		title = "Track details"
	case m.musicCollection():
		title = choose(m.HouseApps.MusicCollections[m.Nav.Depth-1].Kind == "playlist" || strings.Contains(route, "://playlist/"), "Playlist", "Album")
	case route != "":
		title = "Library"
	}
	s.layer(rect(x, 98, width, 62), [3]any{title, route, p.MusicAssistant}, func(v *View) {
		actions := []softLink{{name: "Search", action: "Music search"}, {name: "Queue", action: "Music queue"}, {name: "Play on", action: "Destinations"}}
		if !p.MusicAssistant && p.ID != "" {
			actions = actions[2:]
		}
		if route == "Destinations" {
			actions = slices.DeleteFunc(actions, func(l softLink) bool { return l.action == "Destinations" })
		}
		label(v, x, 125, 48, width-len(actions)*118-16, true, false, softInk, title)
		for i, a := range actions {
			left := x + width - (len(actions)-i)*118
			softChip(v, rect(left, 104, 110, 52), a.name, a.action, 21, a.action == route)
		}
	})

	if route == "Music playing" || route == "" && !p.MusicAssistant && p.ID != "" {
		s.musicPlaying(root, now)
		return
	}

	mini := rect(x, choose(port, 1078, 612), width, 76)
	if route == "" && !port {
		s.musicPlayerCard(rect(880, 236, 368, 452))
	} else {
		s.musicMini(mini)
	}

	switch {
	case route == "Music search" || route == "Station search":
		s.musicKeyboard(rect(x, 166, width, mini.Min.Y-182))
		return
	case route == "Music selection":
		s.musicCollectionCard(rect(x, 176, width, mini.Min.Y-192), m.HouseApps.MusicPick, "", true)
		return
	case route == "Destinations", route == "Playback device":
		s.musicCurrent(rect(x, 176, width, 108), route)
		s.musicDestinations(l, route)
		return
	case route == "Music queue":
		s.musicCurrent(rect(x, 176, width, 108), route)
	case m.musicCollection():
		collection := m.HouseApps.MusicCollections[m.Nav.Depth-1]
		collection.Name = fallback(collection.Name, m.HouseApps.MusicTitles[m.Nav.Depth-1])
		path, _ := strings.CutPrefix(route, "Music folder/")
		s.musicCollectionCard(rect(x, 176, choose(port, width, 352), choose(port, 304, 420)), collection, path, false)
	case strings.HasPrefix(route, "Music results/") || strings.HasPrefix(route, "Station results/"):
		query := strings.SplitN(route, "/", 2)[1]
		s.layer(rect(x, 166, width, 64), [2]string{route, query}, func(v *View) {
			softCard(v, v.Rect, softPeach)
			softArt(v, "research", x+44, 196, 52)
			label(v, x+80, 195, 25, width-255, true, false, softInk, query)
			softChip(v, rect(x+width-153, 173, 130, 48), "Edit search", "Back", 19, false)
		})
	default:
		s.musicTabs(rect(x, 166, width, 56))
		if route == "" {
			s.musicHero(rect(x, 236, choose(port, width, 824), choose(port, 310, 218)))
		}
	}
	s.musicResults(l)
}

func (s *softScene) musicTabs(r image.Rectangle) {
	m := s.m
	route := m.Nav.route()
	titles := [8]string{"Listen now", "Playlists", "Albums", "Artists", "Tracks", "Favorites", "Radio", "Providers"}
	s.layer(r, route, func(v *View) {
		var widths [8]int
		size := choose(m.Portrait, 18, 23)
		total := 0
		for i, title := range titles {
			widths[i] = max(48, softWidth(softFace(size, true), title)+14)
			total += widths[i]
		}
		extra := max(0, (r.Dx()-total-6*(len(titles)-1))/len(titles))
		left := r.Min.X
		for i, title := range titles {
			selected := route == "" && i == 0 || i == 7 && route == "Music library" || i > 0 && i < 7 && route == "Music folder/"+shelves[i].path
			w := widths[i] + extra
			softChip(v, rect(left, r.Min.Y, w, 54), title, "shelf/"+strconv.Itoa(i), size, selected)
			left += w + 6
		}
	})
}

type musicPlayerKey struct {
	id, title, artist, album, destination, state, controls, status string
	art                                                            *image.RGBA
	offline, busy, grouped, ma                                     bool
}

func (m Model) musicPlayerKey() musicPlayerKey {
	p, h := m.MusicOutput(), m.HouseApps
	key := musicPlayerKey{p.ID, p.Title, p.Artist, p.Album, p.Name, p.State, strings.Join(p.Controls, "|"), h.Status, h.Art, p.Offline, h.Busy, p.Grouped, p.MusicAssistant}
	if h.Reply != nil && !p.MusicAssistant && h.Reply.Problem != "" {
		key.status = h.Reply.Problem
	}
	return key
}

func (m Model) softMusicCommand(op string) string {
	p, h := m.MusicOutput(), m.HouseApps
	if p.MusicAssistant {
		return command(p, h.Busy, op)
	}
	if p.ID == "" || p.Offline || h.Busy || h.Reply == nil || h.Reply.Problem != "" ||
		strings.HasPrefix(h.Status, "Update failed") || !slices.Contains(p.Controls, op) {
		return ""
	}
	return "app/media-control/" + p.ID + "/" + op + "/"
}

func musicCommandValue(prefix string, value int) string {
	if prefix == "" {
		return ""
	}
	return prefix + strconv.Itoa(value)
}

func (s *softScene) musicHero(r image.Rectangle) {
	m, p := s.m, s.m.MusicOutput()
	h := m.HouseApps
	var item MusicItem
	if h.MusicList != nil && len(h.MusicList.MusicItems) > 0 {
		item = h.MusicList.MusicItems[0]
	}
	key := struct {
		item MusicItem
		play string
	}{item, enqueue(p, h, item.ID, 0)}
	s.layer(r, key, func(v *View) {
		softCard(v, r, softMint)
		x, y := r.Min.X, r.Min.Y
		side := r.Dy() - 34
		if item.ID == "" {
			softArt(v, "media", x+side/2+16, y+r.Dy()/2, min(side, 180))
		} else {
			v.sleeve(x+16, y+14, side, item.Image, item.Name)
		}
		tx, w := x+side+38, r.Dx()-side-62
		if item.ID == "" {
			label(v, tx, y+65, 36, w, true, false, softInk, "Browse music")
			softLines(v, tx, y+112, 23, w, softNav, "Open your library or browse an available provider.")
			softChip(v, rect(tx, r.Max.Y-74, min(w, 200), 52), "Providers", "shelf/7", 22, true)
			return
		}
		label(v, tx, y+39, 20, w, true, false, softNav, "RECENTLY PLAYED")
		first, rest := softWrap(item.Name, 36, w, true)
		label(v, tx, y+79, 36, w, true, false, softInk, first)
		metaY := y + 118
		if rest != "" {
			label(v, tx, y+116, 36, w, true, false, softInk, rest)
			metaY = y + 150
		}
		label(v, tx, metaY, 22, w, false, false, softInk, item.Detail)
		if key.play != "" {
			softChip(v, rect(tx, r.Max.Y-59, 120, 48), "Play", key.play, 21, true)
		}
		v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), "music-item/0")
	})
}

func (s *softScene) musicMini(r image.Rectangle) {
	m, p := s.m, s.m.MusicOutput()
	s.layer(r, m.musicPlayerKey(), func(v *View) {
		softCard(v, r, softRose)
		x, y := r.Min.X, r.Min.Y
		if p.Title != "" {
			v.sleeve(x+12, y+8, 54, m.HouseApps.Art, p.Title)
		} else {
			softArt(v, "media", x+40, y+35, 54)
		}
		width := r.Dx() - 120
		if p.ID != "" {
			width -= 248
		}
		label(v, x+80, y+23, 24, width, true, false, softInk, fallback(p.Title, "Nothing playing"))
		subtitle := fallback(p.Artist, fallback(p.Name, "Choose a playback destination"))
		if p.Grouped {
			subtitle += " · Group"
		}
		if m.HouseApps.Status != "" && m.HouseApps.Status != "Loading..." {
			subtitle = m.HouseApps.Status
		}
		label(v, x+80, y+50, 19, width, false, false, softNav, subtitle)
		if p.ID != "" {
			center := r.Max.X - 143
			v.musicTransport(p, center, y+35, false, violet, m.softMusicCommand)
			v.hit(x, y, r.Dx()-285, r.Dy(), "Music playing")
		} else {
			v.hit(x, y, r.Dx(), r.Dy(), "Destinations")
		}
	})
}

func (s *softScene) musicPlayerCard(r image.Rectangle) {
	m, p := s.m, s.m.MusicOutput()
	s.layer(r, m.musicPlayerKey(), func(v *View) {
		softCard(v, r, softLavender)
		c, y := r.Min.X+r.Dx()/2, r.Min.Y
		label(v, c, y+31, 28, r.Dx()-44, true, true, softInk, "Now playing")
		if p.Title != "" {
			v.sleeve(c-106, y+62, 212, m.HouseApps.Art, p.Title)
		} else {
			softArt(v, "media", c, y+161, 150)
		}
		label(v, c, y+300, 29, r.Dx()-42, true, true, softInk, fallback(p.Title, "Nothing playing"))
		detail := fallback(p.Artist, fallback(p.Name, "Choose a destination"))
		if m.HouseApps.Status != "" && m.HouseApps.Status != "Loading..." {
			detail = m.HouseApps.Status
		}
		label(v, c, y+331, 21, r.Dx()-42, false, true, softNav, detail)
		if p.ID != "" {
			v.musicTransport(p, c, y+392, false, violet, m.softMusicCommand)
			v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy()-100, "Music playing")
		} else {
			softChip(v, rect(c-86, y+363, 172, 54), "Play on", "Destinations", 21, true)
		}
	})
}

func (s *softScene) musicCurrent(r image.Rectangle, route string) {
	m, p := s.m, s.m.MusicOutput()
	s.layer(r, struct {
		player musicPlayerKey
		route  string
	}{m.musicPlayerKey(), route}, func(v *View) {
		softCard(v, r, softPeach)
		x, y := r.Min.X, r.Min.Y
		if route == "Music queue" && p.Title != "" {
			v.sleeve(x+12, y+9, 81, m.HouseApps.Art, p.Title)
		} else {
			softArt(v, "media", x+54, y+50, 82)
		}
		title, note := p.Title, fallback(p.Artist, "Current track")
		if route != "Music queue" {
			title, note = fallback(p.Name, "No destination selected"), choose(p.Offline, "Unavailable", fallback(p.State, "Current destination"))
		}
		label(v, x+115, y+35, 30, r.Dx()-144, true, false, softInk, fallback(title, "Nothing playing"))
		label(v, x+115, y+73, 22, r.Dx()-144, false, false, softNav, note)
	})
}

func (s *softScene) musicCollectionCard(r image.Rectangle, item MusicItem, path string, selection bool) {
	m, p := s.m, s.m.MusicOutput()
	var actions [3]string
	for i := range actions {
		if id := fallback(path, item.ID); id != "" && (selection || i == 0) {
			actions[i] = enqueue(p, m.HouseApps, id, i)
		}
	}
	s.layer(r, struct {
		item    MusicItem
		actions [3]string
		group   bool
	}{item, actions, p.Grouped}, func(v *View) {
		softCard(v, r, softPeach)
		x, y := r.Min.X, r.Min.Y
		side := min(292, r.Dy()-42)
		if r.Dx() < 400 {
			side = 208
		}
		v.sleeve(x+18, y+14, side, item.Image, item.Name)
		tx, ty, w := x+side+40, y+46, r.Dx()-side-66
		if r.Dx() < 400 {
			tx, ty, w = x+22, y+246, r.Dx()-48
		}
		first, rest := softWrap(item.Name, 32, w, true)
		label(v, tx, ty, 32, w, true, false, softInk, first)
		if rest != "" {
			ty += 36
			label(v, tx, ty, 32, w, true, false, softInk, rest)
		}
		softLines(v, tx, ty+35, 22, w, softNav, fallback(item.Detail, item.Kind))
		buttonY := ty + 86
		if r.Dx() < 400 {
			buttonY = r.Max.Y - 60
		}
		for i, a := range actions {
			if a != "" {
				softChip(v, rect(tx, buttonY, min(w, 220), 48), []string{choose(selection, "Play now", "Play all"), "Play next", "Add to queue"}[i], a, 21, i == 0)
				buttonY += 57
			}
		}
		if selection && actions[1] == "" && p.Grouped && p.ID == "kitchen" {
			softLines(v, tx, buttonY+12, 20, w, softNav, "Play now leaves the group on Kitchen only.")
		}
	})
}

func (s *softScene) musicKeyboard(r image.Rectangle) {
	h := s.m.HouseApps
	s.layer(r, [3]any{h.Draft, h.Shift, s.m.Nav.route()}, func(v *View) {
		softCard(v, r, softPeach)
		x, y, w := r.Min.X, r.Min.Y, r.Dx()
		softArt(v, "research", x+39, y+32, 53)
		prompt := choose(s.m.Nav.route() == "Station search", "Station name", "Song, artist, album or playlist")
		label(v, x+76, y+32, 26, w-102, true, false, softInk, fallback(h.Draft, prompt))
		step := min(88, (w-34)/10)
		pitch := min(92, (r.Dy()-80)/5)
		top := y + 66
		for i, row := range []string{"1234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm'-"} {
			for j, ch := range row {
				left := x + w/2 - len(row)*step/2 + j*step
				key := string(ch)
				softChip(v, rect(left, top+i*pitch, step-6, pitch-6), choose(h.Shift, strings.ToUpper(key), key), "key/"+key, 25, false)
			}
		}
		for i, title := range []string{"Shift", "Space", "Erase", "Search"} {
			b := step * 10 / 4
			softChip(v, rect(x+w/2-5*step+i*b, top+4*pitch, b-6, pitch-6), title, []string{"Shift", "key/ ", "Erase", "Send"}[i], 22, i == 3 || i == 0 && h.Shift)
		}
	})
}

func (s *softScene) musicResults(l musicLayout) {
	m, h, p := s.m, s.m.HouseApps, s.m.MusicOutput()
	r := m.Nav.route()
	title := fallback(h.MusicTitles[max(0, m.Nav.Depth-1)], "Music library")
	if r == "" {
		title = "Recently played"
	} else if r == "Music queue" {
		title = "Up next"
	} else if m.musicCollection() {
		title = "Tracks"
	}
	if h.MusicList != nil && h.MusicList.Heading != "" && r != "" && r != "Music queue" && !m.musicCollection() {
		title = h.MusicList.Heading
	}
	heading := l.list
	if r == "" {
		heading = rect(l.list.Min.X, l.list.Min.Y-38, l.list.Dx(), 36)
	} else {
		// Keep list headings above the rows and pagination outside the scissor.
		heading.Min.Y -= 50
		heading.Max.Y = heading.Min.Y + 50
	}
	s.layer(heading, title, func(v *View) {
		label(v, heading.Min.X+8, heading.Min.Y+heading.Dy()/2, 28, heading.Dx()-158, true, false, softInk, title)
	})
	if m.LayeredMusic() {
		overlays := s.vp.Overlays
		*s.vp = *softMusicViewport(m)
		s.vp.Overlays = overlays
		for i, action := range []string{"Earlier", "More"} {
			button := rect(heading.Max.X-120+i*60, heading.Min.Y, 54, 48)
			s.layer(button, action, func(v *View) { softChip(v, button, choose(i == 0, "‹", "›"), action, 27, false) })
		}
		s.vp.Overlays = s.vp.Overlays[len(s.vp.Overlays)-2:]
		// Paging is first so continuations can update its visibility independently.
		s.vp.Overlays = append(s.vp.Overlays[:2:2], overlays...)
		musicPagination(s.vp, m)
		return
	}
	note, action, button := fallback(h.Status, "Loading music…"), "Music retry", "Refresh"
	switch {
	case p.ID == "":
		note, action, button = fallback(h.Status, "Choose a playback destination to browse music."), "Reload", "Load speakers"
	case r == "Music queue" && !slices.Contains(p.Controls, "queue"):
		note, action = "Queue unavailable for this destination.", ""
	case h.MusicList != nil:
		note = fallback(h.MusicList.Problem, choose(r == "Music queue", "Your queue is empty.", "No music found."))
	}
	if h.MusicPages[m.Nav.Depth] > 0 {
		action, button = "Earlier", "Previous"
	}
	box := l.list
	s.layer(box, [3]string{note, action, button}, func(v *View) {
		softCard(v, box, softSkyBlue)
		softParagraph(v, rect(box.Min.X+26, box.Min.Y+19, box.Dx()-52, 78), 23, softInk, true, note)
		if action != "" {
			softChip(v, rect(box.Min.X+26, box.Min.Y+103, 198, 52), button, action, 22, true)
		}
	})
}

func softMusicViewport(m Model) *Viewport {
	h, p := m.HouseApps, m.MusicOutput()
	start := m.musicListStart()
	items := h.MusicList.MusicItems[start:]
	l := m.musicLayout()
	rowsPerBand := choose(l.columns == 1, 2, 1)
	perBand := l.columns * rowsPerBand
	vp := &Viewport{Bounds: l.list, BandHeight: l.row * rowsPerBand, Bands: (len(items) + perBand - 1) / perBand, MaxOffset: l.limit(len(items))}
	vp.Bounds.Max.Y = vp.Bounds.Min.Y + l.count()/l.columns*l.row
	type revision struct {
		items [5]MusicItem
		count int
		queue string
		add   string
		busy  bool
	}
	queue := ""
	if !h.Busy && slices.Contains(p.Controls, "queue") {
		queue = p.ID
	}
	add := enqueue(p, h, "", 2)
	band := func(i int) revision {
		first := i * perBand
		k := revision{count: min(perBand, len(items)-first), queue: queue, add: add, busy: h.Busy}
		copy(k.items[:], items[first:first+k.count])
		return k
	}
	vp.key = func(i int) any { return band(i) }
	vp.identity = func(i int) any {
		k := band(i)
		for j := range k.items {
			k.items[j].Image = nil
			k.items[j].ArtKey = ""
		}
		return k
	}
	vp.paint = func(v *View, i int) {
		for j, item := range items[i*perBand : min(len(items), (i+1)*perBand)] {
			index := i*perBand + j
			act := choose(h.Busy, "", "music-item/"+strconv.Itoa(start+index))
			y := v.Rect.Min.Y + j/l.columns*l.row
			if l.columns == 1 {
				secondary := ""
				if item.Kind == "queue" && !item.Current && queue != "" && !p.Offline {
					secondary = "app/music-remove/" + queue + "/" + item.ID
				}
				if item.Kind == "track" && add != "" {
					secondary = add + item.ID
				}
				v.softMusicRow(rect(v.Rect.Min.X, y, v.Rect.Dx(), l.row-7), item, act, secondary, false)
			} else {
				step := (v.Rect.Dx() + 10) / l.columns
				v.softMusicTile(rect(v.Rect.Min.X+j%l.columns*step, y, step-10, l.row-8), item, act)
			}
		}
	}
	return vp
}

func (m Model) MusicViewportContent(shell *Viewport) *Viewport {
	vp := softMusicViewport(m)
	vp.Overlays = append(vp.Overlays, shell.Overlays...)
	musicPagination(vp, m)
	return vp
}

func musicPagination(v *Viewport, m Model) {
	row, _, _ := m.musicScrollGeometry()
	earlier, more := &v.Overlays[0], &v.Overlays[1]
	earlier.Through = v.MaxOffset
	if m.HouseApps.MusicPages[m.Nav.Depth] == 0 {
		earlier.From = min(row, v.MaxOffset+1)
	}
	more.Through = v.MaxOffset
	if !m.HouseApps.MusicList.MoreMusic {
		more.Through--
	}
}

func (v *View) softMusicTile(r image.Rectangle, it MusicItem, act string) {
	softCard(v, r, softLavender)
	side := min(r.Dx()-26, r.Dy()-59)
	c := r.Min.X + r.Dx()/2
	v.sleeve(c-side/2, r.Min.Y+9, side, it.Image, it.Name)
	label(v, c, r.Max.Y-42, 23, r.Dx()-25, true, true, softInk, it.Name)
	label(v, c, r.Max.Y-19, 18, r.Dx()-25, false, true, softNav, fallback(it.Detail, it.Kind))
	v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), act)
}

func (v *View) softMusicRow(r image.Rectangle, it MusicItem, act, alt string, device bool) {
	x, y := r.Min.X, r.Min.Y
	cy := y + r.Dy()/2 - 2
	softCard(v, r, choose(it.Current, softMint, softSkyBlue))
	side := min(63, r.Dy()-15)
	if device {
		softArt(v, "System", x+46, cy, 60)
	} else {
		v.sleeve(x+12, cy-side/2, side, it.Image, it.Name)
	}
	tx := x + max(87, side+26)
	w := r.Max.X - tx - choose(it.Seconds > 0, 181, 83)
	label(v, tx, cy-13, 27, w, true, false, softInk, it.Name)
	detail := fallback(it.Detail, it.Kind)
	if it.Current {
		detail = choose(device, "Selected", "Now playing") + " · " + detail
	}
	label(v, tx, cy+17, 20, w, false, false, softNav, detail)
	if it.Seconds > 0 {
		label(v, r.Max.X-123, cy, 19, 88, true, true, softNav, musicTime(it.Seconds))
	}
	if alt != "" {
		softChip(v, rect(r.Max.X-76, cy-24, 56, 48), choose(it.Kind == "queue", "−", "+"), alt, 26, false)
		v.hit(r.Max.X-81, y, 64, r.Dy(), alt)
	} else if act != "" {
		softChevron(v, r.Max.X-43, cy)
	}
	v.hit(x, y, r.Dx(), r.Dy(), act)
}

func (s *softScene) musicDestinations(l musicLayout, route string) {
	m, h := s.m, s.m.HouseApps
	p := m.MusicOutput()
	type option struct {
		item   MusicItem
		action string
	}
	var options []option
	if route == "Playback device" {
		prefix := m.softMusicCommand("source")
		for _, name := range p.Sources {
			options = append(options, option{MusicItem{Name: name, Detail: "Source", Current: name == p.Source}, choose(prefix == "", "", prefix+name)})
		}
	} else if h.Reply != nil {
		for _, out := range h.Reply.Players {
			detail := choose(out.Offline, "Offline", choose(out.MusicAssistant, "Music Assistant", "Home Assistant"))
			if out.Grouped {
				detail += " · Grouped"
			}
			options = append(options, option{MusicItem{Name: out.Name, ID: out.ID, Detail: detail, Current: out.ID == p.ID}, "player/" + out.ID})
		}
	}
	if len(options) == 0 {
		note := fallback(h.Status, "No authorized playback destinations.")
		if h.Reply != nil {
			note = fallback(h.Reply.Problem, note)
		}
		s.layer(l.list, note, func(v *View) {
			softCard(v, v.Rect, softSkyBlue)
			softLines(v, v.Rect.Min.X+24, v.Rect.Min.Y+44, 24, v.Rect.Dx()-48, softInk, note)
			softChip(v, rect(v.Rect.Min.X+24, v.Rect.Min.Y+109, 150, 52), "Refresh", "Reload", 22, true)
		})
		return
	}
	vp := s.vp
	vp.Bounds, vp.BandHeight, vp.Bands, vp.MaxOffset = l.list, l.row, len(options), l.limit(len(options))
	vp.Bounds.Max.Y = vp.Bounds.Min.Y + l.count()*l.row
	vp.key = func(i int) any { return options[i] }
	vp.identity = vp.key
	vp.paint = func(v *View, i int) {
		r := v.Rect
		r.Max.Y -= 7
		v.softMusicRow(r, options[i].item, options[i].action, "", true)
	}
}

func (s *softScene) musicPlaying(root *View, now time.Time) {
	m, p := s.m, s.m.MusicOutput()
	h := m.HouseApps
	art, meta, seek, controls, out := rect(32, 176, 456, 456), rect(520, 176, 728, 132), rect(520, 328, 728, 76), rect(520, 424, 728, 100), rect(520, 544, 728, 126)
	if m.Portrait {
		art, meta, seek, controls, out = rect(140, 176, 520, 520), rect(28, 716, 744, 116), rect(28, 848, 744, 72), rect(28, 936, 744, 100), rect(28, 1052, 744, 100)
	}
	s.layer(art, h.Art, func(v *View) {
		softCard(v, art, softLavender)
		if h.Art != nil {
			v.sleeve(art.Min.X+8, art.Min.Y+6, art.Dx()-20, h.Art, "")
		} else {
			softArt(v, "media", art.Min.X+art.Dx()/2, art.Min.Y+art.Dy()/2, min(262, art.Dx()/2))
		}
	})
	s.layer(meta, m.musicPlayerKey(), func(v *View) {
		softCard(v, meta, softMint)
		x, y := meta.Min.X+24, meta.Min.Y
		label(v, x, y+31, 31, meta.Dx()-52, true, false, softInk, fallback(p.Title, "No track reported"))
		info := strings.Trim(strings.Join([]string{p.Artist, p.Album}, " · "), " ·")
		label(v, x, y+64, 22, meta.Dx()-52, false, false, softInk, info)
		state := fallback(h.Status, fallback(p.State, "Choose music"))
		if p.Offline {
			state = fallback(h.Status, "Output unavailable")
		}
		if p.Grouped && !slices.Contains(p.Controls, "queue") {
			state = "Group controls unavailable"
		}
		label(v, x, y+meta.Dy()-24, 20, meta.Dx()-52, false, false, softNav, state)
	})
	pos := p.Position
	if p.Duration > 0 && pos >= 0 && p.State == "playing" {
		if at, err := time.Parse(time.RFC3339, p.At); err == nil {
			pos += max(0, int(now.Sub(at).Seconds()))
		}
	}
	pos = min(max(0, pos), max(0, p.Duration))
	seekAction := m.softMusicCommand("seek")
	seekWidth := seek.Dx() - 188
	if !p.MusicAssistant && seekAction != "" {
		seekWidth -= 136
	}
	x, y := seek.Min.X+86, seek.Min.Y+35
	if !p.MusicAssistant && seekAction != "" {
		x += 68
	}
	s.layer(seek, struct {
		pos, duration int
		action        string
	}{pos, p.Duration, seekAction}, func(v *View) {
		softCard(v, seek, softRose)
		if p.Duration <= 0 {
			label(v, seek.Min.X+seek.Dx()/2, y, 22, seek.Dx()-48, true, true, softInk, choose(p.State == "playing", "Live audio", "Progress unavailable"))
			return
		}
		label(v, x-34, y, 18, 65, true, true, softInk, musicTime(pos))
		v.musicBar(x, y, seekWidth, pos, p.Duration, violet, seekAction)
		label(v, x+seekWidth+42, y, 18, 77, true, true, softInk, musicTime(p.Duration))
		if !p.MusicAssistant && seekAction != "" {
			softChip(v, rect(seek.Min.X+12, y-24, 62, 48), "−15 s", musicCommandValue(seekAction, max(0, pos-15)), 17, false)
			softChip(v, rect(seek.Max.X-78, y-24, 62, 48), "+15 s", musicCommandValue(seekAction, min(p.Duration, pos+15)), 17, false)
		}
	})
	root.musicSliderRect(x, y, seekWidth, p.Duration, seekAction)

	s.layer(controls, struct {
		player   musicPlayerKey
		shuffled bool
		repeat   string
	}{m.musicPlayerKey(), p.Shuffle, p.Repeat}, func(v *View) {
		softCard(v, controls, softLavender)
		c, y := controls.Min.X+controls.Dx()/2, controls.Min.Y+47
		v.musicTransport(p, c, y, p.MusicAssistant, violet, m.softMusicCommand)
		if stop := m.softMusicCommand("stop"); !p.MusicAssistant && stop != "" {
			softChip(v, rect(controls.Max.X-119, y-26, 93, 52), "Stop", stop+"0", 22, false)
		}
	})
	volumeAction := m.softMusicCommand("volume")
	volX, volY, volW := out.Min.X+109, out.Min.Y+48, out.Dx()-453
	s.layer(out, struct {
		player         musicPlayerKey
		volume         int
		source, status string
	}{m.musicPlayerKey(), p.Volume, p.Source, h.Status}, func(v *View) {
		softCard(v, out, softSkyBlue)
		label(v, out.Min.X+51, volY, 20, 85, true, true, softInk, choose(p.Volume < 0, "Volume", strconv.Itoa(p.Volume)+"%"))
		if p.Volume >= 0 {
			if p.MusicAssistant {
				v.musicBar(volX, volY, volW, p.Volume, 100, violet, volumeAction)
			} else if volumeAction != "" {
				softChip(v, rect(volX, volY-24, 56, 48), "−", musicCommandValue(volumeAction, max(0, p.Volume-5)), 24, false)
				softChip(v, rect(volX+64, volY-24, 56, 48), "+", musicCommandValue(volumeAction, min(100, p.Volume+5)), 24, false)
			}
		}
		if p.MusicAssistant {
			softChip(v, rect(out.Max.X-327, volY-26, 133, 52), "Queue", "Music queue", 21, false)
		} else if len(p.Sources) > 0 && m.softMusicCommand("source") != "" {
			softChip(v, rect(out.Max.X-327, volY-26, 133, 52), "Source", "Playback device", 21, false)
		}
		softChip(v, rect(out.Max.X-183, volY-26, 157, 52), fallback(p.Name, "Play on"), "Destinations", 21, true)
	})
	if p.MusicAssistant && p.Volume >= 0 {
		root.musicSliderRect(volX, volY, volW, 100, volumeAction)
	}
}

func (v *View) musicSliderRect(x, y, w, total int, action string) {
	if total <= 0 || action == "" {
		return
	}
	v.sliders[v.sliderCount] = houseSlider{Rectangle: rect(x, y-28, w+1, 56), step: 1, steps: total}
	v.musicSliders[v.sliderCount] = action
	v.sliderCount++
}
