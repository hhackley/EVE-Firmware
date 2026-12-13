package glass

import (
	"bytes"
	"image"
	"testing"
	"time"
	"unsafe"

	"github.com/ygelfand/LANovo/internal/house"
)

// Run alone with -benchtime=1x in a fresh test process.
func BenchmarkFirstWallpaper(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		layers.Lock()
		layers.load(layerKey{})
		layers.Unlock()
	}
}

// Test-only control for the landscape geometry cached by the grid cache.
func composeBoard(c canvas, n int) {
	c.background(plain, 0)
	dx := (W - 54) / 3
	for i := range n {
		c.panel(34+i%3*dx, 154+i/3*161, dx-16, 145, 34)
	}
}
func TestBaselineGeometry(t *testing.T) {
	c := canvas{image.NewRGBA(image.Rect(0, 0, W, H))}
	composeBoard(c, 9)
	other := canvas{image.NewRGBA(c.Rect)}
	other.background(grid, 9)
	if !bytes.Equal(c.Pix, other.Pix) {
		t.Fatal("update the benchmark to match the grid cache")
	}
	t.Logf("catalog=%d device=%d model=%d", unsafe.Sizeof(house.Catalog{}), unsafe.Sizeof(house.Device{}), unsafe.Sizeof(Model{}))
}
func BenchmarkBaseline(b *testing.B) {
	now := time.Unix(1000, 0)
	c := canvas{image.NewRGBA(image.Rect(0, 0, W, H))}
	run := func(name string, f func()) {
		b.Run(name, func(b *testing.B) {
			f()
			b.ReportAllocs()
			for b.Loop() {
				f()
			}
		})
	}
	run("WallpaperCopy", func() { c.background(plain, 0) })
	run("NineCached", func() { c.background(grid, 9) })
	run("NineUncached", func() { composeBoard(c, 9) })
	run("SevenUncached", func() { composeBoard(c, 7) })
	run("GlyphLine", func() { c.text(400, 300, 23, ink, 340, true, "Device information") })
	run("TightLine", func() { c.text(400, 300, 23, ink, 140, true, "Device information") })
	var v View
	m := adminModel()
	for _, app := range []string{"admin", "diagnostics", "house"} {
		m.Apply("Apps")
		m.House.Catalog = house.Fixture().Discover()
		m.Apply(app)
		for _, portrait := range []bool{false, true} {
			m.Portrait = portrait
			run(app+choose(portrait, "Portrait", "Landscape"), func() { v.Draw(m, now) })
		}
	}
	run("Rotate", func() { m.Portrait = !m.Portrait; v.Draw(m, now) })
	m = adminModel()
	run("FreshSurface", func() { Render(m, now) })
	m.Apply("Home")
	run("IdleForcedDraw", func() { v.Draw(m, now) })
	video := house.VideoFixture()
	token := video.Open(1)
	defer video.Close(token)
	run("PatternOnly", func() { video.Poll(token) })
	run("ScaleOnly", func() { video.Present(token, c.RGBA, c.Rect) })
}
