//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	"image"
	"math"
	"strings"

	"github.com/ygelfand/LANovo/internal/glass"
)

const timeTexture = viewportTexture + viewportSlots + viewportPatches + 1

type timeBatch struct {
	viewportBatch
	uploaded bool
}

func (s *submission) composeTime(p *page, q []float32, r []uint32) ([]float32, []uint32, error) {
	b := &s.clock
	atlas := glass.TimeAtlas()
	if !b.uploaded {
		w, h := atlas.Rect.Dx(), atlas.Rect.Dy()
		if err := s.Texture(timeTexture, w, h, 0, 0, w, h, atlas.Pix); err != nil {
			return q, r, err
		}
		b.uploaded = true
	}
	f := p.current
	b.quads = append(b.quads[:0], q...)
	b.runs = append(b.runs[:0], r...)
	sx, sy := float32(f.width)/float32(f.view.Rect.Dx()), float32(f.height)/float32(f.view.Rect.Dy())
	now := p.wall()
	for _, widget := range f.view.TimeWidgets() {
		if p.model.Page != f.model.Page || p.model.Day == nil || p.model.Day.AlarmRinging || p.model.Day.TimerRinging {
			break
		}
		value, progress := widget.Read(p.model, now)
		dst := widget.Digits
		if value != "" {
			unit := min(dst.Dx()*4/(3*len(value)+1), dst.Dy()*glass.TimeGlyphWidth/glass.TimeGlyphHeight)
			step := 3 * unit / 4
			w := step*(len(value)-1) + unit
			h := unit * glass.TimeGlyphHeight / glass.TimeGlyphWidth
			left, top := dst.Min.X+(dst.Dx()-w)/2, dst.Min.Y+(dst.Dy()-h)/2
			for i, ch := range value {
				k := strings.IndexRune(glass.TimeCharacters, ch)
				if k < 0 || ch == ' ' {
					continue
				}
				src := image.Rect(k*glass.TimeGlyphWidth, 0, (k+1)*glass.TimeGlyphWidth, glass.TimeGlyphHeight)
				dr := image.Rect(left+i*step, top, left+i*step+unit, top+h)
				b.region(dr, dst, src, atlas.Rect, sx, sy)
			}
		}
		if !widget.Progress.Empty() && progress > 0 {
			bar := widget.Progress
			bar.Max.X = bar.Min.X + max(1, int(float64(bar.Dx())*progress))
			b.region(bar, widget.Progress, timeSwatch(true), atlas.Rect, sx, sy)
		}
		if !widget.Dial.Eq(image.Point{}) && p.model.Day.ClockValid {
			minute := float64(now.Minute()) / 60
			b.hand(widget.Dial, 52, 8, (float64(now.Hour())+minute)/12, false, atlas.Rect, sx, sy)
			b.hand(widget.Dial, 77, 5, minute, true, atlas.Rect, sx, sy)
			center := image.Rect(widget.Dial.X-5, widget.Dial.Y-5, widget.Dial.X+5, widget.Dial.Y+5)
			b.region(center, center, timeSwatch(false), atlas.Rect, sx, sy)
		}
	}
	return b.quads, b.runs, nil
}

func timeSwatch(accent bool) image.Rectangle {
	x, y := len(glass.TimeCharacters)*glass.TimeGlyphWidth+2, 2
	if accent {
		y += 8
	}
	return image.Rect(x, y, x+2, y+2)
}

func (b *timeBatch) region(dst, clip, src, atlas image.Rectangle, sx, sy float32) {
	if dst.Empty() {
		return
	}
	b.quad(timeTexture, dst, clip, sx, sy)
	i := len(b.quads) - 36
	for j := 0; j < 36; j += 9 {
		b.quads[i+j+3] = (float32(src.Min.X) + b.quads[i+j+3]*float32(src.Dx())) / float32(atlas.Dx())
		b.quads[i+j+4] = (float32(src.Min.Y) + b.quads[i+j+4]*float32(src.Dy())) / float32(atlas.Dy())
	}
}

func (b *timeBatch) hand(center image.Point, length, width int, turn float64, accent bool, atlas image.Rectangle, sx, sy float32) {
	s, c := math.Sincos(turn * 2 * math.Pi)
	x, y := float64(center.X), float64(center.Y)
	r := image.Rect(center.X-92, center.Y-92, center.X+92, center.Y+92)
	b.region(r, r, timeSwatch(accent), atlas, sx, sy)
	start := len(b.quads) - 36
	for i, corner := range [][2]float64{{0, -1}, {1, -1}, {1, 1}, {0, 1}} {
		l, w := corner[0]*float64(length), corner[1]*float64(width)/2
		b.quads[start+9*i] = float32(x+l*s+w*c) * sx
		b.quads[start+9*i+1] = float32(y-l*c+w*s) * sy
	}
}
