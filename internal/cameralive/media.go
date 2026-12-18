// Package cameralive passes compressed camera access units to the native
// display helper. It never decodes pixels or routes audio through the mixer.
package cameralive

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/fmp4"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mp4/codecs"
	"github.com/ygelfand/libcountertop/pkg/display/surface"
)

var invalid = errors.New("invalid live camera media")

func block(r io.Reader, limit uint32) ([]byte, error) {
	var size uint32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return nil, err
	}
	if size == 0 || size > limit {
		return nil, invalid
	}
	data := make([]byte, size)
	_, err := io.ReadFull(r, data)
	return data, err
}

type track struct {
	id, w, h int
	codec    uint32
	scale    int64
	params   [][]byte
	keyed    bool
	origin   int64
	nextDTS  int64
}

func videoTrack(data []byte) (track, error) {
	var init fmp4.Init
	if err := init.Unmarshal(bytes.NewReader(data)); err != nil {
		return track{}, err
	}
	for _, t := range init.Tracks {
		v := track{id: t.ID, scale: int64(t.TimeScale)}
		switch c := t.Codec.(type) {
		case *codecs.H264:
			var s h264.SPS
			if s.Unmarshal(c.SPS) != nil || len(c.PPS) == 0 {
				return track{}, invalid
			}
			v.w, v.h, v.codec, v.params = s.Width(), s.Height(), surface.AVC, [][]byte{c.SPS, c.PPS}
		case *codecs.H265:
			var s h265.SPS
			if s.Unmarshal(c.SPS) != nil || len(c.VPS) == 0 || len(c.PPS) == 0 {
				return track{}, invalid
			}
			v.w, v.h, v.codec, v.params = s.Width(), s.Height(), surface.HEVC, [][]byte{c.VPS, c.SPS, c.PPS}
		default:
			continue
		}
		if v.scale <= 0 || v.scale > 1e9 || v.w < 16 || v.h < 16 || v.w > 4096 || v.h > 4096 {
			return track{}, invalid
		}
		return v, nil
	}
	return track{}, invalid
}

func (v *track) fragment(data []byte, send func(time.Duration, []byte) error) error {
	var parts fmp4.Parts
	if err := parts.Unmarshal(data); err != nil {
		return err
	}
	for _, p := range parts {
		for _, t := range p.Tracks {
			if t.ID != v.id {
				continue
			}
			// Tolerate modest overlap in decode timestamps across HA fragments.
			// A larger timeline jump needs a fresh decoder and live edge.
			if t.BaseTime > 1<<60 {
				return invalid
			}
			dts := int64(t.BaseTime)
			if v.keyed {
				if dts < v.nextDTS-v.scale/2 || dts > v.nextDTS+3*v.scale {
					return invalid
				}
				dts = max(dts, v.nextDTS)
			}
			for _, s := range t.Samples {
				pts := dts + int64(s.PTSOffset)
				dts += int64(s.Duration)
				var units h264.AVCC
				if len(s.Payload) > 2<<20 || units.Unmarshal(s.Payload) != nil || len(units) == 0 {
					return invalid
				}
				for _, n := range units {
					if len(n) == 0 {
						return invalid
					}
				}
				key := h264.IsRandomAccess(units)
				if v.codec == surface.HEVC {
					key = h265.IsRandomAccess(units)
				}
				if !v.keyed {
					if !key {
						continue
					}
					v.keyed, v.origin = true, pts
				}
				v.nextDTS = dts
				if key {
					units = append(append(h264.AVCC{}, v.params...), units...)
				}
				annex, err := h264.AnnexB(units).Marshal()
				if err != nil {
					return err
				}
				delta := pts - v.origin
				if delta < -v.scale || delta > v.scale*86400 {
					return invalid
				}
				at := time.Duration(delta/v.scale)*time.Second + time.Duration(delta%v.scale)*time.Second/time.Duration(v.scale)
				if err = send(max(0, at), annex); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
