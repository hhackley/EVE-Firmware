package house

import (
	"image"
	"image/color"
	"image/draw"
	"sync"
	"time"

	scale "golang.org/x/image/draw"
)

type Camera struct {
	Directions                             [4]string
	Presets                                [8]string
	Motion, Person                         string
	ID                                     uint16
	Name, Location                         string
	Allowed, Metadata, Available, Doorbell bool
	View, Receive, Display, Event          bool
}

func (c Camera) CanView() bool {
	return c.Allowed && c.Metadata && c.Available && c.View && c.Receive && c.Display
}

type Cameras [8]Camera

func (c Cameras) Get(id uint16) Camera {
	for _, v := range c {
		if id != 0 && id == v.ID && v.Allowed && v.Metadata {
			return v
		}
	}
	return Camera{}
}

// The native snapshot viewer and the lab pattern own transient
// frames. Catalog permission alone conveys no viewing or retention rights.
type Video interface {
	DiscoverCameras() Cameras
	Open(uint16) uint64
	Present(uint64, *image.RGBA, image.Rectangle) bool
	Poll(uint64) string
	Close(uint64)
}

const PatternWidth, PatternHeight = 640, 360
const frameLifetime = 2 * time.Second

type Pattern struct {
	mu      sync.Mutex
	cameras Cameras
	id      uint16
	serial  uint64
	frame   *image.RGBA
	at      time.Time
	tick    int
}

func VideoFixture() *Pattern {
	return NewVideoFixture(Cameras{
		{ID: 1, Name: "Front porch", Location: "Entry", Allowed: true, Metadata: true, Available: true, Doorbell: true, View: true, Receive: true, Display: true, Event: true},
		{ID: 2, Name: "Garden", Location: "Courtyard", Allowed: true, Metadata: true, Available: true, View: true, Receive: true, Display: true},
		{ID: 3, Name: "Driveway", Location: "Outside", Allowed: true, Metadata: true, View: true, Receive: true, Display: true},
		{ID: 4, Name: "Private", Allowed: false, Metadata: true, Available: true},
	})
}

func NewVideoFixture(c Cameras) *Pattern { return &Pattern{cameras: c} }

func (p *Pattern) DiscoverCameras() Cameras {
	p.mu.Lock()
	defer p.mu.Unlock()
	var projected Cameras
	n := 0
	for _, c := range p.cameras {
		if c.ID != 0 && c.Allowed && c.Metadata && projected.Get(c.ID).ID == 0 {
			projected[n] = c
			n++
		}
	}
	return projected
}

func (p *Pattern) Revoke(id uint16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, c := range p.cameras {
		if c.ID == id {
			p.cameras[i] = Camera{}
		}
	}
	if p.id == id {
		p.stop()
	}
}

func (p *Pattern) stop() {
	p.id = 0
	p.at = time.Time{}
	if p.frame != nil {
		clear(p.frame.Pix)
		p.frame = nil
	}
}

func (p *Pattern) Close(token uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if token == 0 || token == p.serial {
		p.stop()
	}
}

func (p *Pattern) Open(id uint16) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.cameras.Get(id).CanView() || p.id != 0 {
		return 0
	}
	p.id = id
	p.serial++
	p.tick = 0
	return p.serial
}

func (p *Pattern) Poll(token uint64) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if token == 0 || p.serial != token || p.id == 0 {
		return "Stream failed"
	}
	c := p.cameras.Get(p.id)
	if !c.Receive || !c.Display || !c.Available {
		p.stop()
		return "Interrupted"
	}
	now := time.Now()
	if p.frame != nil && now.Sub(p.at) >= frameLifetime {
		p.stop()
		return "Interrupted"
	}
	// Draw the fixed test card once. Only the small marker changes afterward.
	const band = 0x202740
	if p.frame == nil {
		p.frame = image.NewRGBA(image.Rect(0, 0, PatternWidth, PatternHeight))
		bars := [...]uint32{0xb2ccf3, 0x88e2d1, 0x47b8b6, 0x4482bb, 0x665abe, 0x9865ba, 0xdf92b4, 0xf2c299}
		for i := range bars {
			p.paint(image.Rect(i*80, 0, i*80+80, 270), bars[(i+int(p.id))%len(bars)])
		}
		p.paint(image.Rect(0, 270, PatternWidth, PatternHeight), band)
	} else {
		p.paint(patternMarker(p.tick), band)
	}
	p.tick = (p.tick + 13) % 620
	p.paint(patternMarker(p.tick), 0xffffff)
	p.at = now
	return "Viewing"
}

func patternMarker(x int) image.Rectangle { return image.Rect(x, 287, x+20, 342) }

func (p *Pattern) paint(r image.Rectangle, n uint32) {
	fill := image.NewUniform(color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255})
	draw.Draw(p.frame, r, fill, image.Point{}, draw.Src)
}

func (p *Pattern) Present(token uint64, dst *image.RGBA, r image.Rectangle) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.cameras.Get(p.id)
	if token == 0 || p.serial != token || p.frame == nil || !c.Receive || !c.Display || !c.Available || time.Since(p.at) >= frameLifetime {
		return false
	}
	scale.NearestNeighbor.Scale(dst, r, p.frame, p.frame.Bounds(), draw.Src, nil)
	return true
}
