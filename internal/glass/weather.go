package glass

func skyName(condition string) string {
	switch condition {
	case "partlycloudy", "partly cloudy":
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
	case "clear night":
		return night
	}
	return neutralField
}

// Only a built-in palette and empty glass plates enter the public cache.
func (v *View) weatherBackground(a Conditions, forecast bool) {
	layers.Lock()
	defer layers.Unlock()
	src := layers.load(layerKey{layout: choose(forecast, forecastShell, weatherShell), portrait: v.Rect.Dx() == H, field: weatherField(a.Title)})
	copy(v.Pix, src.Pix)
}

func (c canvas) weatherBase() {
	w := c.Rect.Dx()
	if w == H {
		c.veil(rect(40, 140, 720, 340), 44)
		c.veil(rect(40, 500, 720, 138), 36)
	} else {
		c.veil(rect(60, 126, 660, 262), 44)
		c.veil(rect(740, 126, 480, 262), 44)
	}
	c.veil(rect(choose(w == H, 40, 60), choose(w == H, 752, 492), w-choose(w == H, 80, 120), choose(w == H, 240, 184)), 36)
}

func (v *View) weatherOverview(a Conditions) {
	w := v.Rect.Dx()
	p := w == H
	left := choose(p, 40, 60)
	span := w - 2*left
	cx, cy := choose(p, 400, 390), choose(p, 310, 257)
	if a.Title == "" {
		v.mark(cx, cy-66, "cloud", secondary)
		v.text(cx, cy, 36, ink, 590, true, fallback(a.State, "Unavailable"))
		v.text(cx, cy+57, 21, mutedInk, 600, false, "Check the weather source in settings")
	} else {
		v.text(cx, cy-choose(p, 116, 92), 22, ink, 580, true, fallback(a.Entity, "Current conditions"))
		v.sky(cx+155, cy, choose(p, 5, 4), a.Title)
		v.text(cx-112, cy-14, choose(p, 102, 86), ink, 352, true, fallback(a.Temperature, "--"))
		v.text(cx-112, cy+choose(p, 83, 62), 28, ink, 360, true, skyName(a.Title))
	}
	for i, item := range [...]struct{ name, value string }{{"Feels like", a.Feels}, {"Humidity", a.Humidity}, {"Wind", a.Wind}} {
		x, y := 980, 175+i*82
		if p {
			x, y = 160+i*240, 569
			v.text(x, y-22, 20, mutedInk, 212, false, item.name)
			v.text(x, y+20, 27, ink, 218, true, fallback(item.value, "--"))
		} else {
			v.text(x-108, y, 22, ink, 204, false, item.name)
			v.text(x+99, y, 28, ink, 234, true, fallback(item.value, "--"))
		}
	}
	statusY := choose(p, 695, 440)
	status := fallback(a.State, "Observation time unknown")
	if a.Title == "" {
		status = "No current reading"
	}
	if a.State == "Stale" {
		status = "Stale - cached conditions"
	}
	if a.WarningID != "" {
		v.text(left+158, statusY, 19, ink, 310, true, status)
		v.key(left+328, statusY-32, span-328, fallback(a.Warning, "Weather warning")+"  >", "Warning", red)
	} else {
		if a.State != "" {
			v.box(w/2-190, statusY-29, 380, 58, 26, white, .58, false)
		}
		v.text(w/2, statusY, 21, choose(a.State != "", red, ink), span, true, status)
	}
	top := choose(p, 752, 492)
	v.text(left+147, top+35, 23, ink, 270, true, "Daily outlook")
	v.text(w-left-167, top+35, 19, mutedInk, 320, false, "Hourly forecast unavailable")
	count := min(a.DayCount, choose(p, 4, 7))
	if count == 0 {
		v.text(w/2, top+choose(p, 143, 110), 23, ink, span, false, "Daily forecast unavailable")
	}
	for i := range count {
		d := a.Days[i]
		step := (span - 24) / count
		x := left + 12 + step*i + step/2
		v.text(x, top+choose(p, 85, 71), 19, ink, step-8, true, d.Date)
		v.sky(x, top+choose(p, 141, 112), choose(p, 2, 1), d.Condition)
		v.text(x, top+choose(p, 202, 154), 21, ink, step-6, true, fallback(d.High, "--")+" / "+fallback(d.Low, "--"))
	}
	y := choose(p, 1032, 704)
	if p {
		v.key(left, y, span, "Daily forecast", "Daily forecast", accent)
		v.button(left, y+88, 350, "Radar", "Radar")
		v.button(410, y+88, 350, "Weather settings", "Weather settings")
	} else {
		v.key(left, y, 392, "Daily forecast", "Daily forecast", accent)
		v.button(472, y, 336, "Radar", "Radar")
		v.button(828, y, 392, "Weather settings", "Weather settings")
	}
}
