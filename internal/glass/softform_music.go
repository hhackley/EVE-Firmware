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
		if m.Nav.Depth > 0 && strings.HasPrefix(route, "Music folder/") && !strings.HasPrefix(route, "Music folder/shelf://") {
			title = fallback(m.HouseApps.MusicTitles[m.Nav.Depth-1], title)
		}
	}
	showBrowse := p.MusicAssistant || p.ID == ""
	libraryPaging := m.musicLibraryRoute() && m.LayeredMusic()
	s.layer(rect(x, 96, width, 48), [5]any{title, showBrowse, route == "Music queue", route == "Destinations", libraryPaging}, func(v *View) {
		actions := []softLink{{name: "Search", action: "Music search"}, {name: "Queue", action: "Music queue"}, {name: "Play on", action: "Destinations"}}
		if !showBrowse {
			actions = actions[2:]
		}
		if route == "Destinations" {
			actions = slices.DeleteFunc(actions, func(l softLink) bool { return l.action == "Destinations" })
		}
		label(v, x, 120, 46, width-len(actions)*118-16-choose(libraryPaging, 164, 0), true, false, softInk, title)
		for i, a := range actions {
			left := x + width - (len(actions)-i)*118
			softChip(v, rect(left, 96, 110, 48), a.name, a.action, 21, a.action == "Music queue" && route == "Music queue")
		}
	})

	if route == "Music playing" || route == "" && !p.MusicAssistant && p.ID != "" {
		s.musicPlaying(root, now)
		return
	}

	s.musicMini(rect(x, choose(port, 1084, 618), width, 60))
	switch {
	case m.MusicSearch():
		s.musicSearchField(rect(x, 154, width, 56))
		if m.MusicKeyboard() {
			top := choose(port, 568, 334)
			if !m.LayeredMusic() && m.MusicLoad() == "" {
				top = choose(port, 344, 302)
			}
			s.musicKeyboard(rect(x, top, width, choose(port, 1068, 602)-top))
		} else {
			s.musicSearchScope(rect(x, 222, width, 48))
		}
	case route == "Music selection":
		s.musicCollectionCard(rect(x, 158, width, choose(port, 1068, 602)-158), m.HouseApps.MusicPick, "", true)
		return
	case route == "Destinations" || route == "Playback device":
		s.musicCurrent(rect(x, 158, width, 76), route)
		s.musicDestinations(l, route)
		return
	case route == "Music queue":
		s.musicCurrent(rect(x, 158, width, 76), route)
	case m.musicCollection():
		collection := m.HouseApps.MusicCollections[m.Nav.Depth-1]
		collection.Name = fallback(collection.Name, m.HouseApps.MusicTitles[m.Nav.Depth-1])
		path, _ := strings.CutPrefix(route, "Music folder/")
		s.musicCollectionCard(rect(x, 158, choose(port, width, 340), choose(port, 254, 444)), collection, path, false)
	default:
		s.musicTabs(rect(x, 154, width, 52))
		if route == "" {
			s.musicHero(rect(x, 222, choose(port, width, 620), choose(port, 300, 380)))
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
			softChip(v, rect(left, r.Min.Y, w, 52), title, "shelf/"+strconv.Itoa(i), size, selected)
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

func (m Model) MusicInputAvailable() bool {
	return !m.Line.busy() && m.Nav.Result == "" && !m.alerting()
}

func (m Model) MusicControlCurrent(shown Model, action string) bool {
	p, was := m.MusicOutput(), shown.MusicOutput()
	for _, op := range []string{"play", "pause", "previous_track", "next_track", "seek", "volume", "shuffle", "repeat", "source", "stop"} {
		prefix := m.softMusicCommand(op)
		if prefix == "" || !strings.HasPrefix(action, prefix) {
			continue
		}
		switch op {
		case "seek":
			return p.Title == was.Title && p.Artist == was.Artist && p.Album == was.Album && p.Duration == was.Duration
		case "source":
			return slices.Contains(p.Sources, strings.TrimPrefix(action, prefix))
		case "play", "pause":
			return p.State == was.State
		case "shuffle":
			return p.Shuffle == was.Shuffle
		case "repeat":
			return p.Repeat == was.Repeat
		default:
			return true
		}
	}
	return false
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
		softSolidCard(v, r, softMint)
		x, y := r.Min.X, r.Min.Y
		side := r.Dy() - 34
		if item.ID == "" {
			softArt(v, "media", x+side/2+16, y+r.Dy()/2, min(side, 180))
		} else {
			v.musicCover(x+16, y+14, side, item.Image)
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
		softSolidCard(v, r, softRose)
		x, y := r.Min.X, r.Min.Y
		if p.Title != "" {
			v.sleeve(x+11, y+3, 49, m.HouseApps.Art, p.Title)
		} else {
			softArt(v, "media", x+38, y+27, 48)
		}
		width := r.Dx() - 120
		if p.ID != "" {
			width -= 248
		}
		label(v, x+72, y+16, 23, width, true, false, softInk, fallback(p.Title, "Nothing playing"))
		subtitle := fallback(p.Artist, fallback(p.Name, "Choose a playback destination"))
		if p.Grouped {
			subtitle += " · Group"
		}
		if m.HouseApps.Status != "" && m.HouseApps.Status != "Loading..." {
			subtitle = m.HouseApps.Status
		}
		label(v, x+72, y+40, 18, width, false, false, softNav, subtitle)
		if p.ID != "" {
			center := r.Max.X - 143
			v.musicTransport(p, center, y+28, false, 26, violet, m.softMusicCommand)
			v.hit(x, y, r.Dx()-285, r.Dy(), "Music playing")
		} else {
			v.hit(x, y, r.Dx(), r.Dy(), "Destinations")
		}
	})
}

func (s *softScene) musicCurrent(r image.Rectangle, route string) {
	m, p := s.m, s.m.MusicOutput()
	s.layer(r, struct {
		player musicPlayerKey
		route  string
	}{m.musicPlayerKey(), route}, func(v *View) {
		softSolidCard(v, r, softPeach)
		x, y := r.Min.X, r.Min.Y
		if route == "Music queue" && p.Title != "" {
			v.sleeve(x+12, y+5, 60, m.HouseApps.Art, p.Title)
		} else {
			softArt(v, "media", x+49, y+35, 65)
		}
		title, note := p.Title, fallback(p.Artist, "Current track")
		if route != "Music queue" {
			title, note = fallback(p.Name, "No destination selected"), choose(p.Offline, "Unavailable", musicPlaybackState(p))
		}
		label(v, x+96, y+21, 27, r.Dx()-144, true, false, softInk, fallback(title, "Nothing playing"))
		label(v, x+96, y+49, 20, r.Dx()-144, false, false, softNav, note)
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
		softSolidCard(v, r, softPeach)
		x, y := r.Min.X, r.Min.Y
		side := min(292, r.Dy()-42)
		if r.Dx() < 400 {
			side = 208
		}
		v.musicCover(x+18, y+14, side, item.Image)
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

// Keep the query patch independent from the keyboard. Typing changes this
// small texture; only Shift changes the keycaps.
func (s *softScene) musicSearchField(r image.Rectangle) {
	m := s.m
	_, submitted, _ := strings.Cut(m.Nav.route(), "/")
	query := submitted
	if m.MusicKeyboard() || submitted == "" {
		query = m.HouseApps.Draft
	}
	station := strings.HasPrefix(m.Nav.route(), "Station ")
	s.layer(r, [3]any{query, station, m.MusicKeyboard()}, func(v *View) {
		softSolidCard(v, r, softPeach)
		x, y := r.Min.X, r.Min.Y
		softArt(v, "research", x+37, y+25, 47)
		prompt := choose(station, "Search stations", "Search songs, artists, albums or playlists")
		clear := m.MusicKeyboard() && query != ""
		text, width := fallback(query, prompt), r.Dx()-230-choose(clear, 86, 0)
		if clear {
			softChip(v, rect(r.Max.X-231, y+3, 76, 48), "Clear", "Music clear", 18, false)
		}
		if m.MusicKeyboard() && query != "" && softWidth(softFace(25, true), query) > width {
			for i := range query {
				tail := "…" + query[i:]
				if softWidth(softFace(25, true), tail) <= width {
					text = tail
					break
				}
			}
		}
		label(v, x+70, y+26, 25, width, true, false, softInk, text)
		softChip(v, rect(r.Max.X-146, y+3, 128, 48), choose(m.MusicKeyboard(), "Hide keys", "Edit search"), choose(m.MusicKeyboard(), "Music dismiss", "Music edit"), 19, false)
		if !m.MusicKeyboard() {
			v.hit(x, y, r.Dx()-149, r.Dy(), "Music edit")
		}
	})
}

func (s *softScene) musicSearchScope(r image.Rectangle) {
	station := strings.HasPrefix(s.m.Nav.route(), "Station ")
	s.layer(r, station, func(v *View) {
		softChip(v, rect(r.Min.X, r.Min.Y, 144, 48), "Music", "Music search", 22, !station)
		softChip(v, rect(r.Min.X+154, r.Min.Y, 175, 48), "Radio stations", "Station search", 22, station)
	})
}

func (s *softScene) musicKeyboard(r image.Rectangle) {
	s.softKeyboard(r, "Search", true)
}

func (s *softScene) softKeyboard(r image.Rectangle, submit string, enabled bool) {
	s.textKeyboard(r, submit, "zxcvbnm'-", true, enabled)
}

func (s *softScene) textKeyboard(r image.Rectangle, submit, lastRow string, typing, enabled bool) {
	shift := s.m.HouseApps.Shift
	s.layer(r, struct {
		shift, typing, enabled bool
		submit, lastRow        string
	}{shift, typing, enabled, submit, lastRow}, func(v *View) {
		x, y, w := r.Min.X, r.Min.Y, r.Dx()
		step := w / 10
		pitch := r.Dy() / 5
		keycap := func(r image.Rectangle, text, action string, selected bool) {
			v.solidRounded(r, 13, choose(selected, violet, 0xa98bc0))
			if !selected {
				v.solidRounded(r.Inset(2), 11, 0xf1e7fa)
			}
			label(v, r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2, 25, r.Dx()-10, true, true, choose(selected, white, softInk), text)
			v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), action)
		}
		for i, row := range []string{"1234567890", "qwertyuiop", "asdfghjkl", lastRow} {
			for j, ch := range row {
				key := string(ch)
				keycap(rect(x+w/2-len(row)*step/2+j*step, y+i*pitch, step-5, pitch-5), choose(shift, strings.ToUpper(key), key), choose(typing, "key/"+key, ""), false)
			}
		}
		titles := []string{"Shift", "Space", "Erase"}
		if submit != "" {
			titles = append(titles, submit)
		}
		step = w / len(titles)
		for i, title := range titles {
			action := []string{"Shift", "key/ ", "Erase", choose(enabled, "Send", "")}[i]
			keycap(rect(x+i*step, y+4*pitch, step-5, pitch-5), title, choose(typing, action, ""), i == 3 && enabled || i == 0 && shift)
		}
	})
}

func (s *softScene) musicResults(l musicLayout) {
	m, h, p := s.m, s.m.HouseApps, s.m.MusicOutput()
	r := m.Nav.route()
	if r == "" {
		heading := rect(l.list.Min.X, l.list.Min.Y-44, l.list.Dx(), 40)
		s.layer(heading, nil, func(v *View) {
			label(v, heading.Min.X+2, heading.Min.Y+20, 30, heading.Dx()-8, true, false, softInk, "Recently played")
		})
	}
	if m.LayeredMusic() {
		overlays := s.vp.Overlays
		*s.vp = *softMusicViewport(m)
		s.vp.Overlays = overlays
		for i, action := range []string{"Earlier", "More"} {
			button := rect(249+i*91, 24, 86, 48)
			if m.musicLibraryRoute() {
				right := choose(m.Portrait, 772, 1248) - 3*118 - 6
				button = rect(right-156+i*79, 96, 73, 48)
			}
			s.layer(button, action, func(v *View) { softChip(v, button, action, action, 18, false) })
		}
		s.vp.Overlays = s.vp.Overlays[len(s.vp.Overlays)-2:]
		// Paging is first so continuations can update its visibility independently.
		s.vp.Overlays = append(s.vp.Overlays[:2:2], overlays...)
		musicPagination(s.vp, m)
		return
	}
	note, action, button := fallback(h.Status, "Loading music…"), "Music retry", "Refresh"
	if m.MusicSearch() && m.MusicLoad() == "" {
		note, action = "Enter a search to find music.", ""
	}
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
	box.Max.Y = min(box.Min.Y+164, box.Max.Y)
	if m.MusicKeyboard() && m.MusicLoad() == "" {
		box.Max.Y = min(box.Min.Y+61, box.Max.Y)
	}
	s.layer(box, [3]string{note, action, button}, func(v *View) {
		softSolidCard(v, box, softSkyBlue)
		softParagraph(v, rect(box.Min.X+26, box.Min.Y+19, box.Dx()-52, min(78, box.Dy()-27)), 23, softInk, true, note)
		if action != "" && box.Dy() >= 155 {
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
	if l.columns == 1 {
		vp.Bounds.Max.Y = vp.Bounds.Min.Y + l.count()*l.row
	}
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
				step := (v.Rect.Dx() + 16) / l.columns
				v.softMusicTile(rect(v.Rect.Min.X+j%l.columns*step, y, step-16, l.row-8), item, act)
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
	palette := [...]int{softLavender, 0xdbe9e6, 0xeadde9, 0xece4d6}
	tone := 0
	for _, ch := range it.ID {
		tone = (tone*31 + int(ch)) % len(palette)
	}
	softSolidCard(v, r, palette[tone])
	side := min(r.Dx()-26, r.Dy()-59, choose(r.Dx() > 300, 144, 128))
	c := r.Min.X + r.Dx()/2
	v.musicCover(c-side/2, r.Min.Y+9, side, it.Image)
	label(v, c, r.Max.Y-42, 23, r.Dx()-25, true, true, softInk, it.Name)
	label(v, c, r.Max.Y-19, 18, r.Dx()-25, false, true, softNav, fallback(it.Detail, it.Kind))
	v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), act)
}

func (v *View) softMusicRow(r image.Rectangle, it MusicItem, act, alt string, device bool) {
	x, y := r.Min.X, r.Min.Y
	cy := y + r.Dy()/2 - 2
	softSolidCard(v, r, choose(it.Current, softMint, softSkyBlue))
	side := min(63, r.Dy()-15)
	if device {
		softArt(v, "System", x+46, cy, 60)
	} else {
		v.musicCover(x+12, cy-side/2, side, it.Image)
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
			softSolidCard(v, v.Rect, softSkyBlue)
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
	art, meta, seek, controls, out := rect(32, 164, 440, 440), rect(500, 164, 748, 124), rect(500, 302, 748, 64), rect(500, 380, 748, 88), rect(500, 488, 748, 76)
	if m.Portrait {
		art, meta, seek, controls, out = rect(150, 158, 500, 500), rect(28, 674, 744, 104), rect(28, 790, 744, 64), rect(28, 866, 744, 80), rect(28, 962, 744, 104)
	}
	s.layer(art, h.Art, func(v *View) {
		softSolidCard(v, art, softLavender)
		if h.Art != nil {
			v.sleeve(art.Min.X+8, art.Min.Y+6, art.Dx()-20, h.Art, "")
		} else {
			softArt(v, "media", art.Min.X+art.Dx()/2, art.Min.Y+art.Dy()/2, min(262, art.Dx()/2))
		}
	})
	surface := image.Rect(meta.Min.X-5, meta.Min.Y-6, out.Max.X+1, out.Max.Y)
	s.layer(surface, nil, func(v *View) { softSolidCard(v, surface, softLavender) })
	s.layer(meta, m.musicPlayerKey(), func(v *View) {
		x, y := meta.Min.X+24, meta.Min.Y
		label(v, x, y+30, 37, meta.Dx()-52, true, false, softInk, fallback(p.Title, "No track reported"))
		info := strings.Trim(strings.Join([]string{p.Artist, p.Album}, " · "), " ·")
		label(v, x, y+64, 22, meta.Dx()-52, false, false, softInk, info)
		state := fallback(h.Status, musicPlaybackState(p))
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
		c, y := controls.Min.X+controls.Dx()/2, controls.Min.Y+41
		v.musicTransport(p, c, y, p.MusicAssistant, 34, violet, m.softMusicCommand)
		if stop := m.softMusicCommand("stop"); !p.MusicAssistant && stop != "" {
			softChip(v, rect(controls.Max.X-119, y-26, 93, 52), "Stop", stop+"0", 22, false)
		}
	})
	volumeAction := m.softMusicCommand("volume")
	volX, volY, volW := out.Min.X+109, out.Min.Y+32, out.Dx()-162
	s.layer(out, struct {
		player         musicPlayerKey
		volume         int
		source, status string
	}{m.musicPlayerKey(), p.Volume, p.Source, h.Status}, func(v *View) {
		cx := out.Min.X + 37
		v.box(cx-9, volY-6, 9, 12, 2, softNav, 1, false)
		for i := range 9 {
			v.line(cx+i, volY-5-i, cx+i, volY+5+i, 1, softNav)
		}
		v.line(cx+14, volY-8, cx+19, volY-3, 2, softNav)
		v.line(cx+19, volY-3, cx+19, volY+3, 2, softNav)
		v.line(cx+19, volY+3, cx+14, volY+8, 2, softNav)
		label(v, out.Min.X+81, volY, 19, 43, true, true, softInk, choose(p.Volume < 0, "—", strconv.Itoa(p.Volume)+"%"))
		if p.Volume >= 0 {
			if p.MusicAssistant {
				v.musicBar(volX, volY, volW, p.Volume, 100, violet, volumeAction)
			} else if volumeAction != "" {
				softChip(v, rect(volX, volY-24, 56, 48), "−", musicCommandValue(volumeAction, max(0, p.Volume-5)), 24, false)
				softChip(v, rect(volX+64, volY-24, 56, 48), "+", musicCommandValue(volumeAction, min(100, p.Volume+5)), 24, false)
			}
		}
		if !p.MusicAssistant && len(p.Sources) > 0 && m.softMusicCommand("source") != "" {
			softChip(v, rect(out.Max.X-167, volY-26, 133, 52), "Source", "Playback device", 21, false)
		}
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

func (v *View) musicCover(x, y, d int, art *image.RGBA) {
	if art != nil {
		v.sleeve(x, y, d, art, "")
		return
	}
	v.solidRounded(rect(x, y, d, d), min(16, d/5), 0xe5d7f4)
	softArt(v, "media", x+d/2, y+d/2, d*2/3)
}

func musicPlaybackState(p AppPlayer) string {
	if p.Offline {
		return "Output unavailable"
	}
	switch p.State {
	case "playing":
		return "Playing"
	case "paused":
		return "Paused"
	case "buffering":
		return "Buffering"
	case "idle":
		return "Idle"
	case "off":
		return "Output off"
	case "standby":
		return "Standby"
	case "joined":
		return "Connected · waiting for audio"
	case "waiting":
		return "Waiting for connection"
	default:
		return "Playback status unavailable"
	}
}

func (m Model) musicLibraryRoute() bool {
	r := m.Nav.route()
	return r == "Music library" || strings.HasPrefix(r, "Music folder/") && !m.musicCollection()
}
