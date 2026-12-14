//go:build eve_synthetic

package gui

import (
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
	"testing"
	"time"
)

func BenchmarkP3DPublication(b *testing.B) {
	src := house.Fixture()
	root := glass.Model{Page: "house"}
	root.House.Catalog = src.Discover()
	root.House.Favorites = [8]string{"light.desk", "climate.hall", "switch.plug"}
	b.Run("Frame", func(b *testing.B) {
		defer releaseGlass()
		var p glassPage
		now := time.Unix(1000, 0)
		p.upload(root, now, true)
		b.ReportAllocs()
		for b.Loop() {
			p.upload(root, now, true)
		}
	})
	b.Run("HiddenRoute", func(b *testing.B) {
		a := root
		a.Page = "Apps"
		z := a
		src.Change(func(l *house.Lab) { l.Rows[0].Device.Reading = "Observed" })
		z.House.Catalog = src.Discover()
		b.ReportAllocs()
		for b.Loop() {
			if !samePresentation(a, z) {
				b.Fatal("unexpected redraw")
			}
		}
	})
}
