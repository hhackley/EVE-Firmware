//go:build linux && tsv01_pilot && payload && eve_synthetic && !eve_glass_primary

package glass

import (
	"bytes"
	"os"
	"testing"
)

// Regenerate with EVE_BAKE_CREST=1 and -run '^TestPilotCrest$' after
// intentionally changing the static Launcher artwork or field colours.
func TestPilotCrest(t *testing.T) {
	var out bytes.Buffer
	for _, p := range []bool{false, true} {
		for _, id := range []fieldID{dawn, daylight, dusk, night} {
			var cache layerCache
			c := canvas{cache.load(layerKey{field: id, portrait: p})}
			// The lower edge of the portrait header casts a shadow over this crop.
			for _, cx := range []int{c.Rect.Dx() - 66, c.Rect.Dx() - 142, c.Rect.Dx() - 218} {
				c.cardGlass(rect(cx-32, 22, 64, 64), 32)
			}
			x, y, r := choose(p, 557, 640), choose(p, 220, 156), choose(p, 142, 154)
			c.orb(x, y, r)
			for j := y - r; j <= y+r; j++ {
				at := c.PixOffset(x-r, j)
				out.Write(c.Pix[at : at+4*(2*r+1)])
			}
		}
	}
	if os.Getenv("EVE_BAKE_CREST") == "1" {
		if err := os.WriteFile("pilot_crest.rgba", out.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(out.Bytes(), pilotCrests) {
		t.Fatal("pilot crest differs from renderer")
	}
}
