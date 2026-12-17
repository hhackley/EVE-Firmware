package glass

import (
	"bytes"
	"image"
	"testing"
	"time"
)

func weatherSample(p bool) Model {
	m := Model{Portrait: p, Reduced: true}
	d := Daily{Connected: true, Weather: Conditions{Title: "partly cloudy", Temperature: "68 F", Feels: "67 F", Humidity: "54%", Wind: "9 mph", Entity: "Garden station", DayCount: 4}}
	for i := range 4 {
		d.Weather.Days[i] = ForecastDay{"Sat 12", "rainy", "69", "51"}
	}
	m.ObserveDay(&d, instant)
	m.Apply("Apps")
	m.Apply("weather")
	return m
}

func BenchmarkWeather(b *testing.B) {
	for _, p := range []bool{false, true} {
		m := weatherSample(p)
		for _, page := range []string{"Current", "Daily forecast"} {
			if page != "Current" {
				m.Apply(page)
			}
			b.Run(page+choose(p, "Portrait", "Landscape"), func(b *testing.B) {
				var v View
				v.Draw(m, instant)
				b.ReportAllocs()
				for b.Loop() {
					v.Draw(m, instant)
				}
			})
		}
	}
}

func TestWeatherRefresh(t *testing.T) {
	for _, p := range []bool{false, true} {
		m := weatherSample(p)
		var v View
		v.Draw(m, instant)
		if m.Page != "weather" || !findTap(&v, "Daily forecast") {
			t.Fatal("weather entry")
		}
		d := *m.Day
		d.Weather = Conditions{State: "Stale", Title: "clear night", WarningID: "test", Warning: "Test storm"}
		m.ObserveDay(&d, instant)
		v.Draw(m, instant)
		if !findTap(&v, "Warning") || !findTap(&v, "Weather settings") {
			t.Fatal("stale controls")
		}
		d2 := Daily{Weather: Conditions{State: "Unavailable"}}
		m.ObserveDay(&d2, instant)
		v.Draw(m, instant)
		if findTap(&v, "Warning") || !findTap(&v, "Radar") {
			t.Fatal("removed warning")
		}
		fresh := Render(m, instant)
		if !bytes.Equal(v.Pix, fresh.Pix) {
			t.Fatal("old conditions retained")
		}
		m.Apply("Home")
		v.Draw(m, instant)
		if findTap(&v, "Weather settings") {
			t.Fatal("control survived exit")
		}
	}
}

func TestWeatherTemperatures(t *testing.T) {
	for _, tc := range [][3]string{{"68 F", "68", "F"}, {"-4°C", "-4", "C"}, {"0 C", "0", "C"}, {"103", "103", ""}, {"--", "", ""}, {"", "", ""}} {
		if digits, unit := temperatureParts(tc[0]); digits != tc[1] || unit != tc[2] {
			t.Errorf("%q produced %q %q", tc[0], digits, unit)
		}
	}
	// A forecast starting tomorrow must not populate the current high and low.
	m := weatherSample(false)
	d := *m.Day
	d.ClockValid = true
	d.Weather.Days[0].Date = instant.AddDate(0, 0, 1).Format("Mon 2")
	m.ObserveDay(&d, instant)
	before := Render(m, instant)
	hero := weatherRects(false).hero
	next := d
	next.Weather.Days[0].High = "102"
	m.ObserveDay(&next, instant)
	if !imageEqual(before, Render(m, instant), hero) {
		t.Fatal("future high in current conditions")
	}
	today := next
	today.Weather.Days[0].Date = instant.Format("Mon 2")
	m.ObserveDay(&today, instant)
	if imageEqual(before, Render(m, instant), hero) {
		t.Fatal("missing current day range")
	}
}

func TestWeatherPresentation(t *testing.T) {
	for _, p := range []bool{false, true} {
		m := weatherSample(p)
		d := *m.Day
		d.Weather.WarningID = "test"
		d.Weather.Warning = "Test storm warning"
		d.Weather.DayCount = len(d.Weather.Days)
		for i := range d.Weather.Days {
			d.Weather.Days[i] = ForecastDay{instant.AddDate(0, 0, i).Format("Mon 2"), "snowy", "-4", "-11"}
		}
		m.ObserveDay(&d, instant)
		var v View
		tap := func(action string) {
			t.Helper()
			v.Draw(m, instant)
			if !bytes.Equal(v.Pix, Render(m, instant.Add(time.Second)).Pix) {
				t.Fatal("reduced motion", p, action)
			}
			for i, r := range v.targets {
				if !r.In(v.Rect) || r.Dx() < targetSize || r.Dy() < targetSize {
					t.Fatal(p, r)
				}
				for _, other := range v.targets[:i] {
					if r.Overlaps(other.Rectangle) {
						t.Fatal(p, r, other)
					}
				}
			}
			for _, r := range v.targets {
				if r.action == action {
					pt := r.Min.Add(r.Size().Div(2))
					if got := v.Tap(pt.X, pt.Y); got != action {
						t.Fatal(got, action)
					}
					m.Apply(action)
					return
				}
			}
			t.Fatal(p, "missing", action)
		}
		for _, a := range []string{"Warning", "Back", "Daily forecast", "More", "More", "Earlier", "Earlier", "Back", "Radar", "Back", "Weather settings", "Back", "Home"} {
			tap(a)
		}
		if m.Page != "" {
			t.Fatal("exit")
		}
	}
}

func TestWeatherNativeTypography(t *testing.T) {
	for _, size := range []int{134, 154} {
		key := weatherGlyphKey{'8', size, 0}
		g := nativeWeatherGlyph(key)
		if g.bounds.Dy() <= 80 || g.mask != nativeWeatherGlyph(key).mask {
			t.Fatal("expected cached full-resolution digit", size)
		}
		antialiased := false
		for _, a := range g.mask.Pix {
			if a > 0 && a < 255 {
				antialiased = true
				break
			}
		}
		if !antialiased {
			t.Fatal("missing edge coverage", size)
		}
		render := func(s string) []byte {
			c := canvas{image.NewRGBA(image.Rect(0, 0, 400, 200))}
			c.temperature(10, 100, size, 327, white, s, true)
			return c.Pix
		}
		f := render("68°F")
		if !bytes.Equal(f, render("68 F")) || bytes.Equal(f, render("68°C")) {
			t.Fatal("temperature units", size)
		}
	}
}
