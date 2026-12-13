package glass

import (
	"bytes"
	"testing"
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
