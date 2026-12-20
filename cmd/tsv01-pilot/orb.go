//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	_ "embed"
	"image"
	"log"
	"math"
	"os"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/shader"
	"github.com/ygelfand/LANovo/internal/glass"
	backend "github.com/ygelfand/libcountertop/pkg/display/gogui"
)

//go:embed orb.frag
var orbFragment string

var cpuOrb = os.Getenv("EVE_PILOT_ORB") == "cpu"

// CPU mode uploads a complete opaque patch. Only the final blit uses GLES.
const patchFragment = `
uniform highp sampler2D tex;
in vec2 uv;
out vec4 frag_color;
void main() { frag_color = texture(tex, uv); }
`

// The surface has eight program slots. go-gui owns 0..4, with memory
// textures starting at 1<<24. Reserve a single independent atlas ID.
const orbSlot = 5
const orbTexture = 1 << 30
const orbIdle = time.Minute

// Compile alongside the toolkit programs on the first drawer frame.
func newRenderer(s *submission, w *gg.Window) (*backend.Renderer, error) {
	frag := orbFragment
	if cpuOrb {
		frag = patchFragment
	}
	if profile {
		log.Printf("orb cpu=%t", cpuOrb)
	}
	if err := s.Program(orbSlot, shader.VsGLSL, frag); err != nil {
		return nil, err
	}
	if err := s.Program(viewportProgram, shader.VsGLSL, viewportFragment); err != nil {
		return nil, err
	}
	return backend.New(s, w)
}

func (p *page) displayAtlas() *image.RGBA {
	if p.current != nil && p.current.view != nil && p.current.view.Soft {
		if !p.model.PilotOrbVisible(p.wall()) {
			return nil
		}
		return p.current.view.SoftAtlas
	}
	return p.model.PilotOrbAtlas(p.wall())
}
func (p *page) orbActive(now time.Time) bool {
	if cpuOrb && p.current != nil && p.current.view != nil && p.current.view.Soft {
		return false
	}
	if p.model.Prefs.Native && !cpuOrb && p.current != nil {
		shown := p.current.model
		// Keep the GPU layer on the displayed page during label/clock paints.
		// Never composite across an alert, orientation or privacy boundary.
		if display, ok := panel.(interface{ screenAsleep() bool }); ok && display.screenAsleep() {
			return false
		}
		return !p.returning.Load() && !p.model.Reduced && p.outgoing == nil &&
			(shown.Page == "" || shown.Page == "Conversation" || shown.Page == "Microphone") && shown.Page == p.model.Page &&
			shown.Portrait == p.model.Portrait && shown.Muted == p.model.Muted && shown.Voice == p.model.Voice && shown.Known == p.model.Known &&
			(shown.Day == nil || !shown.Day.TimerRinging && !shown.Day.AlarmRinging) &&
			p.displayAtlas() != nil
	}
	return p.navReady && !p.holding && !p.flash && p.outgoing == nil && !p.returning.Load() && !p.model.Reduced &&
		(p.model.Page == "" || p.model.Page == "Conversation") && now.Sub(p.lastInput) < orbIdle
}

func (p *page) stopOrb() {
	if p.orbTimer != nil {
		p.orbTimer.Stop()
		p.orbTimer = nil
	}
	p.orb = nil
	p.deadline = time.Time{}
}

func (p *page) interval() time.Duration {
	switch p.model.FPS {
	case 30, 15:
		return time.Second / time.Duration(p.model.FPS)
	}
	return time.Second / 4
}

// One outstanding wake. Skip missed deadlines instead of queuing stale frames.
func (p *page) scheduleOrb(w *gg.Window, now time.Time) {
	if !p.orbActive(now) {
		p.stopOrb()
		return
	}
	if p.orbTimer != nil {
		return
	}
	step := p.interval()
	if p.deadline.IsZero() {
		p.deadline = now
	}
	p.deadline = p.deadline.Add(step)
	if !p.deadline.After(now) {
		p.deadline = p.deadline.Add((now.Sub(p.deadline)/step + 1) * step)
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Until(p.deadline), func() {
		w.QueueCommand(func(w *gg.Window) {
			if p.orbTimer != timer {
				return
			}
			p.orbTimer = nil
			now := time.Now()
			if p.tickOrb(now) {
				w.InvalidateRender()
			}
			p.scheduleOrb(w, now)
		})
	})
	p.orbTimer = timer
}

func (p *page) tickOrb(now time.Time) bool {
	old := p.orb
	if !p.orbActive(now) {
		p.stopOrb()
		return old != nil
	}
	if cpuOrb {
		p.orb = p.model.PilotOrbFrame(p.wall())
	} else {
		p.orb = p.displayAtlas()
	}
	return old != nil || p.orb != nil
}

type orbBatch struct {
	atlas        *image.RGBA
	quads        []float32
	runs         []uint32
	last         time.Time
	count, late  int
	worst, total time.Duration
	energy       float32
	sampled      time.Time
	animation    time.Duration
}

// Keep the normal muted page underneath. If the helper cannot link the
// optional shader it skips this run and the static privacy symbol remains.
func (s *submission) compose(p *page, now time.Time, q []float32, r []uint32) ([]float32, []uint32, error) {
	b := &s.batch
	if b.atlas != p.orb {
		a := p.orb
		if err := s.Texture(orbTexture, a.Rect.Dx(), a.Rect.Dy(), 0, 0, a.Rect.Dx(), a.Rect.Dy(), a.Pix); err != nil {
			return q, r, err
		}
		b.atlas = a
	}
	// libcountertop UIFrame takes four 9-float vertices and a 40-word
	// run (slot, texture, scissor, first, count, tm, tm2).
	// Advance by monotonic presentation intervals, bounding motion after a stall.
	dt := now.Sub(b.sampled)
	if b.sampled.IsZero() {
		b.animation = time.Duration(now.UnixMilli()%120000) * time.Millisecond
	}
	if dt > time.Second {
		b.energy = 0
	}
	b.sampled = now
	dt = max(0, min(dt, max(100*time.Millisecond, p.interval())))
	b.animation += dt
	phase := float32((b.animation % (120 * time.Second)).Seconds() * math.Pi / 60)
	lift := float32(3 * math.Sin(float64(phase)*19))
	run := [40]uint32{orbSlot, orbTexture, 0, 0, 0, 0, uint32(len(q) / 36), 1, math.Float32bits(phase), math.Float32bits(lift)}
	if !p.model.Muted && (p.model.Known || p.model.Page != "Microphone") {
		run[10] = math.Float32bits(1)
	}
	var energy float32
	if p.model.Voice && !p.model.Muted && (p.model.Known || p.model.Page != "Microphone") {
		run[10] = math.Float32bits(2)
		if meter, ok := panel.(interface{ audioLevel() float32 }); ok {
			energy = meter.audioLevel()
		}
		switch p.model.Phase {
		case "Thinking":
			energy = .23 + .09*float32(math.Sin(float64(phase)*36))
		case "Listening":
			energy = .10 + .62*energy
		case "Speaking":
			energy = .14 + .68*energy
		case "Follow-up listening":
			energy = .07 + .50*energy
		default:
			energy = 0
		}
	}
	tau := .22
	if energy > b.energy {
		tau = .105
	}
	blend := float32(1 - math.Exp(-dt.Seconds()/tau))
	b.energy += max(-.18, min(.18, blend*(min(1, max(0, energy))-b.energy)))
	if p.model.Muted || !p.model.Voice {
		b.energy = 0
	}
	run[11] = math.Float32bits(b.energy)
	b.runs = append(append(b.runs[:0], r...), run[:]...)
	b.quads = append(b.quads[:0], q...)
	rect := glass.AnimationBounds(p.model.Portrait)
	for _, xy := range [4]image.Point{{0, 0}, {glass.OrbWidth, 0}, {glass.OrbWidth, glass.OrbHeight}, {0, glass.OrbHeight}} {
		pt := rect.Min.Add(xy)
		if p.current != nil && p.current.view != nil && p.current.view.Soft {
			dst := p.current.view.SoftOrbBounds
			pt = dst.Min.Add(image.Pt(xy.X*dst.Dx()/glass.OrbWidth, xy.Y*dst.Dy()/glass.OrbHeight))
		}
		// VsGLSL passes texcoord0 through unchanged. The atlas shader
		// deforms each shell around (0,0), in pixels relative to the center.
		u, v := float32(xy.X-glass.OrbWidth/2), float32(xy.Y-glass.OrbHeight/2)
		if cpuOrb {
			u, v = float32(xy.X)/glass.OrbWidth, float32(xy.Y)/glass.OrbHeight
		}
		b.quads = append(b.quads, float32(pt.X), float32(pt.Y), 0, u, v, 1, 1, 1, 1)
	}
	return b.quads, b.runs, nil
}

func (b *orbBatch) sample(end time.Time, step time.Duration) {
	if !b.last.IsZero() {
		gap := end.Sub(b.last)
		b.worst = max(gap, b.worst)
		b.total += gap
		if gap > step*3/2 {
			b.late++
		}
		b.count++
		if b.count == 30 {
			log.Printf("orb target_us=%d intervals=30 fps=%.2f worst_us=%d over_1_5x=%d", step.Microseconds(), 30/b.total.Seconds(), b.worst.Microseconds(), b.late)
			b.total, b.late = 0, 0
			b.count, b.worst = 0, 0
		}
	}
	b.last = end
}
