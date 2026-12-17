package glass

import (
	_ "embed"
	"image"
	"math"
	"sync"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Printable ASCII subsets of the same faces as atlas.py (see FONT-LICENSE).
// Rebuild with hb-subset DejaVuSans[-Bold].ttf --unicodes=20-7E -o weather-DejaVuSans[-Bold].ttf
//
//go:embed weather-DejaVuSans.ttf
var weatherRegular []byte

//go:embed weather-DejaVuSans-Bold.ttf
var weatherBold []byte

var weatherFonts = sync.OnceValue(func() [2]*opentype.Font {
	var fonts [2]*opentype.Font
	for i, data := range [][]byte{weatherRegular, weatherBold} {
		f, err := opentype.Parse(data)
		if err != nil {
			panic(err)
		}
		fonts[i] = f
	}
	return fonts
})

type weatherGlyphKey struct {
	char         rune
	size, weight int
}
type weatherGlyph struct {
	bounds image.Rectangle
	mask   *image.Alpha
}

// Only glyph coverage is retained, never readings, labels or tinted pixels.
var weatherGlyphs sync.Map

func nativeWeatherGlyph(k weatherGlyphKey) weatherGlyph {
	if g, ok := weatherGlyphs.Load(k); ok {
		return g.(weatherGlyph)
	}
	face, err := opentype.NewFace(weatherFonts()[k.weight], &opentype.FaceOptions{Size: float64(k.size), DPI: 72})
	if err != nil {
		panic(err)
	}
	defer face.Close()
	bounds, mask, _, _, ok := face.Glyph(fixed.Point26_6{}, k.char)
	if !ok {
		panic("missing embedded weather glyph")
	}
	// Each face is used exactly once, so its mask cannot be overwritten.
	g := weatherGlyph{bounds, mask.(*image.Alpha)}
	weatherGlyphs.Store(k, g)
	return g
}

func (c canvas) weatherText(x, y, size, tone, limit int, bold bool, s string) {
	c.weatherAligned(x, y, size, tone, limit, bold, s, false)
}

// Keep the atlas advances and baseline while sampling each glyph at 1:1.
func (c canvas) weatherAligned(x, y, size, tone, limit int, bold bool, s string, leading bool) {
	if len(s) > 128 {
		c.aligned(x, y, size, tone, limit, bold, s, leading)
		return
	}
	weight := choose(bold, 1, 0)
	advance := func(r rune) int { return int(widths[int(r)-32+weight*96]) }
	width := 0
	for _, r := range s {
		if r < 32 || r > 126 {
			c.aligned(x, y, size, tone, limit, bold, s, leading)
			return
		}
		width += advance(r)
	}
	for size > 16 && width*size/64 > limit {
		size--
	}
	// Leave truncation of long external labels to the existing renderer.
	if width*size/64 > limit {
		c.aligned(x, y, size, tone, limit, bold, s, leading)
		return
	}
	if !leading {
		x -= width * size / 128
	}
	ink := col(tone)
	baseline := y + (23*size+32)/64
	pos := 0
	for _, r := range s {
		if r != ' ' {
			g := nativeWeatherGlyph(weatherGlyphKey{r, size, weight})
			left := x + (pos*size+32)/64 + g.bounds.Min.X
			for j := range g.bounds.Dy() {
				row := g.mask.Pix[j*g.mask.Stride:][:g.bounds.Dx()]
				for i, alpha := range row {
					if alpha != 0 {
						c.blend(left+i, baseline+g.bounds.Min.Y+j, ink, float64(alpha)/255)
					}
				}
			}
		}
		pos += advance(r)
	}
}

// The hero stroke extends beyond the one-pixel margin of the shared ring.
func (c canvas) weatherDegree(x, y, r, weight, tone int) {
	extent := r + weight/2
	for j := -extent; j <= extent; j++ {
		for i := -extent; i <= extent; i++ {
			d := math.Abs(math.Sqrt(float64(i*i+j*j)) - float64(r))
			if a := (float64(weight)+1)/2 - d; a > 0 {
				c.blend(x+i, y+j, col(tone), clip(a))
			}
		}
	}
}
