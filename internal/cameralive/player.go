package cameralive

import (
	"context"
	"errors"
	"image"
	"io"
	"sync/atomic"
	"time"

	"github.com/ygelfand/libcountertop/pkg/display/geometry"
	"github.com/ygelfand/libcountertop/pkg/display/surface"
)

// The native UI is layer 5. Only the fitted camera rectangle covers it.
const videoZ = 6

var ids atomic.Uint32

type Screen interface {
	Native() (int, int)
	Orientation() geometry.Orientation
}

type Decoder interface {
	VideoOpen(uint32, uint32, int, int, int, uint32, string) error
	VideoClock(uint32, time.Duration, bool) error
	VideoSample(uint32, time.Duration, uint32, []byte) (surface.Played, error)
	VideoPlace(uint32, float32, float32, surface.Matrix, int, bool) error
	VideoClose(uint32) error
}

func fit(area image.Rectangle, w, h int) geometry.Rect {
	x, y := area.Dx(), area.Dy()
	if x*h > y*w {
		x = y * w / h
	} else {
		y = x * h / w
	}
	return geometry.Rect{X: area.Min.X + (area.Dx()-x)/2, Y: area.Min.Y + (area.Dy()-y)/2, W: x, H: y}
}

// Play uses the same surface protocol as LANovo's video.Player, with a
// bounded camera viewport instead of that player's full-panel placement.
// Cancelling ctx must also interrupt the HTTP reader.
func Play(parent context.Context, screen Screen, c Decoder, open func(context.Context) (io.ReadCloser, error), ready func(), area func() image.Rectangle) (err error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	// A malformed container must not terminate the terminal.
	defer func() {
		if recover() != nil {
			err = invalid
		}
	}()
	deadline := time.AfterFunc(45*time.Second, cancel)
	defer deadline.Stop()
	r, err := open(ctx)
	if err != nil {
		return err
	}
	defer r.Close()
	data, err := block(r, 512<<10)
	if err != nil {
		return err
	}
	v, err := videoTrack(data)
	if err != nil {
		return err
	}
	id := 2000 + ids.Add(1)
	if err = c.VideoOpen(id, v.codec, v.w, v.h, videoZ, 0, ""); err != nil {
		return err
	}
	defer c.VideoClose(id)
	if err = c.VideoPlace(id, 0, 0, surface.Matrix{DsDx: 1, DsDy: 1}, videoZ, false); err != nil {
		return err
	}
	deadline.Reset(14 * time.Second)
	fw, fh := screen.Native()
	var shown uint32
	var start time.Time
	var done chan struct{}
	defer func() {
		cancel()
		if done != nil {
			<-done
		}
	}()
	send := func(at time.Duration, au []byte) error {
		// Do not replay a large backlog after a transport outage.
		if !start.IsZero() && (at > time.Since(start)+10*time.Second || time.Since(start) > at+10*time.Second) {
			return invalid
		}
		for ctx.Err() == nil {
			pl, err := c.VideoSample(id, at, 0, au)
			if err == nil && start.IsZero() {
				if err := c.VideoClock(id, 0, true); err != nil {
					return err
				}
				start = time.Now()
			}
			if pl.Shown > shown {
				deadline.Reset(8 * time.Second)
				if shown == 0 {
					ready()
					done = make(chan struct{})
					go func() {
						defer close(done)
						tick := time.NewTicker(40 * time.Millisecond)
						defer tick.Stop()
						var last image.Rectangle
						var rotation geometry.Orientation
						for ctx.Err() == nil {
							rect, o := area(), screen.Orientation()
							if rect != last || o != rotation {
								last, rotation = rect, o
								target := fit(rect, v.w, v.h)
								x, y, m, _ := o.Place(fw, fh, target, v.w, v.h)
								if c.VideoPlace(id, x, y, m, videoZ, !rect.Empty()) != nil {
									cancel()
									return
								}
							}
							select {
							case <-ctx.Done():
								return
							case <-tick.C:
							}
						}
					}()
				}
				shown = pl.Shown
			}
			if !errors.Is(err, surface.Full) {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(6 * time.Millisecond):
			}
		}
		return ctx.Err()
	}
	for ctx.Err() == nil {
		data, err = block(r, 8<<20)
		if err != nil {
			return err
		}
		if err = v.fragment(data, send); err != nil {
			return err
		}
	}
	return ctx.Err()
}
