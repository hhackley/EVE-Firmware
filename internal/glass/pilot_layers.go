//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	_ "embed"
	"encoding/binary"
	"math"
)

// Opaque public artwork only. Timers and alarms share the empty plate.
// Keys are exact so a new field, layout or audience falls back to painting.
func pilotLayerKeys() []layerKey {
	var keys []layerKey
	for _, p := range []bool{false, true} {
		keys = append(keys, layerKey{layout: weatherShell, field: sky, portrait: p},
			layerKey{layout: smartShell, field: smartField, portrait: p},
			layerKey{layout: timeShell, field: dusk, portrait: p})
		for _, id := range []fieldID{dawn, daylight, dusk, night} {
			keys = append(keys, layerKey{layout: launcherShell, field: id, cards: appsPerPage, portrait: p})
		}
	}
	return keys
}

//go:embed pilot_layers.rle
var pilotLayers string

// Expand RGB + run length straight into the destination. No new frame
// slots, decoded layers or full-screen temporary buffers.
func (v *View) pilotLayer(k layerKey) bool {
	defer measureDraw("Background")()
	data := pilotLayers
	for _, key := range pilotLayerKeys() {
		n := int(binary.LittleEndian.Uint32([]byte(data[:4])))
		data = data[4:]
		if key != k {
			data = data[n:]
			continue
		}
		dst := v.Pix
		for i := 0; i < n; i += 4 {
			if i&4095 == 0 && interrupted() {
				return true
			}
			word := binary.LittleEndian.Uint32([]byte(data[i : i+4]))
			for range word >> 24 {
				binary.LittleEndian.PutUint32(dst, word|0xff000000)
				dst = dst[4:]
			}
		}
		return true
	}
	return false
}

// The panel interiors are opaque. Compute the original shader coefficients
// once per scanline, including its 32-pixel shadow above and below.
func (c canvas) pilotSpan(x, y, w, h, j, inset, fill int, alpha float64, glass bool) {
	if !glass && (j < 0 || j >= h) {
		return
	}
	t := (float64(j) + .5) / float64(h)
	d := -float64(min(j, h-1-j)) - .5
	shine := 0.
	if glass {
		if d > 1 {
			fill = 0x4d4aa3
			alpha = .13 * glow(d/17, 0) * clip(t+.1)
		} else if d > 0 {
			return
		} else {
			alpha = clip(alpha + .12*sq(1-t) + .13*glow(d/12, 0))
			shine = .75*glow(d/1.8, 0) + .24*glow(d/7, 0)
		}
	}
	a := col(fill)
	at := c.PixOffset(x+inset, y)
	row := c.Pix[at : at+4*(w-2*inset)]
	for i := inset; len(row) > 0; i++ {
		f := shine * (.35 + .65*math.Abs((float64(i)+.5)/float64(w)+t-1))
		blend := func(v byte, z float64) byte {
			b := float64(v)
			b += (z - b) * alpha
			return byte(b + (255-b)*f + .5)
		}
		row[0], row[1], row[2] = blend(row[0], a.r), blend(row[1], a.g), blend(row[2], a.b)
		row[3] = 255
		row = row[4:]
	}
}
