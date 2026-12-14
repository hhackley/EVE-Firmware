package house

import "testing"

func BenchmarkP3DProjection(b *testing.B) {
	b.Run("CatalogChange", func(b *testing.B) {
		src := Fixture()
		defer src.Subscribe(func(*Catalog) {})()
		b.ReportAllocs()
		for b.Loop() {
			src.Change(func(l *Lab) { l.Rows[0].Visible = !l.Rows[0].Visible })
		}
	})
	b.Run("Identical", func(b *testing.B) {
		src := Fixture()
		defer src.Subscribe(func(*Catalog) {})()
		b.ReportAllocs()
		for b.Loop() {
			src.Refresh()
		}
	})
	b.Run("SingleObservation", func(b *testing.B) {
		src := Fixture()
		var c *Catalog
		defer src.Subscribe(func(next *Catalog) { c = next })()
		b.ReportAllocs()
		for b.Loop() {
			d, _ := c.Find("light.desk")
			q := Request{ID: d.ID, Epoch: c.Epoch, Revision: d.Revision, Op: Power, Value: 1 - d.Controls[Power].Current}
			if src.Submit(q) != Accepted {
				b.Fatal("fixture request")
			}
			src.Observe(q)
		}
	})
}
