package house

import "testing"

func TestLitterProjection(t *testing.T) {
	l := LitterFixture()
	c := l.Discover()
	if count, ok := c.LitterCount(); count != 1 || !ok {
		t.Fatalf("catalog count %d, available %v", count, ok)
	}
	d := c.LitterAt(0)
	if d.Area != "Utility Room" || d.State != "Ready" || d.Drawer.Percent != 38 || d.Level.Percent != 72 || c.LitterAt(1).ID != "" {
		t.Fatalf("unexpected observation: %+v", d)
	}
	var current *Catalog
	calls := 0
	stop := l.Subscribe(func(v *Catalog) { current = v; calls++ })
	defer stop()
	l.Refresh()
	if calls != 1 {
		t.Fatal("identical refresh published")
	}
	if !l.UpdateReading("sensor.drawer", c.Epoch, 1, "Near capacity") || l.UpdateReading("sensor.drawer", c.Epoch, 1, "Full") {
		t.Fatal("fresh and obsolete observation ordering")
	}
	if current.LitterAt(0).Drawer.Status != "Near capacity" || c.LitterAt(0).Drawer.Percent != 38 {
		t.Fatal("snapshot did not remain immutable")
	}
	l.Change(func(l *Lab) { l.Rows[1].Visible = false })
	if current.LitterAt(0).Drawer != (LitterMetric{}) || l.UpdateReading("sensor.drawer", c.Epoch, 2, "Full") {
		t.Fatal("withdrawn metric remained visible or accepted an obsolete update")
	}
	q := Request{ID: d.ID, Epoch: current.Epoch, Revision: 1, Op: Power, Value: 1}
	if l.Authorize(q) || l.Submit(q) != Denied {
		t.Fatal("appliance sensor supplied action authority")
	}
	l.Change(func(l *Lab) { l.Status = "Disconnected" })
	if n, ok := current.LitterCount(); n != 0 || ok || current.LitterAt(0) != (LitterObservation{}) {
		t.Fatal("disconnected projection retained appliance data")
	}
	l.Change(func(l *Lab) { l.Status = "Connected"; l.Rows[0].Visible = false })
	if n, ok := current.LitterCount(); n != 0 || !ok {
		t.Fatal("connected but empty appliance catalog was lost")
	}
	if _, ok := Fixture().Discover().LitterCount(); ok {
		t.Fatal("generic fixture implicitly admitted a litter appliance")
	}
}

func TestLitterStateAndMetricValidation(t *testing.T) {
	for _, test := range []struct {
		input string
		want  LitterMetric
	}{
		{"0%", LitterMetric{Numeric: true}}, {"100%", LitterMetric{Percent: 100, Numeric: true}},
		{"-1%", LitterMetric{}}, {"101%", LitterMetric{}}, {"NaN%", LitterMetric{}},
		{"1e1%", LitterMetric{}}, {"38", LitterMetric{}}, {"Near capacity", LitterMetric{Status: "Near capacity"}},
		{"cat-name 4 kg", LitterMetric{}}, {"Low", LitterMetric{}},
	} {
		l := LitterFixture()
		l.Rows[1].Device.Reading = test.input
		if got := l.Discover().LitterAt(0).Drawer; got != test.want {
			t.Errorf("%q: %+v, want %+v", test.input, got, test.want)
		}
	}
	l := LitterFixture()
	l.Rows[0].Device.Reading = "Cleaning"
	if got := l.Discover().LitterAt(0); got.State != "Cleaning" {
		t.Fatalf("missing cleaning observation: %+v", got)
	}
	l.Rows[0].Device.Reading = "Cat 1 detected"
	if got := l.Discover().LitterAt(0); got.State != "" {
		t.Fatalf("unknown state escaped: %+v", got)
	}
	l.Rows[0].Device.Offline = true
	if got := l.Discover().LitterAt(0); !got.Offline || got.State != "" || got.Drawer.Numeric || got.Level.Numeric {
		t.Fatalf("offline readings escaped: %+v", got)
	}
}
