//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	"image"
	"math"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
)

// The helper owns texture names for the lifetime of the UI layer. Recycle
// these IDs instead of allocating a GL texture for each catalog band.
const (
	viewportProgram = 6
	viewportTexture = orbTexture + 1
	viewportSlots   = 12
	viewportPatches = 12
	viewportAhead   = 2
)

const viewportFragment = `
uniform highp sampler2D tex;
in vec2 uv;
out vec4 frag_color;
void main() {
    vec4 p = texture(tex, uv);
    frag_color = vec4(p.rgb / max(p.a, 1.0 / 255.0), p.a);
}
`

type viewportBand struct {
	tile  *glass.ViewportTile
	index int
	key   any
	stale bool
}

type viewportWork struct {
	source *glass.Viewport
	index  int
}

// All cache and gesture mutations occur on the window thread. The worker
// paints one immutable band at a time and returns it through QueueCommand.
type nativeViewport struct {
	source    *glass.Viewport
	slots     [viewportSlots]viewportBand
	work      *viewportWork
	ready     viewportBand
	offset    int
	displayed int
	direction int
	movement  bool
	touch     time.Time
}

func (v *nativeViewport) setSource(source *glass.Viewport) {
	if v.source == source {
		return
	}
	for i, b := range v.slots {
		if b.tile == nil {
			continue
		}
		if source == nil || source.Bounds != v.source.Bounds || source.BandHeight != v.source.BandHeight ||
			b.index >= source.Bands || source.BandIdentity(b.index) != v.source.BandIdentity(b.index) {
			v.slots[i] = viewportBand{}
		} else {
			v.slots[i].stale = source.BandKey(b.index) != b.key
		}
	}
	v.source = source
	if b := v.ready; b.tile != nil && (source == nil || b.index >= source.Bands ||
		source.BandBounds(b.index) != b.tile.Rect || source.BandKey(b.index) != b.key) {
		v.ready = viewportBand{}
	}
	if source == nil {
		v.movement = false
		v.touch = time.Time{}
	}
}

func (v *nativeViewport) move(offset int, touch time.Time) bool {
	if offset == v.offset {
		return false
	}
	v.direction = 1
	if offset < v.offset {
		v.direction = -1
	}
	v.offset, v.movement = offset, true
	if !touch.IsZero() {
		v.touch = touch
	}
	return true
}

func (v *nativeViewport) slot(index int) int {
	for i, b := range v.slots {
		if b.tile != nil && b.index == index {
			return i
		}
	}
	return -1
}

func (v *nativeViewport) wanted(index int) bool {
	first, end := v.source.VisibleBands(v.offset)
	return index >= first-viewportAhead && index < end+viewportAhead
}

func (v *nativeViewport) next() int {
	first, end := v.source.VisibleBands(v.offset)
	for n := first; n < end; n++ {
		if v.slot(n) < 0 {
			return n
		}
	}
	for n := first; n < end; n++ {
		if v.slots[v.slot(n)].stale {
			return n
		}
	}
	for d := 0; d < viewportAhead; d++ {
		a, b := end+d, first-1-d
		if v.direction < 0 {
			a, b = b, a
		}
		for _, n := range [2]int{a, b} {
			if n >= 0 && n < v.source.Bands {
				slot := v.slot(n)
				if slot < 0 || v.slots[slot].stale {
					return n
				}
			}
		}
	}
	return -1
}

func (v *nativeViewport) prepare(w *gg.Window, metrics *scrollProfile) {
	if v.source == nil || v.work != nil || v.ready.tile != nil {
		return
	}
	index := v.next()
	if index < 0 {
		return
	}
	job := &viewportWork{v.source, index}
	v.work = job
	go func() {
		tile := glass.PilotViewportBand(job.source, job.index)
		w.QueueCommand(func(w *gg.Window) {
			v.work = nil
			if metrics != nil {
				metrics.prepared++
			}
			if v.source != nil && job.index < v.source.Bands && v.wanted(job.index) &&
				(v.source == job.source || v.source.BandBounds(index) == tile.Rect &&
					v.source.BandKey(index) == job.source.BandKey(index)) {
				v.ready = viewportBand{tile: tile, index: index, key: job.source.BandKey(index)}
				w.InvalidateRender()
				return
			}
			v.prepare(w, metrics)
		})
	}()
}

func (v *nativeViewport) hit(pt image.Point) (string, image.Rectangle) {
	if v.source == nil {
		return "", image.Rectangle{}
	}
	if pt.In(v.source.Bounds) {
		index := (pt.Y - v.source.Bounds.Min.Y + v.displayed) / v.source.BandHeight
		if slot := v.slot(index); slot >= 0 {
			return v.slots[slot].tile.Hit(pt, v.source.Bounds, v.displayed)
		}
	}
	for _, layer := range v.source.Overlays {
		if layer.Visible(v.displayed) {
			if a, r := layer.Hit(pt, layer.Rect, 0); a != "" {
				return a, r
			}
		}
	}
	return "", image.Rectangle{}
}

type viewportBatch struct {
	quads       []float32
	runs        []uint32
	patch       [viewportPatches]*glass.ViewportTile
	placeholder *glass.ViewportTile
}

func (s *submission) uploadTile(id uint32, tile *glass.ViewportTile) error {
	w, h := tile.Rect.Dx(), tile.Rect.Dy()
	return s.Texture(id, w, h, 0, 0, w, h, tile.Pix)
}

func (v *nativeViewport) victim() int {
	first, end := v.source.VisibleBands(v.offset)
	slot, distance := 0, -1
	for i, b := range v.slots {
		if b.tile == nil {
			return i
		}
		d := max(first-b.index, b.index-end+1)
		if d > distance {
			slot, distance = i, d
		}
	}
	return slot
}

// Insert the viewport runs after the stationary image. Run ranges address
// explicit quad indices, so appending vertices preserves the existing clips
// and keeps toolkit feedback above the moving content.
func (s *submission) composeViewport(v *nativeViewport, width, height int, size image.Point, q []float32, r []uint32) ([]float32, []uint32, error) {
	b := &s.viewport
	uploaded := -1
	if v.ready.tile != nil {
		if v.wanted(v.ready.index) {
			slot := v.slot(v.ready.index)
			if slot < 0 {
				slot = v.victim()
			}
			if err := s.uploadTile(viewportTexture+uint32(slot), v.ready.tile); err != nil {
				return q, r, err
			}
			// Resident GPU bands need only their geometry and targets in Go.
			v.ready.tile.Pix = nil
			v.slots[slot] = v.ready
			uploaded = slot
		}
		v.ready = viewportBand{}
	}
	b.quads = append(b.quads[:0], q...)
	const runWords = 40
	base := 0
	for i := 0; i < len(r); i += runWords {
		if r[i] == 4 { // pinned gogui slotImage
			base = i + runWords
			break
		}
	}
	b.runs = append(b.runs[:0], r[:base]...)
	sx, sy := float32(width)/float32(size.X), float32(height)/float32(size.Y)
	first, end := v.source.VisibleBands(v.offset)
	hasContent := false
	for n := first; n < end; n++ {
		slot := v.slot(n)
		if slot < 0 {
			continue
		}
		hasContent = true
		b.quad(viewportTexture+uint32(slot), v.source.BandBounds(n).Sub(image.Pt(0, v.offset)), v.source.Bounds, sx, sy)
		if s.scroll != nil && slot != uploaded {
			s.scroll.reused++
		}
	}
	if tile := v.source.Placeholder; !hasContent && tile != nil {
		const id = viewportTexture + viewportSlots + viewportPatches
		if b.placeholder != tile {
			if err := s.uploadTile(id, tile); err != nil {
				return q, r, err
			}
			b.placeholder = tile
		}
		b.quad(id, tile.Rect, v.source.Bounds, sx, sy)
	}
	for i, layer := range v.source.Overlays {
		id := viewportTexture + viewportSlots + uint32(i)
		if b.patch[i] != layer.ViewportTile {
			if err := s.uploadTile(id, layer.ViewportTile); err != nil {
				return q, r, err
			}
			b.patch[i] = layer.ViewportTile
		}
		if layer.Visible(v.offset) {
			b.quad(id, layer.Rect, layer.Rect, sx, sy)
		}
	}
	b.runs = append(b.runs, r[base:]...)
	return b.quads, b.runs, nil
}

func (b *viewportBatch) quad(id uint32, dst, clip image.Rectangle, sx, sy float32) {
	// UIFrame takes four nine-float vertices per quad and 40 words per
	// run. The helper converts the logical scissor to native orientation.
	x0, y0 := math.Round(float64(float32(clip.Min.X)*sx)), math.Round(float64(float32(clip.Min.Y)*sy))
	x1, y1 := math.Round(float64(float32(clip.Max.X)*sx)), math.Round(float64(float32(clip.Max.Y)*sy))
	run := [40]uint32{viewportProgram, id, uint32(x0), uint32(y0), uint32(x1 - x0), uint32(y1 - y0), uint32(len(b.quads) / 36), 1}
	b.runs = append(b.runs, run[:]...)
	for _, pt := range [4]image.Point{dst.Min, {X: dst.Max.X, Y: dst.Min.Y}, dst.Max, {X: dst.Min.X, Y: dst.Max.Y}} {
		u, v := float32(pt.X-dst.Min.X)/float32(dst.Dx()), float32(pt.Y-dst.Min.Y)/float32(dst.Dy())
		b.quads = append(b.quads, float32(pt.X)*sx, float32(pt.Y)*sy, 0, u, v, 1, 1, 1, 1)
	}
}
