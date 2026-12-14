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
	// SHA-256 of complete RGBA frames from 96a89c7, with Apps refreshed for P3B Home for P3B.1 and Smart Home for P3D.1.
	want := []string{"ed0999e11fe25ad312c99bb4e8aea273fc48f0d904ecfe0908e95e554e41618f",
		"d4d98c31f758f950a4e9af646653123ab1dffd2a98bcabe75aed88c81592e0f1",
		"f40e99041631c795c3e5c398163ad7a599e01bb8d95c72b667f2d3720bc0baab",
		"bd8d44a43b2bb48833422bc23f0204e5436797615d89bdbb87c2e3427900913b",
		"512e32b1736e3005a646a1558ef4b7b78a88a7b697b0aeabefc987cad3595b4b",
		"e53d6ff0b1b32f2fef86e02a64c141610cfbfe0d06f76b43b317c18220564f1d",
		"7d26cfbbb6facf767737f071f4d6b88c3f57f365fe996f81f9b69d477b22a826",
		"a7ef71bb001cb33f1501f5b3ab57cdb111eca13088795862fb9b25f0e7b39d32",
		"7480056b43c1eb0e09b02c6ba4ef900f4c09607526900f2d1ae1a80a2016ab21",
		"207be234e4b044907356395ba3d67d714fea1a973723eee5afa349d60e713331",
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
