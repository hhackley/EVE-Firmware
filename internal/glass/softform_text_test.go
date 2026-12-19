//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"strings"
	"testing"
)

func TestSoftformTextBounds(t *testing.T) {
	defer lockPainter()()
	for _, width := range []int{146, 220, 390, 680} {
		for _, content := range []string{
			"Northwest entrance and conservatory ceiling fixtures",
			"Notice\nThe playback destination is temporarily unavailable while the connection is being restored.",
			strings.Repeat("LongUnbrokenProviderName界", 8),
			"−104.5° · 2300000 / ~9000000 frames · 1500000 ms",
		} {
			r := rect(32, 15, width, 68)
			v := View{canvas: canvas{image.NewRGBA(rect(0, 0, 760, 110))}}
			softParagraph(&v, r, 27, softInk, false, content)
			label(&v, r.Min.X+width/2, 95, 25, width, true, true, softInk, content)
			drawn := false
			for y := range 110 {
				for x := range 760 {
					if v.RGBAAt(x, y).A == 0 {
						continue
					}
					drawn = true
					pt := image.Pt(x, y)
					if !pt.In(r) && !pt.In(rect(r.Min.X, 83, width, 27)) {
						t.Fatalf("glyph at %v outside width %d", pt, width)
					}
				}
			}
			if !drawn {
				t.Fatalf("width %d rendered no text", width)
			}
		}
	}
}
