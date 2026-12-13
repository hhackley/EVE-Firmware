package main

import (
	"image"
	"image/color"
	"image/gif"
	"math"
	"os"
	"slices"
	"time"

	"github.com/ygelfand/LANovo/internal/envelope"
	"github.com/ygelfand/LANovo/internal/glass"
)

// One second of syllable-like bursts followed by a long pause. No audio files.
func fixture(i int, reply bool) float64 {
	var pcm [1920]int16
	rate, channels := 16000, 1
	if reply {
		rate, channels = 48000, 2
	}
	frames := rate / 50
	for j := range frames {
		t := float64(i%80)/50 + float64(j)/float64(rate)
		a := 0.
		if t < 1 {
			a = (7000 + 4200*math.Sin(2*math.Pi*t)) * math.Pow(math.Sin(3*math.Pi*t), 2)
		}
		for c := range channels {
			pcm[j*channels+c] = int16(a * math.Sin(400*math.Pi*t))
		}
	}
	return envelope.RMS(pcm[:frames*channels])
}

// Median cut on a fixed representative frame avoids palette flicker.
func palette(samples [][3]int, depth int) color.Palette {
	if depth == 0 {
		c := samples[len(samples)/2]
		return color.Palette{color.RGBA{byte(c[0]), byte(c[1]), byte(c[2]), 255}}
	}
	axis, width := 0, 0
	for k := range 3 {
		lo, hi := 255, 0
		for _, c := range samples {
			lo = min(lo, c[k])
			hi = max(hi, c[k])
		}
		if hi-lo > width {
			axis, width = k, hi-lo
		}
	}
	slices.SortFunc(samples, func(a, b [3]int) int { return a[axis] - b[axis] })
	mid := len(samples) / 2
	return append(palette(samples[:mid], depth-1), palette(samples[mid:], depth-1)...)
}

func indexed(src *image.RGBA, pal color.Palette, lookup []uint16) *image.Paletted {
	dst := image.NewPaletted(image.Rect(0, 0, 432, 432), pal)
	for y := range 432 {
		for x := range 432 {
			c := src.RGBAAt(440+x, 65+y)
			key := int(c.R>>2)<<12 | int(c.G>>2)<<6 | int(c.B>>2)
			if lookup[key] == 0 {
				lookup[key] = 1 + uint16(pal.Index(color.RGBA{c.R&252 | 2, c.G&252 | 2, c.B&252 | 2, 255}))
			}
			dst.Pix[y*432+x] = byte(lookup[key] - 1)
		}
	}
	return dst
}

func livingPreview() {
	start := time.Date(2026, 12, 13, 9, 41, 0, 0, time.UTC)
	m := glass.Model{Known: true, Voice: true, FPS: 15, Day: &glass.Daily{ClockValid: true}}
	m.Management.Config.Indicator = "pulse"
	m.Prefs.Enabled = true
	m.Media.Enabled = true
	m.Line.Enabled = true
	m.Admin.Enabled = true
	var v glass.View
	for _, name := range []string{"landscape", "portrait", "muted", "offline", "unavailable", "reduced"} {
		a := m
		a.Portrait = name == "portrait"
		a.Connect(name != "offline", name == "muted", name != "unavailable")
		if name == "reduced" {
			a.Phase = "Listening"
			a.Reduced = true
		}
		save(name, v.Draw(a, start).RGBA)
	}
	var samples [][3]int
	src := v.Draw(m, start).RGBA
	for y := 65; y < 497; y += 2 {
		for x := 440; x < 872; x += 2 {
			c := src.RGBAAt(x, y)
			samples = append(samples, [3]int{int(c.R), int(c.G), int(c.B)})
		}
	}
	pal := palette(samples, 8)
	pal[0] = color.RGBA{16, 21, 40, 255}
	pal[255] = color.White
	lookup := make([]uint16, 1<<18)
	clip := func(name string, fps, seconds int, phases ...string) {
		var view glass.View
		var anim gif.GIF
		for _, phase := range phases {
			a := m
			a.Phase = phase
			a.FPS = fps
			a.Reduced = name == "reduced"
			var l envelope.Level
			tick := 0
			begin := start
			for i := range fps * seconds {
				at := begin.Add(time.Second * time.Duration(i) / time.Duration(fps))
				if phase == "Listening" || phase == "Speaking" {
					for tick*fps <= i*50 {
						l.Push(fixture(tick, phase == "Speaking"), begin.Add(time.Duration(tick)*20*time.Millisecond))
						tick++
					}
				}
				img := view.DrawLevel(a, at, l.Read(at)).RGBA
				anim.Image = append(anim.Image, indexed(img, pal, lookup))
				anim.Delay = append(anim.Delay, (i+1)*100/fps-i*100/fps)
			}
			start = begin.Add(time.Duration(seconds) * time.Second)
		}
		f, e := os.Create(name + ".gif")
		must(e)
		must(gif.EncodeAll(f, &anim))
		must(f.Close())
	}
	clip("idle", 4, 12, "")
	clip("listening", 15, 5, "Listening")
	clip("thinking", 15, 4, "Thinking")
	clip("preparation", 15, 3, "Replying")
	for _, q := range []struct {
		name string
		fps  int
	}{{"high", 30}, {"balanced", 15}, {"performance", 4}} {
		start = time.Date(2026, 12, 13, 9, 41, 0, 0, time.UTC)
		clip("speaking-"+q.name, q.fps, 5, "Speaking")
	}
	clip("follow-up", 15, 4, "Follow-up listening")
	clip("sequence", 15, 2, "", "Listening", "Thinking", "Replying", "Speaking", "")
	clip("cancel", 15, 1, "Speaking", "", "Listening", "")
	clip("reduced", 4, 1, "Listening", "Thinking", "Speaking")
}
