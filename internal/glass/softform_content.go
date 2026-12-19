//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"image/draw"
	"net/url"
	"strconv"
	"strings"

	xd "golang.org/x/image/draw"
)

func (s *softScene) sharedContent(root *View) {
	m := s.m
	h := m.HouseApps
	x, bottom := choose(m.Portrait, 28, 32), choose(m.Portrait, 1146, 680)
	area := rect(x, 104, root.Rect.Dx()-2*x, bottom-104)
	title := choose(m.Page == "recipes", "Recipes", "Reader")
	id, detail := strings.CutPrefix(m.Nav.route(), "content/")
	switch {
	case m.Nav.Depth == 0:
		s.contentLibrary(area, title)
	case h.Detail == nil || h.Detail.Problem != "":
		status := "Shared page unavailable"
		if h.Detail != nil {
			status = h.Detail.Problem
		}
		retry := detail && !h.Busy && h.Status != "Loading..."
		s.contentMessage(area, title, fallback(h.Status, status), choose(retry, "app/content/"+id, ""))
	case m.CookingRecipe() && len(h.Detail.Steps) > 0:
		s.cooking(area)
	case h.Detail.Status == "Recipe":
		if i, ok := everydayIndex(m.Nav.route(), "ingredient/", 0, len(h.Detail.Ingredients)); ok {
			s.ingredient(area, i)
		} else {
			s.recipeDetail(area)
		}
	default:
		s.readerArticle(root, area)
	}
}

func (s *softScene) contentMessage(r image.Rectangle, title, status, retry string) {
	r.Max.Y = min(r.Max.Y, r.Min.Y+350)
	s.layer(r, [4]string{s.m.Page, title, status, retry}, func(v *View) {
		label(v, r.Min.X, r.Min.Y+32, 49, r.Dx(), true, false, softInk, title)
		card := image.Rect(r.Min.X, r.Min.Y+80, r.Max.X, r.Max.Y)
		softSolidCard(v, card, softLavender)
		y := card.Min.Y + 32
		softArt(v, s.m.Page, card.Min.X+78, y+46, 104)
		softParagraph(v, rect(card.Min.X+147, y+4, card.Dx()-180, 116), 26, softInk, true, status)
		if retry != "" {
			softChip(v, rect(card.Min.X+147, card.Max.Y-80, 137, 55), "Retry", retry, 23, true)
		}
	})
}

func (s *softScene) contentRemoval(w, h int) {
	r := rect(w/2-319, h/2-151, 638, 302)
	s.layer(r, nil, func(v *View) {
		softSolidCard(v, r, softRose)
		label(v, w/2, r.Min.Y+58, 35, r.Dx()-48, true, true, softInk, "Remove this shared page?")
		label(v, w/2, r.Min.Y+116, 23, r.Dx()-48, false, true, softInk, "This removes it from this terminal’s library.")
		softChip(v, rect(r.Min.X+30, r.Max.Y-97, 274, 64), "Keep", "Back", 25, false)
		softChip(v, rect(r.Max.X-304, r.Max.Y-97, 274, 64), "Remove", "Confirm removal", 25, true)
	})
}

func contentSource(raw string) string {
	u, err := url.Parse(raw)
	if err == nil && u.Hostname() != "" {
		return strings.TrimPrefix(u.Hostname(), "www.")
	}
	return raw
}

func contentMeta(item AppContent, source string) string {
	status := choose(item.Saved, "Saved", item.Status)
	if source == "" || status == "" {
		return fallback(source, status)
	}
	return source + "  ·  " + status
}

func contentPhoto(v *View, dst image.Rectangle, src *image.RGBA) {
	if src == nil || src.Bounds().Empty() {
		return
	}
	r := src.Bounds()
	w := min(r.Dx(), max(1, r.Dy()*dst.Dx()/dst.Dy()))
	h := min(r.Dy(), max(1, r.Dx()*dst.Dy()/dst.Dx()))
	crop := rect(r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2, w, h)
	xd.ApproxBiLinear.Scale(v.RGBA, dst, src, crop, draw.Over, nil)
}

type contentCard struct {
	id, name, icon, note string
	art                  *image.RGBA
}

func libraryCard(page string, item AppContent) contentCard {
	icon := page
	if item.Status == "Recipe" {
		icon = "recipes"
	}
	return contentCard{item.ID, fallback(item.Name, "Shared link"), icon, contentMeta(item, contentSource(item.URL)), nil}
}

func (s *softScene) contentLibrary(area image.Rectangle, title string) {
	m := s.m
	x, y, w := area.Min.X, area.Min.Y, area.Dx()
	rows := m.inboxRows()
	hero, body := rect(x, y+76, 455, area.Dy()-76), rect(x+479, y+125, w-479, area.Dy()-125)
	if m.Portrait {
		hero, body = rect(x, y+109, w, 300), rect(x, y+467, w, area.Dy()-467)
	}
	note := fallback(m.HouseApps.Status, "Add a Safari link with the Send to EVE Shortcut.")
	s.layer(rect(x, y, w, choose(m.Portrait, 98, 72)), [2]string{title, note}, func(v *View) {
		label(v, x, y+28, 52, 430, true, false, softInk, title)
		if m.Portrait {
			label(v, x, y+76, 23, w, false, false, softNav, note)
		} else {
			label(v, x+480, y+32, 23, w-480, false, false, softNav, note)
		}
	})
	if len(rows) == 0 {
		s.contentMessage(rect(x, y+23, w, 375), "", choose(m.HouseApps.Inbox == nil, "Shared inbox unavailable", "No shared pages yet"), "")
		return
	}
	item := rows[0]
	card := libraryCard(m.Page, item)
	if preview := m.HouseApps.Preview; preview != nil && preview.ID == item.ID && preview.At == item.At {
		card.art = preview.Image
		card.note = contentMeta(item, contentSource(preview.URL))
	}
	s.layer(hero, card, func(v *View) { contentFeature(v, hero, card) })
	if len(rows) == 1 {
		return
	}
	listTitle := choose(m.Page == "recipes", "Recipe collection", "Article library")
	heading := rect(body.Min.X, body.Min.Y-52, body.Dx(), 47)
	s.layer(heading, listTitle, func(v *View) {
		label(v, heading.Min.X+2, heading.Min.Y+24, 32, heading.Dx(), true, false, softInk, listTitle)
	})
	rows = rows[1:]
	const rowHeight = 108
	body.Max.Y -= body.Dy() % rowHeight
	vp := s.vp
	vp.Bounds, vp.BandHeight, vp.Bands = body, 2*rowHeight, (len(rows)+1)/2
	vp.MaxOffset = max(0, len(rows)*rowHeight-body.Dy())
	vp.key = func(i int) any {
		var pair [2]contentCard
		for j, item := range rows[i*2 : min(len(rows), i*2+2)] {
			pair[j] = libraryCard(m.Page, item)
		}
		return pair
	}
	vp.identity = vp.key
	vp.paint = func(v *View, i int) {
		for j, item := range rows[2*i : min(len(rows), 2*i+2)] {
			r := rect(v.Rect.Min.X, v.Rect.Min.Y+j*rowHeight, v.Rect.Dx(), rowHeight-8)
			c := libraryCard(m.Page, item)
			softSolidCard(v, r, choose(c.icon == "recipes", softPeach, softLavender))
			x, y := r.Min.X, r.Min.Y
			softArt(v, c.icon, x+49, y+47, 66)
			softParagraph(v, rect(x+97, y+10, r.Dx()-147, 58), 24, softInk, true, c.name)
			label(v, x+97, y+78, 19, r.Dx()-147, false, false, softNav, c.note)
			softChevron(v, r.Max.X-24, y+45)
			v.hit(x, y, r.Dx(), r.Dy()-4, "content/"+c.id)
		}
	}
}

func contentFeature(v *View, r image.Rectangle, item contentCard) {
	tone := choose(item.icon == "recipes", softPeach, softLavender)
	softSolidCard(v, r, tone)
	x, y := r.Min.X+22, r.Min.Y+20
	if r.Dx() < 500 {
		photo := rect(x, y, r.Dx()-48, choose(item.art == nil, 215, 218))
		if item.art != nil {
			contentPhoto(v, photo, item.art)
		} else {
			v.box(photo.Min.X, photo.Min.Y, photo.Dx(), photo.Dy(), 17, 0xf7ecfb, 1, false)
			softArt(v, item.icon, photo.Min.X+photo.Dx()/2, photo.Min.Y+photo.Dy()/2, 170)
		}
		y = photo.Max.Y + 19
		label(v, x, y+11, 20, r.Dx()-54, true, false, softNav, item.note)
		softParagraph(v, rect(x, y+30, r.Dx()-52, 153), 34, softInk, true, item.name)
	} else {
		photo := rect(x, y+4, 285, r.Dy()-54)
		if item.art != nil {
			contentPhoto(v, photo, item.art)
		} else {
			v.box(photo.Min.X, photo.Min.Y, photo.Dx(), photo.Dy(), 17, 0xf7ecfb, 1, false)
			softArt(v, item.icon, photo.Min.X+photo.Dx()/2, photo.Min.Y+photo.Dy()/2, 162)
		}
		x = photo.Max.X + 27
		label(v, x, y+23, 20, r.Max.X-x-29, true, false, softNav, item.note)
		softParagraph(v, rect(x, y+50, r.Max.X-x-30, 152), 33, softInk, true, item.name)
	}
	label(v, x, r.Max.Y-35, 22, r.Max.X-x-46, true, false, softInk, choose(item.icon == "recipes", "Open recipe", "Read article"))
	softChevron(v, r.Max.X-28, r.Max.Y-35)
	v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy()-4, "content/"+item.id)
}

// Measure against the same face and bounds as label. Break unusually long
// tokens at rune boundaries. Keep paragraphs independent for spacing.
func contentWrap(text string, size, width int) []string {
	face := softFace(size, false)
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" {
			next := line + " " + word
			if softWidth(face, next) <= width {
				line = next
				continue
			}
			lines = append(lines, line)
			line = ""
		}
		for softWidth(face, word) > width {
			end := softPrefix(face, word, "", width)
			if end == 0 {
				break
			}
			lines = append(lines, word[:end])
			word = word[end:]
		}
		line = word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

type readerLine struct {
	y    int
	text string
}

type readerLayout struct {
	detail      *AppReply
	w, h, photo int
	pages       [][]readerLine
}

var readerLayouts [2]readerLayout // painter lock

func readerPagination(detail *AppReply, width, height, photo int) [][]readerLine {
	var pages [][]readerLine
	var page []readerLine
	y := photo
	for _, paragraph := range detail.Paragraphs {
		if interrupted() {
			return nil
		}
		lines := contentWrap(paragraph, 27, width)
		for _, line := range lines {
			if y+36 > height && len(page) != 0 {
				pages = append(pages, page)
				page, y = nil, 0
			}
			page = append(page, readerLine{y + 18, line})
			y += 36
		}
		if len(lines) > 0 {
			y += 15
		}
	}
	if len(page) > 0 {
		pages = append(pages, page)
	}
	return pages
}

func (s *softScene) readerArticle(root *View, area image.Rectangle) {
	m, h := s.m, s.m.HouseApps
	r := h.Detail
	x, y, w := area.Min.X, area.Min.Y, area.Dx()
	heading := rect(x, y, w, choose(m.Portrait, 173, 125))
	s.layer(heading, r, func(v *View) {
		softParagraph(v, rect(x+4, y+5, w-8, choose(m.Portrait, 123, 86)), choose(m.Portrait, 36, 39), softInk, true, fallback(r.Name, "Shared page"))
		source := contentMeta(r.AppContent, r.URL)
		label(v, x+5, heading.Max.Y-19, 23, w-10, false, false, softNav, source)
	})
	rail, body := image.Rect(x, heading.Max.Y+10, x+230, area.Max.Y),
		image.Rect(x+255, heading.Max.Y+10, area.Max.X, area.Max.Y)
	if m.Portrait {
		rail = rect(x, heading.Max.Y+4, w, 65)
		body = image.Rect(x, rail.Max.Y+15, area.Max.X, area.Max.Y)
	}
	margin := choose(m.Portrait, 28, 47)
	measure := min(body.Dx()-2*margin, 800)
	left := body.Min.X + (body.Dx()-measure)/2
	photo := 0
	if h.Art != nil {
		photo = choose(m.Portrait, 249, 174)
	}
	height := body.Dy() - 40
	cache := &readerLayouts[choose(m.Portrait, 1, 0)]
	if cache.detail != r || cache.w != measure || cache.h != height || cache.photo != photo {
		pages := readerPagination(r, measure, height, photo)
		if interrupted() {
			return
		}
		*cache = readerLayout{r, measure, height, photo, pages}
	}
	total := len(cache.pages)
	p := min(h.StepPage, max(0, total-1))
	nav := func(page int) string {
		if total == 0 || page < 0 || page >= total {
			return ""
		}
		return "reader-page/" + strconv.Itoa(page)
	}
	root.contentSwipes = [2]string{nav(p - 1), nav(p + 1)}
	s.readerControls(rail, p, total, root.contentSwipes)
	key := struct {
		detail *AppReply
		art    *image.RGBA
		page   int
	}{r, h.Art, p}
	s.layer(body, key, func(v *View) {
		softSolidCard(v, body, 0xfffbf6)
		top := body.Min.Y + 16
		if p == 0 && h.Art != nil {
			contentPhoto(v, rect(left, top, measure, photo-19), h.Art)
		}
		if total == 0 {
			softParagraph(v, rect(left, top+photo+16, measure, body.Max.Y-top-photo-38), 27, softInk, true, fallback(r.Status, "No readable text"))
			return
		}
		for _, line := range cache.pages[p] {
			label(v, left, top+line.y, 27, measure, false, false, softInk, line.text)
		}
	})
}

func (s *softScene) readerControls(r image.Rectangle, p, total int, actions [2]string) {
	h := s.m.HouseApps
	key := struct {
		p, total int
		busy     bool
		status   string
	}{p, total, h.Busy, h.Status}
	s.layer(r, key, func(v *View) {
		x, y := r.Min.X, r.Min.Y
		softSolidCard(v, r, softLavender)
		progress := ""
		if total > 0 {
			progress = "Page " + strconv.Itoa(p+1) + " of " + strconv.Itoa(total)
		}
		remove := choose(h.Busy, "", "Remove shared page")
		if s.m.Portrait {
			label(v, x+17, y+30, 22, 161, true, false, softInk, fallback(progress, "Shared link"))
			if actions[0] != "" {
				softChip(v, rect(x+183, y+5, 123, 51), "Previous", actions[0], 19, false)
			}
			if actions[1] != "" {
				softChip(v, rect(x+319, y+5, 100, 51), "Next", actions[1], 19, true)
			}
			softParagraph(v, rect(x+432, y+3, 158, 57), 17, softNav, false, h.Status)
			softChip(v, rect(r.Max.X-135, y+5, 120, 51), "Remove", remove, 19, false)
			return
		}
		label(v, x+17, y+32, 26, r.Dx()-34, true, false, softInk, fallback(progress, "Shared link"))
		if actions[0] != "" {
			softChip(v, rect(x+15, y+61, r.Dx()-34, 57), "Previous page", actions[0], 22, false)
		}
		if actions[1] != "" {
			softChip(v, rect(x+15, y+130, r.Dx()-34, 57), "Next page", actions[1], 22, true)
		}
		softParagraph(v, rect(x+17, r.Max.Y-156, r.Dx()-40, 79), 20, softNav, false, h.Status)
		softChip(v, rect(x+15, r.Max.Y-70, r.Dx()-34, 54), "Remove", remove, 21, false)
	})
}

type contentLine struct {
	text, action string
	bold         bool
	marker       string
}

func appendContentLines(out []contentLine, text string, size, width int, marker, action string) []contentLine {
	for _, line := range contentWrap(text, size, width) {
		out = append(out, contentLine{text: line, marker: marker, action: action})
		marker = ""
	}
	return out
}

// Use a fixed number of measured lines per band so one long ingredient or
// instruction can cross a band boundary without rebuilding a larger texture.
func (s *softScene) contentTextViewport(r image.Rectangle, lines []contentLine, size, tone int) {
	const perBand = 4
	height := size + 13
	if r.Dy() >= height {
		r.Max.Y -= r.Dy() % height
	}
	vp := s.vp
	vp.Bounds, vp.BandHeight, vp.Bands = r, perBand*height, (len(lines)+perBand-1)/perBand
	vp.MaxOffset = max(0, len(lines)*height-r.Dy())
	vp.key = func(i int) any {
		var band [perBand]contentLine
		copy(band[:], lines[i*perBand:min(len(lines), (i+1)*perBand)])
		return struct {
			band       [perBand]contentLine
			size, tone int
		}{band, size, tone}
	}
	vp.identity = vp.key
	vp.paint = func(v *View, i int) {
		x, y := v.Rect.Min.X, v.Rect.Min.Y
		for j, line := range lines[i*perBand : min(len(lines), (i+1)*perBand)] {
			top := y + j*height
			v.box(x, top, r.Dx(), height, 0, tone, 1, false)
			label(v, x+16, top+height/2, 19, 37, true, false, softNav, line.marker)
			textX := x + 56
			if line.bold {
				textX = x + 19
			}
			label(v, textX, top+height/2, size, r.Max.X-textX-26, line.bold, false, softInk, line.text)
			if line.action != "" {
				if line.marker != "" {
					softChevron(v, r.Max.X-19, top+height/2)
				}
				v.hit(x, top, r.Dx(), height, line.action)
			}
		}
	}
}

func (s *softScene) recipeDetail(area image.Rectangle) {
	m, h := s.m, s.m.HouseApps
	r := h.Detail
	x, y := area.Min.X, area.Min.Y
	hero, tools := rect(x, y, 451, 369), rect(x, y+387, 451, area.Dy()-387)
	body := image.Rect(x+478, y, area.Max.X, area.Max.Y)
	if m.Portrait {
		hero, tools = rect(x, y, area.Dx(), 300), rect(x, y+318, area.Dx(), 130)
		body = image.Rect(x, tools.Max.Y+22, area.Max.X, area.Max.Y)
	}
	key := struct {
		detail *AppReply
		art    *image.RGBA
	}{r, h.Art}
	s.layer(hero, key, func(v *View) {
		softSolidCard(v, hero, softPeach)
		tx, ty := x+20, y+21
		if m.Portrait {
			if h.Art != nil {
				contentPhoto(v, rect(x+19, y+19, 288, 258), h.Art)
				tx += 311
			} else {
				softArt(v, "recipes", x+109, y+145, 154)
				tx += 192
			}
			label(v, tx, ty+14, 21, hero.Max.X-tx-24, true, false, softNav, contentMeta(r.AppContent, contentSource(r.URL)))
			softParagraph(v, rect(tx, ty+37, hero.Max.X-tx-23, 152), 32, softInk, true, r.Name)
			softParagraph(v, rect(tx, ty+185, hero.Max.X-tx-23, 83), 20, softNav, false, r.Description)
			return
		}
		if h.Art != nil {
			contentPhoto(v, rect(x+19, y+19, hero.Dx()-43, 142), h.Art)
			ty += 153
		} else {
			softArt(v, "recipes", x+92, y+89, 123)
			ty += 131
		}
		label(v, tx, ty+8, 20, hero.Dx()-47, true, false, softNav, contentMeta(r.AppContent, contentSource(r.URL)))
		softParagraph(v, rect(tx, ty+22, hero.Dx()-43, hero.Max.Y-ty-37), 33, softInk, true, r.Name)
	})
	s.recipeActions(tools)
	lines := []contentLine{{text: "Ingredients", bold: true}}
	width := body.Dx() - 93
	for i, ingredient := range r.Ingredients {
		scaled := scaleIngredient(ingredient, h.Scale)
		start := len(lines)
		lines = appendContentLines(lines, scaled, 24, width, "•", "")
		if len(lines)-start > 1 && !h.Busy {
			for n := start; n < len(lines); n++ {
				lines[n].action = "ingredient/" + strconv.Itoa(i)
			}
		}
	}
	if len(r.Steps) > 0 {
		lines = append(lines, contentLine{}, contentLine{text: "Instructions", bold: true})
		for i, step := range r.Steps {
			if i != 0 {
				lines = append(lines, contentLine{})
			}
			lines = appendContentLines(lines, step, 24, width, strconv.Itoa(i+1)+".", "")
		}
	}
	s.contentTextViewport(body, lines, 24, 0xfffbf6)
}

func (s *softScene) recipeActions(r image.Rectangle) {
	m, h := s.m, s.m.HouseApps
	d := h.Detail
	key := struct {
		detail *AppReply
		scale  int
		busy   bool
		status string
	}{d, h.Scale, h.Busy, h.Status}
	s.layer(r, key, func(v *View) {
		softSolidCard(v, r, softMint)
		x, y := r.Min.X, r.Min.Y
		label(v, x+16, y+25, 22, r.Dx()-213, true, false, softInk, fallback(d.Yield, "Ingredient scaling"))
		multiplier := strconv.FormatFloat(float64(h.Scale)/2, 'f', -1, 64) + "×"
		right := r.Max.X - 16
		softChip(v, rect(right-167, y+9, 57, 51), "−", choose(h.Scale > 1 && !h.Busy, "Scale less", ""), 25, false)
		label(v, right-83, y+34, 22, 51, true, true, softInk, multiplier)
		softChip(v, rect(right-56, y+9, 53, 51), "+", choose(h.Scale < 12 && !h.Busy, "Scale more", ""), 25, false)
		if h.Status != "" && !m.Portrait {
			label(v, x+17, y+66, 19, r.Dx()-36, false, false, softNav, h.Status)
		} else if h.Status != "" {
			label(v, x+17, y+48, 17, r.Dx()-209, false, false, softNav, h.Status)
		} else {
			label(v, x+16, y+48, 17, r.Dx()-213, false, false, softNav, "Original yield")
		}
		left, top := x+14, r.Max.Y-64
		softChip(v, rect(left, top, 100, 51), "Remove", choose(h.Busy, "", "Remove shared page"), 19, false)
		if !d.Saved {
			softChip(v, rect(left+109, top, 83, 51), "Save", choose(h.Busy, "", "app/save-content/"+d.ID), 19, false)
		}
		if len(d.Steps) > 0 {
			softChip(v, rect(r.Max.X-198, top, 180, 51), "Start cooking", "Cooking", 21, true)
		}
	})
}

func (s *softScene) ingredient(area image.Rectangle, i int) {
	r := s.m.HouseApps.Detail
	x := area.Min.X
	title := rect(x, area.Min.Y, area.Dx(), 112)
	s.layer(title, [2]string{r.Name, strconv.Itoa(i + 1)}, func(v *View) {
		label(v, x, title.Min.Y+28, 42, title.Dx(), true, false, softInk, "Ingredient "+strconv.Itoa(i+1))
		label(v, x, title.Min.Y+79, 24, title.Dx(), false, false, softNav, r.Name)
	})
	body := image.Rect(x, title.Max.Y+12, area.Max.X, area.Max.Y)
	lines := appendContentLines(nil, scaleIngredient(r.Ingredients[i], s.m.HouseApps.Scale), 30, body.Dx()-90, "", "")
	s.contentTextViewport(body, lines, 30, softPeach)
}

func (s *softScene) cooking(area image.Rectangle) {
	m, h := s.m, s.m.HouseApps
	r := h.Detail
	i := min(m.Nav.Offset, len(r.Steps)-1)
	x, y, w := area.Min.X, area.Min.Y, area.Dx()
	head := rect(x, y, w, choose(m.Portrait, 114, 89))
	step := "Step " + strconv.Itoa(i+1) + " of " + strconv.Itoa(len(r.Steps))
	s.layer(head, [2]string{step, r.Name}, func(v *View) {
		softParagraph(v, rect(x+1, y+4, w-2, head.Dy()-40), 31, softInk, true, r.Name)
		progressY := head.Max.Y - 25
		label(v, x+1, progressY, 26, 222, true, false, softNav, step)
		v.box(x+231, progressY-3, w-236, 8, 4, softLavender, 1, false)
		v.box(x+231, progressY-3, (w-236)*(i+1)/len(r.Steps), 8, 4, 0x6246ea, 1, false)
	})
	footer := rect(x, area.Max.Y-76, w, 76)
	body := image.Rect(x, head.Max.Y+14, area.Max.X-302, footer.Min.Y-14)
	utility := image.Rect(body.Max.X+20, body.Min.Y, area.Max.X, body.Min.Y+233)
	if m.Portrait {
		utility = rect(x, footer.Min.Y-149, w, 131)
		body = image.Rect(x, head.Max.Y+16, area.Max.X, utility.Min.Y-18)
	}
	key := struct {
		voice       bool
		status, say string
	}{m.Known && m.Voice && !m.Muted, h.Status, choose(m.Phase == "" || m.Phase == "Error", "Talk", "Stop")}
	s.layer(utility, key, func(v *View) {
		softSolidCard(v, utility, softPeach)
		x, y := utility.Min.X, utility.Min.Y
		softArt(v, "timers", x+51, y+44, 58)
		label(v, x+89, y+33, 26, utility.Dx()-107, true, false, softInk, choose(m.Portrait, "Cooking timer", "Timer"))
		if m.Portrait {
			softChip(v, rect(x+89, y+60, 214, 53), "Start 5 min timer", "Recipe timer", 20, false)
			if key.voice {
				softChip(v, rect(x+320, y+60, 107, 53), key.say, "Recipe voice", 20, false)
			}
			softParagraph(v, rect(x+447, y+48, utility.Dx()-472, 74), 19, softNav, false, h.Status)
			return
		}
		softChip(v, rect(x+16, y+68, utility.Dx()-36, 51), "Start 5 min timer", "Recipe timer", 20, false)
		if key.voice {
			softChip(v, rect(x+16, y+130, 103, 49), key.say, "Recipe voice", 20, false)
		}
		softParagraph(v, rect(x+17, y+181, utility.Dx()-38, 46), 18, softNav, false, h.Status)
	})
	last := i+1 == len(r.Steps)
	s.layer(footer, [2]bool{i > 0, last}, func(v *View) {
		if i > 0 {
			softChip(v, rect(x, footer.Min.Y+7, choose(m.Portrait, 229, 241), 65),
				"Previous step", "Previous step", 24, false)
		}
		label := choose(last, "Finish cooking", "Next step")
		softChip(v, rect(footer.Max.X-245, footer.Min.Y+7, 245, 65), label, label, 24, true)
	})
	lines := appendContentLines(nil, r.Steps[i], 31, body.Dx()-90, "", "")
	s.contentTextViewport(body, lines, 31, 0xfffbf6)
}
