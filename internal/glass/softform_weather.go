//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"image/draw"
	"strconv"
	"strings"
	"time"

	xd "golang.org/x/image/draw"
)

const WeatherForecastRowHeight = 101

func weatherTone(condition string) int {
	switch weatherField(condition) {
	case sky:
		return softPeach
	case rain:
		return softSkyBlue
	case snow:
		return 0xe5f2fc
	case night, storm:
		return softLavender
	default:
		return 0xe6e5f8
	}
}

var weatherIllustrations [10]*image.RGBA // painter lock

func softWeatherArt(v *View, x, y, size int, condition string) {
	kind := 0
	switch weatherField(condition) {
	case sky:
		kind = choose(strings.HasPrefix(condition, "partly"), 2, 1)
	case clouds:
		kind = choose(condition == "fog", 8, 3)
	case rain:
		kind = 4
	case snow:
		kind = 5
	case storm:
		kind = 6
	case night:
		kind = choose(condition == "clear night", 7, 9)
	}
	if kind == 0 {
		softArt(v, "weather-offline", x, y, size)
		return
	}
	art := weatherIllustrations[kind]
	if art == nil {
		dst := &View{canvas: canvas{image.NewRGBA(rect(0, 0, 160, 160))}}
		fill := func(x, y, w, h, radius, tone int) {
			dst.solidRounded(rect(x, y, w, h), radius, tone)
		}
		if kind == 1 || kind == 2 {
			cx, cy := choose(kind == 1, 80, 57), choose(kind == 1, 80, 59)
			for _, d := range [...]image.Point{{0, 1}, {0, -1}, {1, 0}, {-1, 0}, {1, 1}, {-1, -1}, {-1, 1}, {1, -1}} {
				a, b := choose(d.X*d.Y == 0, 39, 28), choose(d.X*d.Y == 0, 56, 40)
				dst.line(cx+d.X*a, cy+d.Y*a, cx+d.X*b, cy+d.Y*b, 5, 0xd59330)
			}
			fill(cx-33, cy-33, 66, 66, 33, softInk)
			fill(cx-28, cy-28, 56, 56, 28, 0xffce57)
		}
		if kind == 7 || kind == 9 {
			fill(30, 22, 77, 77, 39, softInk)
			fill(35, 27, 67, 67, 34, 0xffdf7c)
			// Cut away the upper rim using a transparent circle.
			for j := 12; j < 70; j++ {
				for i := 56; i < 122; i++ {
					if (i-87)*(i-87)+(j-37)*(j-37) < 31*31 {
						dst.RGBA.SetRGBA(i, j, softColor(0))
						dst.Pix[dst.PixOffset(i, j)+3] = 0
					}
				}
			}
			dst.line(117, 32, 133, 32, 3, 0x695197)
			dst.line(125, 24, 125, 40, 3, 0x695197)
		}
		if kind != 1 && kind != 7 {
			off := choose(kind == 2 || kind == 9, 14, 0)
			cloud := choose(kind == 6, 0xc5b3ef, 0xf8f9ff)
			fill(21+off, 65, 116, 53, 25, softInk)
			fill(46+off, 42, 65, 66, 32, softInk)
			fill(26+off, 70, 106, 43, 20, cloud)
			fill(51+off, 47, 55, 55, 27, cloud)
			fill(47+off, 91, 73, 14, 7, choose(kind == 6, 0xada0dd, 0xd4e5fa))
		}
		switch kind {
		case 4:
			for i := range 3 {
				dst.line(53+i*29, 124, 45+i*29, 140, 6, 0x4073c6)
			}
		case 5:
			for i := range 3 {
				cx := 48 + i*31
				dst.line(cx-7, 134, cx+7, 134, 3, 0x557fbe)
				dst.line(cx, 127, cx, 141, 3, 0x557fbe)
				dst.line(cx-5, 129, cx+5, 139, 3, 0x557fbe)
			}
		case 6:
			dst.line(88, 108, 71, 131, 12, softInk)
			dst.line(71, 131, 86, 130, 12, softInk)
			dst.line(86, 130, 72, 151, 12, softInk)
			dst.line(88, 108, 71, 131, 7, 0xffd261)
			dst.line(71, 131, 86, 130, 7, 0xffd261)
			dst.line(86, 130, 72, 151, 7, 0xffd261)
		case 8:
			fill(26, 123, 95, 5, 2, 0x8a86b5)
			fill(46, 135, 91, 5, 2, 0x8a86b5)
		}
		art = dst.RGBA
		weatherIllustrations[kind] = art
	}
	xd.ApproxBiLinear.Scale(v.RGBA, rect(x-size/2, y-size/2, size, size), art, art.Bounds(), draw.Over, nil)
}

func weatherTemp(raw string) string {
	digits, unit := temperatureParts(raw)
	if digits == "" {
		return fallback(strings.TrimSpace(raw), "—")
	}
	return strings.Replace(digits, "-", "−", 1) + "°" + unit
}

func weatherValue(v *View, x, y, size, width int, value string) {
	for size > 34 && softWidth(softFace(size, true), value) > width {
		size--
	}
	label(v, x, y, size, width, true, false, softInk, value)
}

func weatherStatus(a Conditions) string {
	if a.State == "Stale" {
		return "Stale · Last known reading"
	}
	if a.Title != "" {
		return skyName(a.Title)
	}
	switch a.State {
	case "Disconnected":
		return "Offline"
	case "Loading":
		return "Loading weather"
	}
	return fallback(a.State, "Weather unavailable")
}

func weatherRange(d ForecastDay) string {
	if d.High == "" && d.Low == "" {
		return ""
	}
	return "High " + weatherTemp(d.High) + "  ·  Low " + weatherTemp(d.Low)
}

func (s *softScene) weatherSoft(now time.Time) {
	m := s.m
	a := m.Day.Weather
	a.DayCount = max(0, min(a.DayCount, len(a.Days)))
	a.HourCount = max(0, min(a.HourCount, len(a.Hours)))
	p := m.Portrait
	w := choose(p, 744, 1216)
	switch m.Nav.route() {
	case "":
		hero, body := rect(32, 108, 480, 572), rect(536, 108, 712, 572)
		if p {
			hero, body = rect(28, 108, w, 398), rect(28, 529, w, 617)
		}
		s.weatherHero(hero, a, now)
		if a.HourCount > 0 {
			hourly := rect(body.Min.X, body.Min.Y, body.Dx(), choose(p, 189, 179))
			s.weatherHourlyPreview(hourly, a)
			body.Min.Y = hourly.Max.Y + 19
		}
		s.weatherForecast(body, a, false, true)
	case "Hourly", "Daily forecast", "Warning", "Day details", "Weather settings", "Radar":
		side, body := rect(32, 108, 330, 572), rect(386, 108, 862, 572)
		if p {
			height := choose(m.Nav.route() == "Warning", 184, 205)
			side, body = rect(28, 108, w, height), rect(28, 108+height+21, w, 1038-height-21)
		}
		s.weatherSummary(side, a)
		switch m.Nav.route() {
		case "Hourly", "Daily forecast":
			s.weatherForecast(body, a, m.Nav.route() == "Hourly", false)
		case "Day details":
			s.weatherDayDetails(body, a)
		case "Warning":
			s.weatherWarning(body, a)
		case "Weather settings":
			s.weatherSources(body, a)
		case "Radar":
			s.weatherRadar(body, a)
		}
	}
}

func (s *softScene) weatherHero(r image.Rectangle, a Conditions, now time.Time) {
	p := s.m.Portrait
	x, y, w := r.Min.X, r.Min.Y, r.Dx()
	tone := weatherTone(a.Title)
	s.layer(r, tone, func(v *View) { softSolidCard(v, r, tone) })
	highlow, station := "", a.Station
	if a.State != "Stale" && a.Title != "" {
		if station != "" {
			highlow = weatherRange(a.Observed)
		}
		if highlow == "" && s.m.Day.ClockValid && a.DayCount > 0 && a.Days[0].Date == now.Format("Mon 2") {
			highlow = weatherRange(a.Days[0])
		}
	} else {
		station = ""
	}
	condition := fallback(a.Title, "")
	reading := rect(x+20, y+16, w-44, choose(p, 207, 298))
	s.layer(reading, [6]string{a.Entity, a.Temperature, condition, a.State, highlow, station}, func(v *View) {
		label(v, x+23, y+32, 22, w-48, true, false, softNav, fallback(a.Entity, "Current conditions"))
		artSize := choose(p, 230, 169)
		softWeatherArt(v, r.Max.X-artSize/2-22, y+choose(p, 119, 139), artSize, condition)
		tx := x + 21
		labelWidth := w - artSize - 52
		if a.Title != "" {
			weatherValue(v, tx, y+choose(p, 99, 113), choose(p, 90, 88), labelWidth, weatherTemp(a.Temperature))
			softParagraph(v, rect(tx, y+147, labelWidth, choose(p, 61, 77)), choose(p, 25, 29), softInk, true, skyName(a.Title))
		} else {
			softParagraph(v, rect(tx, y+84, labelWidth, 84), 36, softInk, true, weatherStatus(a))
		}
		if !p {
			label(v, tx, y+241, 23, w-44, true, false, softInk, highlow)
			label(v, tx, y+274, 18, w-44, false, false, softNav, fallback(station, choose(a.State == "Stale", weatherStatus(a), "")))
		}
	})
	if p {
		band := rect(x+22, y+206, w-47, 43)
		s.layer(band, [3]string{highlow, station, a.State}, func(v *View) {
			label(v, x+22, y+224, 21, 343, true, false, softInk, fallback(highlow, choose(a.State == "Stale", weatherStatus(a), "")))
			label(v, x+384, y+224, 18, w-408, false, false, softNav, station)
		})
	}
	metrics := rect(x+15, y+choose(p, 252, 329), w-31, 81)
	s.layer(metrics, [3]string{a.Feels, a.Humidity, a.Wind}, func(v *View) {
		step := metrics.Dx() / 3
		for i, item := range [3][2]string{{"Feels like", weatherTemp(a.Feels)}, {"Humidity", fallback(a.Humidity, "—")}, {"Wind", fallback(a.Wind, "—")}} {
			r := rect(metrics.Min.X+i*step, metrics.Min.Y, step-7, 74)
			softSolidCard(v, r, 0xfffbf6)
			label(v, r.Min.X+12, r.Min.Y+20, 17, r.Dx()-24, true, false, softNav, item[0])
			label(v, r.Min.X+12, r.Min.Y+49, 25, r.Dx()-24, true, false, softInk, item[1])
		}
	})
	s.weatherActions(rect(x+17, r.Max.Y-choose(p, 62, 144), w-38, choose(p, 56, 127)), a, p)
}

func (s *softScene) weatherActions(r image.Rectangle, a Conditions, single bool) {
	warning := a.WarningID != ""
	s.layer(r, [2]string{a.WarningID, a.Warning}, func(v *View) {
		x, y, w := r.Min.X, r.Min.Y, r.Dx()
		buttonY := y
		if !single && warning {
			softChip(v, rect(x, y, w, 54), fallback(a.Warning, "Weather alert"), "Warning", 21, true)
			buttonY += 62
		} else if !single {
			buttonY += 32
		}
		b := choose(single && warning, (w-23)/3, (w-12)/2)
		softChip(v, rect(x, buttonY, b, 51), "Radar", "Radar", 20, false)
		softChip(v, rect(x+b+11, buttonY, b, 51), "Weather sources", "Weather settings", 19, false)
		if single && warning {
			softChip(v, rect(x+2*(b+11), buttonY, b, 51), "Weather alert", "Warning", 20, true)
		}
	})
}

func (s *softScene) weatherSummary(r image.Rectangle, a Conditions) {
	p := s.m.Portrait
	x, y, w := r.Min.X, r.Min.Y, r.Dx()
	key := [4]string{a.Title, a.Temperature, a.Entity, a.State}
	s.layer(r, key, func(v *View) {
		softSolidCard(v, r, weatherTone(a.Title))
		source := fallback(a.Entity, "Current conditions")
		if p {
			label(v, x+19, y+31, 23, w-42, true, false, softNav, source)
			softWeatherArt(v, r.Max.X-115, y+92, 156, a.Title)
			weatherValue(v, x+18, y+90, 64, w-211, choose(a.Title == "", weatherStatus(a), weatherTemp(a.Temperature)))
			label(v, x+22, y+147, 22, w-220, true, false, softInk, choose(a.Title == "", "", weatherStatus(a)))
		} else {
			softParagraph(v, rect(x+19, y+16, w-42, 57), 23, softNav, true, source)
			softWeatherArt(v, x+w/2, y+166, 181, a.Title)
			weatherValue(v, x+19, y+316, 69, w-43, choose(a.Title == "", weatherStatus(a), weatherTemp(a.Temperature)))
			softParagraph(v, rect(x+20, y+361, w-42, 98), 25, softInk, true, choose(a.Title == "", "", weatherStatus(a)))
		}
	})
}

func (s *softScene) weatherHourlyPreview(r image.Rectangle, a Conditions) {
	count := min(a.HourCount, 4)
	key := a.Hours
	s.layer(r, struct {
		hours [24]Hour
		count int
	}{key, count}, func(v *View) {
		x, y, w := r.Min.X, r.Min.Y, r.Dx()
		label(v, x, y+25, 34, w-148, true, false, softInk, "Hourly")
		softChip(v, rect(r.Max.X-139, y+1, 139, 50), "All hours", "Hourly", 20, false)
		step := (w + 9) / count
		for i, h := range a.Hours[:count] {
			card := rect(x+i*step, y+57, step-9, r.Dy()-57)
			cx := card.Min.X + card.Dx()/2
			softSolidCard(v, card, weatherTone(h.Condition))
			label(v, cx, card.Min.Y+21, 18, card.Dx()-16, true, true, softInk, h.Time)
			softWeatherArt(v, cx-7, card.Min.Y+61, 62, h.Condition)
			label(v, cx, card.Max.Y-24, 22, card.Dx()-13, true, true, softInk, weatherTemp(h.Temperature))
			v.hit(card.Min.X, card.Min.Y, card.Dx(), card.Dy(), "from/"+strconv.Itoa(i))
		}
	})
}

func (s *softScene) weatherForecast(r image.Rectangle, a Conditions, hourly, preview bool) {
	title, count := choose(hourly, "Hourly forecast", "Daily forecast"), choose(hourly, a.HourCount, a.DayCount)
	x, y, w := r.Min.X, r.Min.Y, r.Dx()
	head := rect(x, y, w, 61)
	key := struct {
		title, source   string
		hourly, preview bool
		days, hours     int
	}{title, a.Forecast, hourly, preview, a.DayCount, a.HourCount}
	s.layer(head, key, func(v *View) {
		label(v, x, y+27, 35, w-164, true, false, softInk, title)
		if preview && a.DayCount > 0 {
			softChip(v, rect(r.Max.X-134, y+3, 134, 52), "All days", "Daily forecast", 20, false)
		} else if !hourly && a.HourCount > 0 {
			softChip(v, rect(r.Max.X-134, y+3, 134, 52), "Hourly", "Hourly", 20, false)
		}
	})
	const row = WeatherForecastRowHeight
	r.Min.Y += 61
	if count == 0 {
		s.layer(r, title, func(v *View) {
			softSolidCard(v, r, softLavender)
			label(v, r.Min.X+20, r.Min.Y+50, 28, r.Dx()-44, true, false, softInk, title+" unavailable")
		})
		return
	}
	if !preview && !hourly && a.Forecast != "" {
		note := rect(x, r.Min.Y, w, 40)
		s.layer(note, a.Forecast, func(v *View) {
			label(v, x, note.Min.Y+15, 21, w, false, false, softNav, a.Forecast)
		})
		r.Min.Y += 40
	}
	if r.Dy() >= row {
		r.Max.Y -= r.Dy() % row
	}
	vp := s.vp
	vp.Bounds, vp.Bands, vp.BandHeight = r, count, row
	vp.MaxOffset = max(0, count*row-r.Dy())
	vp.key = func(i int) any {
		if hourly {
			return a.Hours[i]
		}
		return a.Days[i]
	}
	vp.identity = vp.key
	vp.paint = func(v *View, i int) {
		date, condition, hi, lo, action := "", "", "", "", ""
		if hourly {
			h := a.Hours[i]
			date, condition, hi, lo = h.Time, h.Condition, weatherTemp(h.Temperature), fallback(h.Chance, "—")
		} else {
			d := a.Days[i]
			date, condition, hi, lo, action = d.Date, d.Condition, weatherTemp(d.High), weatherTemp(d.Low), "forecast/"+strconv.Itoa(i)
		}
		card := rect(x, v.Rect.Min.Y, w, row-8)
		y := card.Min.Y
		softSolidCard(v, card, weatherTone(condition))
		softWeatherArt(v, x+58, y+46, 77, condition)
		label(v, x+112, y+27, 25, w-341, true, false, softInk, date)
		label(v, x+112, y+62, 21, w-341, false, false, softInk, skyName(condition))
		hw := 81
		label(v, card.Max.X-169, y+24, 16, hw, true, true, softNav, choose(hourly, "Temp.", "High"))
		label(v, card.Max.X-169, y+57, 25, hw, true, true, softInk, hi)
		label(v, card.Max.X-80, y+24, 16, hw, true, true, softNav, choose(hourly, "Rain chance", "Low"))
		label(v, card.Max.X-80, y+57, 25, hw, true, true, softInk, lo)
		if action != "" {
			softChevron(v, card.Max.X-23, y+45)
			v.hit(x, y, w, card.Dy(), action)
		}
	}
}

func (s *softScene) weatherDayDetails(r image.Rectangle, a Conditions) {
	for _, d := range a.Days[:min(a.DayCount, len(a.Days))] {
		if d.Date == "" || d.Date != s.m.Nav.Selected {
			continue
		}
		target := ""
		for i, h := range a.Hours[:min(a.HourCount, len(a.Hours))] {
			if strings.HasPrefix(h.Time, strings.SplitN(d.Date, " ", 2)[0]+" ") {
				target = "from/" + strconv.Itoa(i)
				break
			}
		}
		key := struct {
			day            ForecastDay
			source, target string
		}{d, a.Forecast, target}
		s.layer(r, key, func(v *View) {
			softSolidCard(v, r, weatherTone(d.Condition))
			x, y := r.Min.X, r.Min.Y
			label(v, x+24, y+50, 45, r.Dx()-48, true, false, softInk, d.Date)
			softWeatherArt(v, x+r.Dx()/2, y+191, 181, d.Condition)
			softParagraph(v, rect(x+29, y+286, r.Dx()-63, 86), 33, softInk, true, skyName(d.Condition))
			label(v, x+29, y+379, 29, r.Dx()-60, true, false, softInk, weatherRange(d))
			label(v, x+29, y+421, 21, r.Dx()-60, false, false, softNav, a.Forecast)
			if target != "" {
				softChip(v, rect(x+24, y+461, 226, 56), "See hourly forecast", target, 20, true)
			}
		})
		return
	}
	s.layer(r, nil, func(v *View) {
		softSolidCard(v, r, softLavender)
		label(v, r.Min.X+22, r.Min.Y+48, 28, r.Dx()-45, true, false, softInk, "Forecast no longer available")
	})
}

func (s *softScene) weatherSources(r image.Rectangle, a Conditions) {
	status := s.m.Tools.Hint
	warning := choose(a.WarningID != "", "Active", choose(a.AlertsCurrent, "None active", "Feed unavailable"))
	value := [4]string{fallback(a.Entity, fallback(a.State, "Unavailable")), fallback(a.Forecast, "Unavailable"), warning, fallback(a.Station, "Unavailable")}
	s.layer(r, struct {
		value  [4]string
		status string
	}{value, status}, func(v *View) {
		softSolidCard(v, r, softLavender)
		x, y, w := r.Min.X, r.Min.Y, r.Dx()
		label(v, x+23, y+40, 37, w-48, true, false, softInk, "Weather sources")
		for i, name := range [4]string{"Current conditions", "Forecast", "Weather warnings", "Observed high / low"} {
			row := rect(x+19, y+80+i*76, w-41, 65)
			softSolidCard(v, row, 0xfffbf6)
			label(v, row.Min.X+14, row.Min.Y+30, 21, 248, true, false, softInk, name)
			label(v, row.Min.X+270, row.Min.Y+30, 21, row.Dx()-299, false, false, softNav, value[i])
			if name == "Weather warnings" && a.WarningID != "" {
				softChevron(v, row.Max.X-24, row.Min.Y+30)
				v.hit(row.Min.X, row.Min.Y, row.Dx(), row.Dy(), "Warning")
			}
		}
		softParagraph(v, rect(x+23, y+390, w-49, 64), 21, softNav, false, "Sources and location are managed by Core and Home Assistant.")
		softChip(v, rect(x+22, y+474, 212, 55), "Refresh weather", "Refresh weather", 21, true)
		if status != "" {
			softParagraph(v, rect(x+251, y+473, w-279, 64), 21, softNav, true, status)
		}
	})
}

func (s *softScene) weatherWarning(r image.Rectangle, a Conditions) {
	x, y, w := r.Min.X, r.Min.Y, r.Dx()
	if a.WarningID == "" {
		s.layer(r, nil, func(v *View) {
			softSolidCard(v, r, softPeach)
			label(v, x+25, y+54, 32, w-50, true, false, softInk, "Warning no longer active")
		})
		return
	}
	head := rect(x, y, w, 131)
	key := [3]string{a.WarningID, a.Warning, a.Severity}
	s.layer(head, key, func(v *View) {
		softSolidCard(v, head, softRose)
		softArt(v, "Notifications", x+61, y+61, 77)
		label(v, x+117, y+25, 21, w-141, true, false, 0x8b203c, choose(a.Severity == "", "Weather alert", a.Severity+" · Weather alert"))
		softParagraph(v, rect(x+117, y+49, w-143, 76), 32, softInk, true, fallback(a.Warning, "Weather warning"))
	})
	footer := rect(x, r.Max.Y-63, w, 63)
	s.layer(footer, nil, func(v *View) {
		softChip(v, rect(x, footer.Min.Y+4, 135, 54), "Radar", "Radar", 21, false)
		softChip(v, rect(footer.Max.X-222, footer.Min.Y+4, 220, 54), "Acknowledge", "Dismiss warning", 21, true)
	})
	body := image.Rect(x, head.Max.Y+16, r.Max.X, footer.Min.Y-13)
	var lines []contentLine
	add := func(text string) {
		if text != "" {
			if len(lines) > 0 {
				lines = append(lines, contentLine{})
			}
			lines = appendContentLines(lines, text, 24, w-94, "", "")
		}
	}
	add(a.Headline)
	if _, rest := softWrap(a.Warning, 32, w-143, true); rest != "" {
		if _, more := softWrap(rest, 32, w-143, true); more != "" {
			add(a.Warning)
		}
	}
	add(a.Area)
	add(weatherAlertTime("Effective", a.Effective, s.m.Day.Zone, s.m.Day.Hours24))
	add(weatherAlertTime("Expires", a.Expires, s.m.Day.Zone, s.m.Day.Hours24))
	add(a.Instruction)
	if len(lines) == 0 {
		add("Alert details are unavailable")
	}
	s.contentTextViewport(body, lines, 24, 0xfffbf6)
}

func weatherAlertTime(label, value, zone string, hours24 bool) string {
	if value == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		if loc, err := time.LoadLocation(zone); err == nil {
			t = t.In(loc)
		}
		value = t.Format(choose(hours24, "Mon Jan 2, 15:04 MST", "Mon Jan 2, 3:04 PM MST"))
	}
	return label + " · " + value
}

func (s *softScene) weatherAcknowledgment(w, h int) {
	r := rect(w/2-305, h/2-140, 610, 280)
	s.layer(r, nil, func(v *View) {
		softSolidCard(v, r, softRose)
		label(v, w/2, r.Min.Y+62, 35, r.Dx()-48, true, true, softInk, "Acknowledge warning?")
		label(v, w/2, r.Min.Y+117, 22, r.Dx()-48, false, true, softInk, "This acknowledges the notification on this terminal.")
		softChip(v, rect(r.Min.X+22, r.Max.Y-87, 273, 61), "Keep", "Back", 23, false)
		softChip(v, rect(r.Max.X-301, r.Max.Y-87, 273, 61), "Confirm", "Confirm", 23, true)
	})
}

func (s *softScene) weatherRadar(r image.Rectangle, a Conditions) {
	x, y, w := r.Min.X, r.Min.Y, r.Dx()
	head := rect(x, y, w, 60)
	s.layer(head, a.RadarStatus, func(v *View) {
		label(v, x, y+24, 37, 169, true, false, softInk, "Radar")
		label(v, x+171, y+25, 22, w-175, false, false, softNav, fallback(a.RadarStatus, "Radar unavailable"))
	})
	if a.Radar == nil {
		body := rect(x, y+72, w, 233)
		s.layer(body, a.RadarStatus, func(v *View) {
			softSolidCard(v, body, softSkyBlue)
			softArt(v, "weather-offline", x+72, y+135, 88)
			label(v, x+132, y+131, 31, w-160, true, false, softInk, fallback(a.RadarStatus, "Radar unavailable"))
			if a.RadarStatus != "Loading radar" {
				softChip(v, rect(x+131, y+177, 162, 52), "Retry radar", "Retry radar", 20, false)
			}
		})
		return
	}
	mapRect := rect(x+(w-640)/2, y+65, 640, 360)
	s.layer(mapRect, a.Radar, func(v *View) {
		draw.Draw(v.RGBA, mapRect, a.Radar, a.Radar.Bounds().Min, draw.Src)
	})
	paused := s.m.Nav.Selected == "paused"
	key := struct {
		credit           string
		animated, paused bool
	}{a.Credit, a.Animated, paused}
	s.layer(rect(x, y+437, w, 130), key, func(v *View) {
		label(v, x, y+17+437, 19, 73, true, false, softInk, "Light")
		for i, tone := range []int{0x31a7d8, 0x1ca666, 0xf8c22d, 0xe7453d, 0xa83ac2} {
			v.solidRounded(rect(x+64+i*43, y+444, 38, 13), 4, tone)
		}
		label(v, x+284, y+450, 19, 81, true, false, softInk, "Heavy")
		label(v, x, y+491, 17, w, false, false, softNav, a.Credit)
		if a.Animated {
			softChip(v, rect(r.Max.X-146, y+438, 144, 49), choose(paused, "Play", "Pause"), "Radar playback", 20, false)
		}
	})
}
