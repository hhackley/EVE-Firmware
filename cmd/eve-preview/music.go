package main

import (
	"github.com/ygelfand/LANovo/internal/glass"
	"image"
	"image/color"
	"math"
	"time"
)

// Generated cover for the offline fixture only.
func sleeve() *image.RGBA {
	const n = glass.CoverSize
	im := image.NewRGBA(image.Rect(0, 0, n, n))
	for j := range n {
		for i := range n {
			dx, dy := max(0, 32-min(i, n-1-i)), max(0, 32-min(j, n-1-j))
			if dx*dx+dy*dy > 1024 {
				continue
			}
			x, y := float64(i)/n, float64(j)/n
			d := math.Hypot(x-.58, y-.42)
			h := math.Exp(-d * 4)
			c := color.RGBA{uint8(32 + 210*h), uint8(23 + 80*h), uint8(99 + 82*h), 255}
			if d < .22 {
				c = color.RGBA{255, uint8(250 - y*110), 161, 255}
			}
			for k := range 8 {
				t := float64(k)
				crest := .49 + t*.064 + .074*math.Sin(7*x+t*.9) + .04*math.Cos(12*x-t*.5)
				if y > crest {
					light := math.Exp(-20 * (y - crest))
					c = color.RGBA{uint8(118 - 15*t + 92*light), uint8(48 - 5*t + 79*light), uint8(141 - 12*t + 65*light), 255}
				}
			}
			im.SetRGBA(i, j, c)
		}
	}
	return im
}
func musicPreview() {
	art := sleeve()
	for _, o := range []string{"landscape", "portrait"} {
		for _, s := range []string{"active", "paused", "missing-art", "idle", "unavailable"} {
			b := glass.Playback{Enabled: true, Active: true, Title: "Violet Horizon", Artist: "The Paper Moons", Album: "After the Solstice", Source: "Music Assistant", Cover: art, Accent: glass.CoverAccent(art), Pause: true, Previous: true, Next: true, Seek: true, Stop: true, CanShuffle: true, CanRepeat: true, Repeat: "Off", Volume: 42, Elapsed: 101, Length: 264}
			switch s {
			case "paused":
				b.Paused = true
			case "missing-art":
				b.Cover = nil
				b.Accent = 0
				b.Seek = false
				b.Previous = false
				b.Next = false
				b.CanShuffle = false
				b.CanRepeat = false
				b.Source = "Radio"
				b.Length = 0
			case "idle":
				b = glass.Playback{Enabled: true, Volume: 42}
			case "unavailable":
				b = glass.Playback{}
			}
			m := glass.Model{Portrait: o == "portrait", Page: "media", Media: b, Reduced: true}
			save(s+"-"+o, glass.Render(m, time.Time{}).RGBA)
		}
	}
}
