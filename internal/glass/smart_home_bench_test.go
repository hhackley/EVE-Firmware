package glass

import (
	"github.com/ygelfand/LANovo/internal/house"
	"runtime"
	"testing"
	"time"
)

func BenchmarkP3D(b *testing.B) {
	now := time.Unix(1000, 0)
	src := house.Fixture()
	root := Model{}
	root.House.Catalog = src.Discover()
	root.House.Favorites = [8]string{"light.desk", "climate.hall", "switch.plug"}
	root.Apply("house")
	route := func(actions ...string) Model {
		m := root
		for _, a := range actions {
			m.Apply(a)
		}
		return m
	}
	for _, cfg := range []struct {
		name  string
		model Model
	}{
		{"Overview", root}, {"Room", route("Rooms", "area/studio")},
		{"Light", route("Lighting", "device/light.desk")},
		{"Climate", route("Climate", "device/climate.hall")},
	} {
		for _, p := range []bool{false, true} {
			b.Run(cfg.name+choose(p, "Portrait", "Landscape"), func(b *testing.B) {
				var v View
				m := cfg.model
				m.Portrait = p
				v.Draw(m, now)
				b.ReportAllocs()
				for b.Loop() {
					v.Draw(m, now)
				}
			})
		}
	}
	for _, cfg := range []struct {
		name   string
		model  Model
		action string
	}{
		{"LightInput", route("Lighting", "device/light.desk"), "set/1/65"},
		{"ClimateInput", route("Climate", "device/climate.hall"), "set/4/23"},
	} {
		b.Run(cfg.name, func(b *testing.B) {
			var v View
			v.Draw(cfg.model, now)
			b.ReportAllocs()
			for b.Loop() {
				m := cfg.model
				m.Apply(cfg.action)
				m.Apply("submit")
				v.Draw(m, now)
			}
		})
	}
	b.Run("RoomNavigation", func(b *testing.B) {
		var v View
		v.Draw(root, now)
		b.ReportAllocs()
		for b.Loop() {
			m := root
			m.Apply("Rooms")
			m.Apply("area/studio")
			v.Draw(m, now)
		}
	})
	b.Run("Rotate", func(b *testing.B) {
		var v View
		m := root
		v.Draw(m, now)
		b.ReportAllocs()
		for b.Loop() {
			m.Portrait = !m.Portrait
			v.Draw(m, now)
		}
	})
	b.Run("FreshView", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			Render(root, now)
		}
	})
}

func TestP3DRetained(b *testing.T) {
	var v View
	src := house.Fixture()
	m := Model{Page: "house"}
	stop := src.Subscribe(func(c *house.Catalog) { m.House.Catalog = c })
	defer stop()
	sample := func() uint64 { runtime.GC(); var s runtime.MemStats; runtime.ReadMemStats(&s); return s.HeapAlloc }
	cold := sample()
	var begin, end runtime.MemStats
	runtime.ReadMemStats(&begin)
	start := time.Now()
	v.Draw(m, time.Unix(1000, 0))
	elapsed := time.Since(start)
	runtime.ReadMemStats(&end)
	warm := sample()
	for i := range 12 {
		m.Portrait = i%2 == 0
		v.Draw(m, time.Unix(1000, 0))
	}
	after := sample()
	b.Logf("cold=%s heap baseline=%d initial=%d after rotations=%d mutable=%d cold bytes=%d cold allocs=%d", elapsed, cold, warm, after, cap(v.Pix), end.TotalAlloc-begin.TotalAlloc, end.Mallocs-begin.Mallocs)
	runtime.KeepAlive(&v)
}
