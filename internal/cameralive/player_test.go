package cameralive

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"io"
	"testing"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/fmp4"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/fmp4/seekablebuffer"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mp4/codecs"
	"github.com/ygelfand/libcountertop/pkg/display/geometry"
	"github.com/ygelfand/libcountertop/pkg/display/surface"
)

type fake struct {
	samples         int
	visible, closed bool
	cancel          context.CancelFunc
	t               *testing.T
}

func (*fake) Native() (int, int)                { return 800, 1280 }
func (*fake) Orientation() geometry.Orientation { return geometry.Rotate90 }
func (f *fake) VideoOpen(_ uint32, c uint32, w, h, z int, _ uint32, _ string) error {
	if c != surface.AVC || w != 1920 || h != 1080 || z != 6 {
		f.t.Error(c, w, h, z)
	}
	return nil
}
func (*fake) VideoClock(uint32, time.Duration, bool) error { return nil }
func (f *fake) VideoClose(uint32) error                    { f.closed = true; return nil }
func (f *fake) VideoPlace(_ uint32, _, _ float32, _ surface.Matrix, _ int, show bool) error {
	if show {
		f.visible = true
		f.cancel()
	}
	return nil
}
func (f *fake) VideoSample(_ uint32, at time.Duration, _ uint32, b []byte) (surface.Played, error) {
	if at != time.Duration(f.samples)*50*time.Millisecond || !bytes.HasPrefix(b, []byte{0, 0, 0, 1, 0x67}) {
		f.t.Error(at)
	}
	f.samples++
	return surface.Played{Shown: uint32(f.samples - 1)}, nil
}

func TestLiveDecoder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	f := &fake{t: t, cancel: cancel}
	var input bytes.Buffer
	for _, m := range []interface{ Marshal(io.WriteSeeker) error }{
		fmp4.Init{Tracks: []*fmp4.InitTrack{{ID: 1, TimeScale: 90000, Codec: &codecs.H264{SPS: []byte{0x67, 0x42, 0xc0, 0x28, 0xd9, 0, 0x78, 2, 0x27, 0xe5, 0x84, 0, 0, 3, 0, 4, 0, 0, 3, 0, 0xf0, 0x3c, 0x60, 0xc9, 0x20}, PPS: []byte{0x68, 0}}}}},
		fmp4.Parts{{Tracks: []*fmp4.PartTrack{
			{ID: 2, Samples: []*fmp4.Sample{{Duration: 200, Payload: []byte{1}}}},
			{ID: 1, BaseTime: 9999000, Samples: []*fmp4.Sample{
				{Duration: 4500, Payload: []byte{0, 0, 0, 2, 0x41, 1}},
				{Duration: 4500, Payload: []byte{0, 0, 0, 2, 0x65, 1}},
				{Duration: 4500, Payload: []byte{0, 0, 0, 2, 0x65, 2}}}}}}},
	} {
		var b seekablebuffer.Buffer
		if err := m.Marshal(&b); err != nil {
			t.Fatal(err)
		}
		binary.Write(&input, binary.BigEndian, uint32(b.Len()))
		input.Write(b.Bytes())
	}
	r, w := io.Pipe()
	defer w.Close()
	err := Play(ctx, f, f, func(child context.Context) (io.ReadCloser, error) {
		context.AfterFunc(child, func() { r.Close() })
		return struct {
			io.Reader
			io.Closer
		}{io.MultiReader(&input, r), r}, nil
	}, func() {}, func() image.Rectangle { return image.Rect(10, 10, 610, 410) })
	if f.samples != 2 || !f.visible || !f.closed {
		t.Fatal(f.samples, f.visible, f.closed, err)
	}
}
func TestBounds(t *testing.T) {
	if _, err := block(bytes.NewReader([]byte{1, 0, 0, 0}), 8<<20); err == nil {
		t.Fatal("large block")
	}
	for _, r := range []image.Rectangle{image.Rect(35, 138, 765, 1174), image.Rect(54, 218, 845, 675)} {
		b := fit(r, 1920, 1080)
		if b.W > r.Dx() || b.H > r.Dy() || absDiff(b.W*9, b.H*16) > 16 {
			t.Fatal(b)
		}
	}
}
func absDiff(a, b int) int { return max(a-b, b-a) }
