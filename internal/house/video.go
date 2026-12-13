package house

import (
	scale "golang.org/x/image/draw"
	"image"
	"image/color"
	"image/draw"
	"sync"
)

type Camera struct {
	ID                           uint16
	Name                         string
	Allowed, Available, Doorbell bool
}
type Cameras [8]Camera

func (c Cameras) Get(id uint16) Camera {
	for _, v := range c {
		if id != 0 && id == v.ID && v.Allowed {
			return v
		}
	}
	return Camera{}
}

// Stream handles are opaque, revocable and own their transient frame buffers.
// A compositor must recheck authorization even for an already-issued handle.
type Video interface {
	DiscoverCameras() Cameras
	Open(uint16) uint64
	Present(uint64, *image.RGBA, image.Rectangle) bool
	Poll(uint64) string
	Close(uint64)
}
type Pattern struct {
	mu      sync.Mutex
	cameras Cameras
	id      uint16
	serial  uint64
	frame   *image.RGBA
	tick    int
}

func VideoFixture() *Pattern {
	return &Pattern{cameras: Cameras{{1, "Front porch", true, true, true}, {2, "Garden", true, true, false}, {3, "Driveway", true, false, false}, {4, "Private", false, true, false}}}
}
func (p *Pattern) DiscoverCameras() Cameras {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.cameras
	for i, v := range c {
		if !v.Allowed {
			c[i] = Camera{}
		}
	}
	return c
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
	p.stop()
	if !p.cameras.Get(id).Available {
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
	if p.serial != token || !p.cameras.Get(p.id).Available {
		return "Stream failed"
	}
	if p.frame == nil {
		p.frame = image.NewRGBA(image.Rect(0, 0, 640, 360))
	}
	p.tick++
	// Transient synthetic calibration bars, with a moving time marker.
	bars := []uint32{0xb2ccf3, 0x88e2d1, 0x47b8b6, 0x4482bb, 0x665abe, 0x9865ba, 0xdf92b4, 0xf2c299}
	fill := func(r image.Rectangle, n uint32) {
		draw.Draw(p.frame, r, image.NewUniform(color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}), image.Point{}, draw.Src)
	}
	for i := range bars {
		fill(image.Rect(i*80, 0, i*80+80, 360), bars[(i+int(p.id))%8])
	}
	fill(image.Rect(0, 270, 640, 360), 0x202740)
	x := p.tick * 13 % 620
	fill(image.Rect(x, 287, x+20, 342), 0xffffff)
	return "Viewing"
}
func (p *Pattern) Present(token uint64, dst *image.RGBA, r image.Rectangle) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.serial != token || p.frame == nil || !p.cameras.Get(p.id).Available {
		return false
	}
	scale.NearestNeighbor.Scale(dst, r, p.frame, p.frame.Bounds(), draw.Src, nil)
	return true
}
