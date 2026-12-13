package glass

import (
	"image"
	"image/draw"
	"strconv"
)

const CoverSize = 448

// The shared surface contains only the fixed field and unoccupied glass.
func (v *View) musicBackground(p bool) {
	layers.Lock()
	defer layers.Unlock()
	copy(v.Pix, layers.load(layerKey{layout: musicShell, portrait: p, field: dawn}).Pix)
}

// CoverAccent samples the immutable thumbnail once at publication.
func CoverAccent(im *image.RGBA) int {
	if im == nil {
		return 0
	}
	var r, g, b, n int
	for y := 8; y < CoverSize; y += 16 {
		for x := 8; x < CoverSize; x += 16 {
			p := im.RGBAAt(x, y)
			if p.A > 192 {
				r += int(p.R)
				g += int(p.G)
				b += int(p.B)
				n++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return (52+r/n/4)<<16 | (44+g/n/5)<<8 | (112 + b/n/3)
}

func (v *View) nowPlaying(b Playback) {
	p := v.Rect.Dx() == H
	cx, y := choose(p, 400, 900), choose(p, 672, 205)
	ax, ay := choose(p, 176, 96), choose(p, 174, 180)
	tone := accent
	active := b.Enabled && b.Active
	if active && b.Cover != nil {
		if b.Accent != 0 {
			tone = b.Accent
		}
		draw.Draw(v.RGBA, rect(ax, ay, CoverSize, CoverSize), b.Cover, image.Point{}, draw.Over)
	} else {
		v.ring(ax+224, ay+224, 120, 3, lavender)
		v.ring(ax+224, ay+224, 142, 2, lavender)
		v.wave(ax+224, ay+224, accent)
	}
	if !active {
		v.text(cx, y+95, 39, ink, 570, true, choose(b.Enabled, "Nothing playing", "Source unavailable"))
		v.text(cx, y+157, 23, mutedInk, 570, false, choose(b.Enabled, "Choose a source to start listening", "Reconnect your player to continue"))
		if b.Enabled {
			v.button(cx-120, y+234, 240, "Sources", "Sources")
		}
	} else {
		v.text(cx, y, 21, tone, 570, true, choose(b.Paused, "Paused", "Playing")+"   /   "+fallback(b.Source, "Unknown source"))
		v.text(cx, y+66, 45, ink, 578, true, fallback(b.Title, "Untitled audio"))
		v.text(cx, y+123, 28, ink, 560, false, b.Artist)
		v.text(cx, y+165, 22, mutedInk, 560, false, b.Album)
		if b.Length > 0 {
			elapsed := max(0, min(b.Elapsed, b.Length))
			v.progress(cx-270, y+214, 540, elapsed*100/b.Length, tone)
			v.text(cx-220, y+251, 19, mutedInk, 118, true, duration(elapsed))
			v.text(cx+220, y+251, 19, mutedInk, 118, true, duration(b.Length))
		}
		for i, a := range []string{"-15 s", "Previous", choose(b.Paused, "Play", "Pause"), "Next", "+15 s"} {
			if b.Allows(a) {
				v.transport(cx+(i-2)*112, y+332, a, tone)
			}
		}
		for i, a := range []string{"Shuffle", "End", "Repeat"} {
			if b.Allows(a) {
				label := "Stop"
				if i == 0 {
					label = "Shuffle  " + state(b.Shuffle)
				} else if i == 2 {
					label = "Repeat  " + b.Repeat
				}
				x := cx + (i-1)*188
				v.text(x, y+431, 19, tone, 178, true, label)
				v.hit(x-89, y+400, 178, 62, a)
			}
		}
	}
	if !b.Enabled {
		return
	}
	mid, bottom := v.Rect.Dx()/2, v.Rect.Dy()-130
	if active {
		v.button(mid-333, bottom, 210, "Sources", "Sources")
		v.button(mid-105, bottom, 210, "Queue", "Queue")
	}
	v.button(choose(active, mid+123, mid-105), bottom, 210, choose(b.Muted, "Muted", "Volume   "+strconv.Itoa(b.Volume)+"%"), "Volume")
}

func (v *View) transport(x, y int, a string, tone int) {
	r := 37
	if a == "Play" || a == "Pause" {
		r = 49
	}
	v.hit(x-r-4, y-r-4, 2*r+8, 2*r+8, a)
	v.panel(x-r, y-r, 2*r, 2*r, r)
	if r == 49 {
		v.box(x-r, y-r, 2*r, 2*r, r, tone, .88, false)
		tone = white
	}
	switch a {
	case "Pause":
		for _, dx := range []int{-14, 5} {
			v.box(x+dx, y-17, 9, 34, 4, tone, 1, false)
		}
	case "Play", "Previous", "Next":
		d := choose(a == "Previous", -1, 1)
		n := choose(a == "Play", 18, 13)
		for i := 0; i < 2*n; i++ {
			h := n - i/2
			v.box(x+d*(i-n+2), y-h, 1, 2*h, 0, tone, 1, false)
		}
		if a != "Play" {
			v.line(x+d*15, y-12, x+d*15, y+12, 4, tone)
		}
	default:
		v.text(x, y, 19, tone, 68, true, a)
	}
}
