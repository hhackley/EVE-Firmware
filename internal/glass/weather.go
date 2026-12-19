package glass

import (
	"image"
	"strconv"
	"strings"
)

func skyName(condition string) string {
	switch condition {
	case "partlycloudy", "partly cloudy", "partly cloudy night":
		return "Partly cloudy"
	case "clear night":
		return "Clear night"
	case "lightning rainy":
		return "Thunderstorms"
	case "snowy rainy":
		return "Rain and snow"
	case "windy variant":
		return "Windy and cloudy"
	case "sunny":
		return "Sunny"
	case "windy":
		return "Windy"
	case "clear":
		return "Clear"
	case "fog":
		return "Fog"
	case "hail":
		return "Hail"
	case "lightning":
		return "Lightning"
	case "exceptional":
		return "Exceptional"
	case "cloudy":
		return "Cloudy"
	case "rainy":
		return "Rain"
	case "snowy":
		return "Snow"
	case "pouring":
		return "Heavy rain"
	}
	return fallback(condition, "Unknown")
}

func weatherField(title string) fieldID {
	switch title {
	case "clear", "sunny", "partlycloudy", "partly cloudy":
		return sky
	case "cloudy", "windy", "windy variant", "fog":
		return clouds
	case "rainy", "pouring":
		return rain
	case "snowy", "snowy rainy", "hail":
		return snow
	case "lightning", "lightning rainy", "exceptional":
		return storm
	case "clear night", "partly cloudy night":
		return night
	}
	return neutralField
}

// Only a built-in palette and empty glass plates enter the public cache.
func (v *View) weatherBackground(a Conditions, forecast bool) {
	key := layerKey{layout: choose(forecast, forecastShell, weatherShell), portrait: v.Rect.Dx() == H, field: weatherField(a.Title)}
	if pilotBuild && v.pilotLayer(key) {
		return
	}
	layers.Lock()
	defer layers.Unlock()
	src := layers.load(key)
	copy(v.Pix, src.Pix)
}

type weatherLayout struct{ hero, metrics, outlook image.Rectangle }

func weatherRects(p bool) weatherLayout {
	if p {
		return weatherLayout{rect(34, 124, 732, 350), rect(34, 494, 732, 284), rect(34, 798, 732, 448)}
	}
	return weatherLayout{rect(36, 124, 610, 304), rect(666, 124, 578, 304), rect(36, 448, 1208, 316)}
}

// Keep the upper wash and the Home weather plate in the same palette.
// The lower glass stays light enough for dark forecast labels.
func weatherWash(field fieldID) int {
	switch field {
	case sky:
		return 0x5175e8
	case clouds:
		return 0x738bbd
	case rain:
		return 0x506ea6
	case snow:
		return 0x90bcde
	case storm:
		return 0x655f9c
	case night:
		return 0x494e94
	}
	return 0x8592bc
}

func (c canvas) weatherBase(field fieldID, forecast bool) {
	p := c.Rect.Dx() == H
	// Cool the daypart wash and keep the lightest glass near the bottom.
	top := col(weatherWash(field))
	for y := range c.Rect.Dy() {
		if pilotBuild && y%32 == 0 && interrupted() {
			return
		}
		t := float64(y) / float64(c.Rect.Dy())
		shade := top.mix(col(0xb7adff), t*t)
		for x := range c.Rect.Dx() {
			c.blend(x, y, shade, .67-.29*t)
		}
	}
	if forecast {
		return
	}
	r := weatherRects(p)
	c.skyPanel(r.hero, field)
	c.cardGlass(r.metrics, 38)
	c.cardGlass(r.outlook, 38)
}

// The native projection supplies integer readings with an optional unit.
// Place a raised ring alongside the digits without changing the shared atlas.
func temperatureParts(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	unit := ""
	if strings.HasSuffix(s, "F") || strings.HasSuffix(s, "C") {
		unit = s[len(s)-1:]
		s = strings.TrimSpace(s[:len(s)-1])
	}
	s = strings.TrimSpace(strings.TrimSuffix(s, "°"))
	if _, err := strconv.Atoi(s); err != nil || len(s) > 5 {
		return "", ""
	}
	return s, unit
}

func (c canvas) temperature(x, y, size, limit, tone int, raw string, leading bool) {
	digits, unit := temperatureParts(raw)
	if digits == "" {
		c.weatherAligned(x, y, min(32, size), tone, limit, false, "--", leading)
		return
	}
	advance := 0
	for _, r := range digits {
		advance += int(widths[r-32])
	}
	unitWidth := 0
	if unit != "" {
		unitWidth = 28
	}
	size = min(size, limit*64/(advance+21+unitWidth))
	left := x
	if !leading {
		left -= size * (advance + 21 + unitWidth) / 128
	}
	c.weatherAligned(left, y, size, tone, limit, false, digits, true)
	end := left + size*advance/64
	c.weatherDegree(end+size*10/64, y-size*16/64, max(3, size*7/64), max(2, size/24), tone)
	if unit != "" {
		c.weatherAligned(end+size*21/64, y-size*11/64, max(16, size/2), tone, 62, false, unit, true)
	}
}

func (v *View) weatherOverview(day *Daily) {
	a := day.Weather
	p := v.Rect.Dx() == H
	r := weatherRects(p)
	x, y := r.hero.Min.X+36, r.hero.Min.Y
	v.weatherAligned(x, y+40, 24, white, r.hero.Dx()/2, true, fallback(a.Entity, "Local weather"), true)
	art := choose(p, 145, 119)
	v.weatherArt(r.hero.Max.X-art-35, y+r.hero.Dy()/2, art, a.Title)
	if a.Title != "" {
		v.temperature(x, y+choose(p, 144, 127), choose(p, 154, 134), choose(p, 327, 277), white, a.Temperature, true)
		v.weatherAligned(x, y+choose(p, 238, 210), 33, white, choose(p, 332, 285), false, skyName(a.Title), true)
		// The first returned day can be tomorrow. Only promote a matching date.
		if a.State == "Stale" {
			v.box(x-4, r.hero.Max.Y-64, 280, 42, 20, 0xffefd0, .97, false)
			v.weatherText(x+136, r.hero.Max.Y-43, 18, 0x784116, 264, true, "Stale / Last known reading")
		} else if a.Station != "" {
			v.highLow(x+96, r.hero.Max.Y-46, 29, white, white, a.Observed)
			v.weatherAligned(x, r.hero.Max.Y-17, 16, white, 330, true, a.Station, true)
		} else if day.ClockValid && !v.lastDraw.IsZero() && a.DayCount > 0 && a.Days[0].Date == v.lastDraw.Format("Mon 2") && (a.Days[0].High != "" || a.Days[0].Low != "") {
			v.highLow(x+128, r.hero.Max.Y-44, 31, white, white, a.Days[0])
		}
	} else {
		label, hint := "Unavailable", "Check Weather settings"
		switch a.State {
		case "Disconnected":
			label, hint = "Offline", "Waiting for Home Assistant"
		case "Loading":
			label, hint = "Loading", "Waiting for a reading"
		}
		v.weatherAligned(x, y+r.hero.Dy()/2-10, 44, white, 285, false, label, true)
		v.weatherAligned(x, y+r.hero.Dy()/2+40, 21, white, 282, false, hint, true)
	}
	v.weatherMetrics(r.metrics, a)
	v.outlook(r.outlook, a, p)
}

func (v *View) weatherMetrics(r image.Rectangle, a Conditions) {
	x, y, w := r.Min.X, r.Min.Y, r.Dx()
	if a.WarningID != "" {
		v.box(x+14, y+10, w-28, 64, 26, 0xffe8ed, .96, false)
		v.well(rect(x+24, y+18, 48, 48), 20, 0xff7984, red)
		v.weatherText(x+48, y+42, 30, white, 35, true, "!")
		v.weatherAligned(x+86, y+42, 22, 0x8b203c, w-160, true, fallback(a.Warning, "Weather warning"), true)
		v.weatherText(r.Max.X-46, y+42, 27, red, 30, true, ">")
		v.hit(x+14, y+10, w-28, 64, "Warning")
	} else {
		v.weatherAligned(x+28, y+42, 26, homeInk, w-56, true, "Current conditions", true)
	}
	step := (w - 30) / 3
	for i, item := range [3][2]string{{"Feels like", a.Feels}, {"Humidity", a.Humidity}, {"Wind", a.Wind}} {
		cx := x + 15 + step*i + step/2
		top := y + 84
		height := r.Dy() - 182
		v.cardGlass(rect(cx-step/2+6, top, step-12, height), 25)
		v.metricMark(cx-choose(w > 600, 62, 53), top+height/2, i)
		v.weatherText(cx+20, top+height/2-21, 19, mutedInk, step-67, false, item[0])
		if i == 0 && item[1] != "" {
			v.temperature(cx+20, top+height/2+17, 33, step-70, homeInk, item[1], false)
		} else {
			v.weatherText(cx+20, top+height/2+17, 29, homeInk, step-68, false, fallback(item[1], "--"))
		}
	}
	bw := (w - 56) / 2
	for i, title := range []string{"Radar", "Weather settings"} {
		left := x + 20 + i*(bw+16)
		cy := r.Max.Y - 48
		v.box(left, cy-32, bw, 64, 26, white, .63, false)
		if i == 0 {
			v.ring(left+34, cy, 17, 2, accent)
			v.ring(left+34, cy, 9, 2, accent)
			v.line(left+34, cy, left+47, cy-13, 3, accent)
			v.box(left+27, cy+3, 6, 6, 3, accent, 1, false)
		} else {
			v.icon(left+32, cy, accent, "Settings")
		}
		v.weatherText(left+bw/2+22, cy, 20, accent, bw-82, true, title)
		v.hit(left, cy-32, bw, 64, title)
	}
}

func (c canvas) highLow(cx, y, size, high, low int, d ForecastDay) {
	step := choose(size >= 30, 130, choose(size >= 25, 92, 77))
	for i, s := range []string{d.High, d.Low} {
		x := cx - step + i*step
		tone := choose(i == 0, high, low)
		c.weatherAligned(x, y, choose(size >= 30, 21, 17), tone, 23, true, choose(i == 0, "H", "L"), true)
		c.temperature(x+25, y, size, step-27, tone, s, true)
	}
}

func (v *View) outlook(r image.Rectangle, a Conditions, p bool) {
	x, y := r.Min.X, r.Min.Y

	note := a.Forecast
	if note == "" || note == a.Entity {
		note = choose(a.DayCount > 0, "Daily highs and lows", "")
	}
	if a.State == "Disconnected" {
		note = "Offline"
	}
	v.weatherAligned(x+30, y+choose(note == "", 56, 42), 27, homeInk, 300, true, "Daily outlook", true)
	v.weatherAligned(x+30, y+79, 19, mutedInk, r.Dx()-470, false, note, true)
	if a.HourCount > 0 {
		v.button(r.Max.X-432, y+24, 155, "Hourly", "Hourly")
	}
	v.key(r.Max.X-263, y+23, 238, "Daily forecast  >", choose(a.DayCount > 0, "Daily forecast", ""), accent)
	count := min(a.DayCount, choose(p, 6, 7))
	if count <= 0 {
		v.cardGlass(rect(x+23, y+115, r.Dx()-46, r.Dy()-138), 28)
		cy := y + 115 + (r.Dy()-138)/2
		v.symbolAt(symbol{id: "calendar", tone: blue}, r.Min.X+r.Dx()/2, cy-30, 62)
		v.weatherText(r.Min.X+r.Dx()/2, cy+37, 24, homeInk, r.Dx()-86, false, "Daily forecast unavailable")
		return
	}
	rows := choose(p && count > 3, 2, 1)
	cols := (count + rows - 1) / rows
	step := min(300, (r.Dx()-28)/cols)
	height := (r.Dy() - 120) / rows
	for i := range count {
		row := i / cols
		n := min(cols, count-row*cols)
		cx := x + r.Dx()/2 + (2*(i%cols)-n+1)*step/2
		top := y + 106 + row*height
		d := a.Days[i]
		v.cardGlass(rect(cx-step/2+7, top+6, step-14, height-12), 26)
		v.hit(cx-step/2+7, top+6, step-14, height-12, "forecast/"+strconv.Itoa(i))
		v.weatherText(cx, top+32, 21, homeInk, step-30, true, d.Date)
		v.weatherArt(cx, top+height/2-5, min(height/4, step/3), d.Condition)
		v.highLow(cx+5, top+height-36, choose(step >= 203, 26, 23), ink, secondary, d)
	}
}

func (l dayLayout) forecast(m Model) {
	a := m.Day.Weather
	p := m.Portrait
	w, h := l.Rect.Dx(), l.Rect.Dy()
	n := max(0, min(a.DayCount, len(a.Days))-m.Nav.Offset)
	l.weatherText(w/2, 147, 24, homeInk, w-112, true, fallback(a.Forecast, "Daily forecast"))
	if n == 0 {
		l.weatherText(w/2, h/2, 27, homeInk, w-96, false, "No daily forecast available")
	}
	for i := range min(4, n) {
		d := a.Days[m.Nav.Offset+i]
		if p {
			y := 203 + i*221
			l.hit(38, y, 724, 201, "forecast/"+strconv.Itoa(m.Nav.Offset+i))
			l.cardGlass(rect(38, y, 724, 201), 36)
			l.weatherArt(161, y+99, 88, d.Condition)
			l.weatherAligned(294, y+54, 26, homeInk, 422, true, d.Date, true)
			l.weatherAligned(294, y+101, 24, secondary, 422, false, skyName(d.Condition), true)
			l.highLow(424, y+151, 34, ink, secondary, d)
		} else {
			x := (w-min(4, n)*304)/2 + 8 + i*304
			l.hit(x, 198, 288, 394, "forecast/"+strconv.Itoa(m.Nav.Offset+i))
			l.cardGlass(rect(x, 198, 288, 394), 42)
			l.weatherText(x+144, 247, 28, homeInk, 250, true, d.Date)
			l.weatherArt(x+144, 372, 99, d.Condition)
			l.weatherText(x+144, 479, 24, homeInk, 260, false, skyName(d.Condition))
			l.highLow(x+152, 544, 32, ink, secondary, d)
		}
	}
	if a.HourCount > 0 {
		l.button(w/2-110, h-choose(p, 176, 198), 220, "Hourly", "Hourly")
	} else if n > 0 {
		l.weatherText(w/2, h-153, 20, secondary, w-80, false, choose(a.State == "Stale", "Stale conditions - forecast age unknown", "Forecast age unknown"))
	}
	if m.Nav.Offset > 0 {
		l.button(40, h-110, 180, "Previous", "Earlier")
	}
	if m.Nav.Offset+4 < a.DayCount {
		l.button(w-220, h-110, 180, "Next", "More")
	}
	if n > 0 {
		l.weatherText(w/2, h-79, 23, homeInk, 260, true, strconv.Itoa(1+m.Nav.Offset/4)+" / "+strconv.Itoa((a.DayCount+3)/4))
	}
}
