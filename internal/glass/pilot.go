//go:build linux && tsv01_pilot && payload && eve_synthetic && !eve_glass_primary

package glass

import (
	"image"
	"image/draw"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// ButtonBounds follows Tap's first-match order and excludes sliders.
func (v *View) ButtonBounds(pt image.Point) image.Rectangle {
	for _, t := range v.targets {
		if pt.In(t.Rectangle) {
			return t.Rectangle.Intersect(v.Rect)
		}
	}
	return image.Rectangle{}
}

const pilotBuild = true

// The offline pilot has one painter. Only it accesses the active job.
// The UI signals cancellation through the atomic flag, never the layer lock.
var painter sync.Mutex
var active *paintJob

func lockPainter() func() { painter.Lock(); return painter.Unlock }

type paintJob struct {
	cancel *atomic.Bool
	times  map[string]time.Duration
}

func measureDraw(op string) func() {
	if active == nil || active.times == nil {
		return func() {}
	}
	start := time.Now()
	return func() { active.times[op] += time.Since(start) }
}
func interrupted() bool {
	if active == nil {
		return false
	}
	runtime.Gosched()
	return active.cancel.Load()
}

// PilotDraw returns immutable pixels and their own target list. A clock-only
// refresh shares the immutable targets, never the registered pixel storage.
func PilotDraw(m Model, now time.Time, previous *View, cancel *atomic.Bool, times map[string]time.Duration) *View {
	defer lockPainter()()
	if cancel.Load() {
		return nil
	}
	active = &paintJob{cancel, times}
	defer func() { active = nil }()
	var v View
	if previous != nil && previous.clockBase != nil {
		v = *previous
		v.RGBA = image.NewRGBA(previous.Rect)
		copy(v.Pix, previous.Pix)
		r := v.clockBase.Rect
		draw.Draw(v.RGBA, r, v.clockBase, r.Min, draw.Src)
		clock, date := clockText(m.Management.Config, now)
		if m.Page == "" {
			v.homeClock(r.Min.X+208, r.Min.Y+48, clock, date)
		} else {
			v.drawClock(m.Portrait, r.Min.X+208, r.Min.Y+48, clock, date)
		}
		v.lastDraw = now
	} else {
		v.drawLevel(m, now, 0)
	}
	if cancel.Load() {
		return nil
	}
	return &v
}
func (v *View) captureClock(x, y int) {
	r := rect(x-208, y-48, 416, 130)
	v.clockBase = image.NewRGBA(r)
	draw.Draw(v.clockBase, r, v.RGBA, r.Min, draw.Src)
}

// Only the fixed offline fixture has no timezone, daily data or live voice.
func (m Model) PilotTime(now time.Time) (field uint8, minute int64) {
	if m.Page == "Settings" && m.Prefs.Enabled {
		return 0, 0
	}
	if m.Day == nil && m.Management.Config.Zone == "" && m.Demo.count == 0 && !m.FrameActive() && m.Bulletins.Health == "" {
		switch m.Page {
		case "Apps":
			return uint8(homeField(m, now)), 0
		case "", "Conversation":
			return uint8(homeField(m, now)), now.Unix() / 60
		}
	}
	return 0, now.Unix() / 60
}

// Only the public field and fixed primary geometry are under this orb.
// Called under layers.Lock, never retains a model or page contents.
var orbPatch struct {
	key    layerKey
	pixels *image.RGBA
}

func (c canvas) pilotOrb(k layerKey, x, y int) {
	r := rect(x-194, y-194, 389, 389)
	if orbPatch.pixels != nil && orbPatch.key == k {
		draw.Draw(c.RGBA, r, orbPatch.pixels, r.Min, draw.Src)
		return
	}
	c.orb(x, y, 194)
	if interrupted() {
		return
	}
	orbPatch.key = k
	orbPatch.pixels = image.NewRGBA(r)
	draw.Draw(orbPatch.pixels, r, c.RGBA, r.Min, draw.Src)
}

// Each Gaussian is separable. Evaluate its exponentials once per axis.
func (c canvas) pilotField(id fieldID) {
	s := fields[id]
	left, right, bloom := col(s.left), col(s.right), col(s.bloom)
	var columns [W][4]float64
	for i := range W {
		u := float64(i) / W
		columns[i] = [4]float64{u * .68, glow((u-.36)*3, 0), glow((u-.89)*3, 0), glow((u-.08)*3, 0)}
	}
	for j := range H {
		if j&15 == 0 && interrupted() {
			return
		}
		v := float64(j) / H
		a, b, d := .78*glow(0, (v-.34)*2.8), .74*glow(0, (v-.92)*3), .29*glow(0, (v-.85)*3)
		row := c.Pix[j*c.Stride:][:W*4]
		for _, x := range columns {
			f, g, h := x[0]+v*.32, min(1., a*x[1]+b*x[2]), d*x[3]
			channel := func(l, r, t float64) byte {
				z := l + (r-l)*f
				z += (t - z) * g
				return byte(z + (255-z)*h + .5)
			}
			row[0], row[1], row[2], row[3] = channel(left.r, right.r, bloom.r), channel(left.g, right.g, bloom.g), channel(left.b, right.b, bloom.b), 255
			row = row[4:]
		}
	}
}
