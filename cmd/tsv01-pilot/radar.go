//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
)

const radarCredit = "NEXRAD via Iowa Environmental Mesonet   /   (c) OpenStreetMap contributors"

type scan struct {
	at     time.Time
	pixels *image.NRGBA
}
type scans struct {
	frames         []scan
	loading, stale bool
}
type radarPlayer struct {
	inbox chan scans
	scans
	next, step time.Time
	index      int
}

func decodeScans(b []byte) scans {
	var data struct {
		Loading, Stale bool
		Frames         []struct {
			At    int64
			Image []byte
		}
	}
	if json.Unmarshal(b, &data) != nil || len(data.Frames) > 4 {
		return scans{}
	}
	out := scans{loading: data.Loading, stale: data.Stale}
	for _, f := range data.Frames {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(f.Image))
		if err != nil || cfg.Width != 640 || cfg.Height != 360 {
			continue
		}
		src, err := jpeg.Decode(bytes.NewReader(f.Image))
		if err != nil {
			continue
		}
		dst := image.NewNRGBA(src.Bounds())
		draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
		out.frames = append(out.frames, scan{time.Unix(f.At, 0), dst})
	}
	return out
}

func (p *radarPlayer) update(ctx context.Context, now time.Time, a *glass.Conditions, paused bool) {
	select {
	case result := <-p.inbox:
		if paused && len(p.frames) > 0 {
			p.inbox = nil
			p.next = now
			break
		}
		p.inbox = nil
		if len(result.frames) > 0 || len(p.frames) == 0 {
			p.scans = result
			p.index = max(0, len(p.frames)-1)
			p.step = now.Add(2 * time.Second)
		} else {
			p.stale = true
			p.loading = false
		}
		p.next = now.Add(90 * time.Second)
		if result.loading {
			p.next = now.Add(3 * time.Second)
		}
	default:
	}
	if p.inbox == nil && !now.Before(p.next) && (!paused || len(p.frames) == 0) {
		ch := make(chan scans, 1)
		p.inbox = ch
		go func() {
			var result scans
			if c, err := terminal.OpenHousehold(kitchen.Root, "0.0.13"); err == nil {
				if b, err := c.House(ctx, "radar", "", "", 0, 0); err == nil {
					result = decodeScans(b)
				}
			}
			ch <- result
		}()
	}
	a.RadarStatus = "Radar unavailable"
	if len(p.frames) == 0 {
		if p.loading || p.inbox != nil {
			a.RadarStatus = "Loading radar"
		}
		return
	}
	age := now.Sub(p.frames[len(p.frames)-1].at)
	if age > time.Hour {
		p.frames = nil
		p.next = now
		return
	}
	if !paused && now.After(p.step) {
		p.index = (p.index + 1) % len(p.frames)
		p.step = now.Add(1300 * time.Millisecond)
	}
	f := p.frames[p.index]
	a.Radar = f.pixels
	a.Animated = len(p.frames) > 1
	a.RadarStatus = fmt.Sprintf("%s    /    %d of %d", f.at.In(now.Location()).Format("Mon 15:04 MST"), p.index+1, len(p.frames))
	if p.stale || age > 15*time.Minute {
		a.RadarStatus = "Stale   /   " + a.RadarStatus
	}
	a.Credit = radarCredit
}
