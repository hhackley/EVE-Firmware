//go:build linux && tsv01_pilot && payload && eve_synthetic && !eve_glass_primary

package glass

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

// Regenerate with EVE_BAKE_LAYERS=1 go test -run '^TestPilotLayers$'
// using the pilot tags. Never bake a rendered page or its targets.
func TestPilotLayers(t *testing.T) {
	var out bytes.Buffer
	bake := os.Getenv("EVE_BAKE_LAYERS") == "1"
	for _, k := range pilotLayerKeys() {
		var l layerCache
		src := l.load(k)
		if !bake {
			var v View
			v.resize(src.Rect.Dx(), src.Rect.Dy())
			if !v.pilotLayer(k) || !bytes.Equal(v.Pix, src.Pix) {
				t.Fatal(k)
			}
			continue
		}
		start := out.Len()
		out.Write(make([]byte, 4))
		for p := src.Pix; len(p) > 0; {
			n := 1
			for n < 255 && 4*n < len(p) && bytes.Equal(p[:4], p[4*n:4*n+4]) {
				n++
			}
			out.Write(p[:3])
			out.WriteByte(byte(n))
			p = p[4*n:]
		}
		binary.LittleEndian.PutUint32(out.Bytes()[start:], uint32(out.Len()-start-4))
	}
	if bake {
		if err := os.WriteFile("pilot_layers.rle", out.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}
}
