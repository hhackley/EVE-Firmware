//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	_ "embed"
	"image"
	"image/draw"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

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
	return pilotDraw(m, now, previous, cancel, times, false)
}

// PilotDrawLayered prepares the stationary image and describes any GPU viewport.
func PilotDrawLayered(m Model, now time.Time, previous *View, cancel *atomic.Bool, times map[string]time.Duration) *View {
	return pilotDraw(m, now, previous, cancel, times, true)
}

// PilotViewportBand runs on the paint worker. It shares the painter lock with
// full frames because the glass paint instrumentation is process-wide.
func PilotViewportBand(v *Viewport, index int) *ViewportTile {
	defer lockPainter()()
	return viewportTile(v.BandBounds(index), func(dst *View) { v.paint(dst, index) })
}

func pilotDraw(m Model, now time.Time, previous *View, cancel *atomic.Bool, times map[string]time.Duration, layered bool) *View {
	defer lockPainter()()
	if cancel.Load() {
		return nil
	}
	active = &paintJob{cancel, times}
	defer func() { active = nil }()
	v := View{layered: layered}
	// The GPU already animates all three shells over this fallback layer.
	// A second, unsynchronized software animation can flash between submits.
	if m.Prefs.Native && (m.Page == "" || m.Page == "Conversation" || m.Page == "Microphone") {
		m.Management.Config.Indicator = "static"
	}
	if layered && m.Prefs.Native && m.alerting() && m.Nav.Result == "" {
		v.softPrimary(m, now)
	} else if layered && m.Prefs.Native && (m.Page == "" || m.Page == "Apps" || m.SoftformApp() || m.KitchenMusic() || m.KitchenHouse() || m.KitchenContent() || m.KitchenPetsWeather() || m.KitchenCalendar() || m.KitchenCommunication() || m.KitchenAnnouncementDetail() || m.LayeredTime(now) || m.LayeredDevice(now)) && !m.Line.busy() && !m.alerting() && m.Nav.Result == "" && m.bannerAt(now).key == 0 && m.bulletinTitle(now) == "" && !softUrgent(m) {
		v.softPrimary(m, now)
	} else if previous != nil && previous.clockBase != nil {
		v = *previous
		v.RGBA = image.NewRGBA(previous.Rect)
		copy(v.Pix, previous.Pix)
		r := v.clockBase.Rect
		draw.Draw(v.RGBA, r, v.clockBase, r.Min, draw.Src)
		clock, date := clockText(m.Management.Config, now)
		if m.Day != nil {
			clock, date = m.localTime(now)
		}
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

func (m Model) LayeredCamera(now time.Time) bool {
	return m.Prefs.Native && !m.alerting() && !m.Line.busy() && m.Nav.Result == "" &&
		m.bannerAt(now).key == 0 && m.bulletinTitle(now) == ""
}

func (m Model) LayeredTime(now time.Time) bool {
	return m.KitchenTime() && !m.alerting() && !m.Line.busy() && m.Nav.Result == "" &&
		m.bannerAt(now).key == 0 && m.bulletinTitle(now) == ""
}

// Native pages use the configured local wall clock and immutable daily state.
func (m Model) PilotTime(now time.Time) (field uint8, minute int64) {
	if m.Page == "Settings" && m.Prefs.Enabled {
		return 0, 0
	}
	if (m.Prefs.Native || (m.Day == nil || m.Demo.Enabled) && m.Management.Config.Zone == "") && m.Demo.count == 0 && !m.FrameActive() && m.Bulletins.Health == "" {
		switch m.Page {
		case "weather":
			// Only the local date affects today’s high/low on the synthetic overview.
			if m.Day != nil && !m.Day.Connected && m.Nav.Depth == 0 && !m.alerting() {
				return 0, int64(now.Year()*1000 + now.YearDay())
			}
		case "alarms", "timers", "house":
			if m.Nav.Depth == 0 && m.Day != nil && !m.Day.Connected && !m.alerting() {
				return 0, 0
			}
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
type orbTexture struct {
	key   layerKey
	atlas *image.RGBA
}

// Publish a complete immutable texture independently of the page painter.
var publishedOrb atomic.Pointer[orbTexture]
var orbPatch struct {
	key         layerKey
	pixels, sky *image.RGBA
}

func (c canvas) pilotOrb(k layerKey, x, y int) {
	// Shortcuts and the Conversation rail are outside this patch.
	k.cards = 0
	r := rect(x-194, y-194, 389, 389)
	if orbPatch.pixels != nil && orbPatch.key == k {
		draw.Draw(c.RGBA, r, orbPatch.pixels, r.Min, draw.Src)
		return
	}
	bounds := AnimationBounds(k.portrait)
	sky := image.NewRGBA(bounds)
	draw.Draw(sky, bounds, c.RGBA, bounds.Min, draw.Src)
	c.orb(x, y, 194)
	if interrupted() {
		return
	}
	orbPatch.key, orbPatch.sky = k, sky
	publishedOrb.Store(&orbTexture{k, pilotAtlas(sky, k.portrait)})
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

// PilotOrbFrame paints just the offline ornament. Only the geometry gets
// the idle pulse. The actual mute symbol, model and hit map stay unchanged.
func (m Model) PilotOrbFrame(now time.Time) *image.RGBA {
	if (!m.Prefs.Native && (!m.Muted || m.Voice)) || m.Reduced || m.alerting() || m.Line.busy() || m.Nav.Result != "" ||
		(m.Page != "" && m.Page != "Conversation") || m.bannerAt(now).key != 0 || m.bulletinTitle(now) != "" {
		return nil
	}
	// Skip a tick rather than waiting for a page being prepared.
	if !painter.TryLock() {
		return nil
	}
	defer painter.Unlock()
	if orbPatch.sky == nil || orbPatch.key.portrait != m.Portrait || orbPatch.key.field != homeField(m, now) {
		return nil
	}
	r := orbPatch.sky.Rect
	v := View{canvas: canvas{image.NewRGBA(r)}}
	copy(v.Pix, orbPatch.sky.Pix)
	motion := Model{Portrait: m.Portrait, Known: true, Voice: true}
	motion.Management.Config.Indicator = "pulse"
	v.activity(m.Status(), motion, now, 0)
	return v.RGBA
}

// One immutable texture for the existing ES3 surface. Four 389px cells
// contain the three premultiplied shells and the clean background.
// The last strip holds the mute and voice-unavailable icons.
func pilotAtlas(sky *image.RGBA, portrait bool) *image.RGBA {
	const n = shellSide
	a := image.NewRGBA(image.Rect(0, 0, 2*n, 2*n+128))
	for k := range shells {
		for y := range n {
			at := a.PixOffset(k%2*n, k/2*n+y)
			for _, v := range shells[k][y*n : (y+1)*n] {
				p := a.Pix[at : at+4]
				p[0], p[1], p[2], p[3] = byte(v), byte(v>>16), byte(v>>32), byte(v>>48)
				at += 4
			}
		}
	}
	draw.Draw(a, sky.Rect.Sub(sky.Rect.Min).Add(image.Pt(n, n)), sky, sky.Rect.Min, draw.Src)
	// Recover antialiased coverage by rendering the original icon twice.
	x, y := orbCenter(portrait)
	for i, state := range []string{"Microphone muted", "Voice unavailable"} {
		mask := func(bg image.Image) *image.RGBA {
			r := rect(x-64, y-64, 128, 128)
			v := View{canvas: canvas{image.NewRGBA(r)}}
			draw.Draw(v.RGBA, r, bg, image.Point{}, draw.Src)
			v.activity(state, Model{Portrait: portrait, Muted: i == 0}, time.Time{}, 0)
			return v.RGBA
		}
		dark, light := mask(image.Black), mask(image.White)
		for i := 0; i < len(dark.Pix); i += 4 {
			dark.Pix[i+3] = 255 - (light.Pix[i] - dark.Pix[i])
		}
		draw.Draw(a, rect(i*128, 2*n, 128, 128), dark, dark.Rect.Min, draw.Src)
	}
	return a
}

// PilotOrbAtlas never waits for a foreground or speculative draw.
func (m Model) PilotOrbAtlas(now time.Time) *image.RGBA {
	if !m.PilotOrbVisible(now) {
		return nil
	}
	a := publishedOrb.Load()
	if a == nil || a.key.portrait != m.Portrait || a.key.field != homeField(m, now) {
		return nil
	}
	return a.atlas
}

func PilotOrbPhase(now time.Time) (float32, float32) {
	phase := orbPhase(now)
	return float32(phase), float32(orbLift(phase))
}

// Read-only, tightly packed RGBA crops for the static Launcher crest.
// TestPilotCrest compares all eight crops with the renderer.
//
//go:embed pilot_crest.rgba
var pilotCrests []byte

func (c canvas) pilotCrest(k layerKey, x, y, r int) bool {
	offset := 0
	if k.portrait {
		offset = 4 * 309 * 309 * 4
	}
	row := (2*r + 1) * 4
	for _, field := range [...]fieldID{dawn, daylight, dusk, night} {
		if field == k.field {
			for j := y - r; j <= y+r; j++ {
				at := c.PixOffset(x-r, j)
				copy(c.Pix[at:at+row], pilotCrests[offset:offset+row])
				offset += row
			}
			return true
		}
		offset += row * (2*r + 1)
	}
	return false
}

// PilotOrbVisible applies the same presentation and alert boundaries to both palettes.
func (m Model) PilotOrbVisible(now time.Time) bool {
	return !((!m.Prefs.Native && (!m.Muted || m.Voice)) || m.Reduced || m.alerting() || m.Line.busy() || m.Nav.Result != "" ||
		(m.Page != "" && m.Page != "Conversation" && !(m.Prefs.Native && m.Page == "Microphone")) || m.bannerAt(now).key != 0 || m.bulletinTitle(now) != "")
}
