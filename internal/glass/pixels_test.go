package glass

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/house"
)

func TestPixels(t *testing.T) {
	// Landscape then portrait for each route below.
	want := []string{"68249e111a5ad37f26d7d57a25cab562620bf630806c9fd611f6f4c2b0fbf16f",
		"032bf3df868bdc74b5bb5901f8a6175ce9862b902e339aaa9c3da9600e1434c7",
		"d7255c970391e03d16b63e6c7e912e9dc3b2b788a455d06977a07a5a22326784",
		"8a962f3b3d18dab5f6130cd18b95b3cb409987b6a984068952ab114a7d36be3d",
		"512e32b1736e3005a646a1558ef4b7b78a88a7b697b0aeabefc987cad3595b4b",
		"e53d6ff0b1b32f2fef86e02a64c141610cfbfe0d06f76b43b317c18220564f1d",
		"ced6dba3f8c0cbdb9ca72e35e2d0dda5bd871d843e0e47eb398712f9f9e4e894",
		"9280bfff0565a9c1347f3693dbd4349373821361d095d708a3697b3b33d4e780",
		"df2a756bd88cb80cd2df8111b7ce239e449aabb1f2156f0580d11a2bae3fc8c6",
		"daa964ef51590407446a113f47c35bd0f52284ddecbf5e6c03dc5df69b687da4",
	}
	m := adminModel()
	var v View
	for _, app := range []string{"admin", "diagnostics", "house", "Home", "Apps"} {
		m.Apply("Apps")
		m.House.Catalog = house.Fixture().Discover()
		m.Apply(app)
		for _, p := range []bool{false, true} {
			m.Portrait = p
			for range 2 {
				got := fmt.Sprintf("%x", sha256.Sum256(v.Draw(m, time.Unix(1000, 0).In(time.FixedZone("CST", -6*3600))).Pix))
				if got != want[0] {
					t.Errorf("%s portrait=%v got %s", app, p, got)
				}
			}
			want = want[1:]
		}
	}
}

func TestLayerEviction(t *testing.T) {
	var l layerCache
	k := layerKey{layout: grid, cards: 7}
	a := l.load(k)
	b := l.base
	t.Logf("retained static pixel capacity %d", cap(a.Pix)+cap(b.Pix))
	if cap(a.Pix)+cap(b.Pix) > 8192000 {
		t.Fatal("static cap")
	}
	for _, field := range []*uint64{&k.theme, &k.material, &k.source, &k.audience} {
		a.Pix[0] = 0
		*field++
		if l.load(k).Pix[0] == 0 || l.key != k {
			t.Fatal("stale composition", k)
		}
	}
	for _, portrait := range []bool{true, false} {
		k.portrait = portrait
		for n := 0; n <= 9; n++ {
			k.cards = n
			got := l.load(k)
			if got != a && got != b {
				t.Fatal("extra buffer")
			}
			c := canvas{image.NewRGBA(got.Rect)}
			copy(c.Pix, l.base.Pix)
			cols, dy := 3, 161
			if portrait {
				cols, dy = 2, 192
			}
			dx := (got.Rect.Dx() - 54) / cols
			for i := range n {
				c.panel(34+i%cols*dx, 154+i/cols*dy, dx-16, dy-16, 34)
			}
			if !bytes.Equal(c.Pix, got.Pix) {
				t.Fatal(k)
			}
		}
	}
}
func TestConcurrentLayers(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(fmt.Sprint(portrait), func(t *testing.T) {
			t.Parallel()
			m := adminModel()
			m.Portrait = portrait
			var v View
			first := sha256.Sum256(v.Draw(m, time.Time{}).Pix)
			for range 3 {
				if sha256.Sum256(v.Draw(m, time.Time{}).Pix) != first {
					t.Fatal("mixed frame")
				}
			}
		})
	}
}

// Run alone in a fresh process. Keep only the last view live across GC.
func TestRetainedLayers(t *testing.T) {
	var v View
	m := adminModel()
	sample := func() uint64 {
		runtime.GC()
		var s runtime.MemStats
		runtime.ReadMemStats(&s)
		return s.HeapAlloc
	}
	before := sample()
	draw := func() {
		for i := range 6 {
			m.Portrait = i%2 == 1
			v.Draw(m, time.Time{})
		}
	}
	draw()
	warm := sample()
	draw()
	after := sample()
	t.Logf("heap before=%d warm=%d after=%d atlas=%d mutable=%d", before, warm, after, cap(font().Pix), cap(v.Pix))
	m.Portrait = false
	m.House.Catalog = house.Fixture().Discover()
	for _, route := range []string{"Home", "Apps", "house"} {
		m.Apply(route)
		v.Draw(m, time.Time{})
	}
	t.Logf("mixed heap=%d", sample())
	runtime.KeepAlive(&v)
}
