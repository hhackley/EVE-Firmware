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
	return backend.New(s, w)
}

func (p *page) orbActive(now time.Time) bool {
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
		p.orb = p.model.PilotOrbAtlas(p.wall())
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
	phase, lift := glass.PilotOrbPhase(now)
	run := [40]uint32{orbSlot, orbTexture, 0, 0, 0, 0, uint32(len(q) / 36), 1, math.Float32bits(phase), math.Float32bits(lift)}
	if !p.model.Muted {
		run[10] = math.Float32bits(1)
	}
	var energy float32
	if p.model.Voice && !p.model.Muted {
		run[10] = math.Float32bits(2)
		if meter, ok := panel.(interface{ audioLevel() float32 }); ok {
			energy = meter.audioLevel()
		}
		if p.model.Phase == "Thinking" {
			energy = .25 + .15*float32(math.Sin(float64(phase)*36))
		}
	}
	b.energy += .45 * (energy - b.energy)
	run[11] = math.Float32bits(b.energy)
	b.runs = append(append(b.runs[:0], r...), run[:]...)
	b.quads = append(b.quads[:0], q...)
	rect := glass.AnimationBounds(p.model.Portrait)
	for _, xy := range [4]image.Point{{0, 0}, {glass.OrbWidth, 0}, {glass.OrbWidth, glass.OrbHeight}, {0, glass.OrbHeight}} {
		pt := rect.Min.Add(xy)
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
