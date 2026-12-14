package house

import "testing"

func BenchmarkRefresh(b *testing.B) {
	l := Fixture()
	defer l.Subscribe(func(*Catalog) {})()
	for b.Loop() {
		l.Refresh()
	}
}
func TestRefresh(t *testing.T) {
	l := Fixture()
	var calls int
	var current *Catalog
	cancel := l.Subscribe(func(c *Catalog) { calls++; current = c })
	old := current
	l.Refresh()
	if calls != 1 {
		t.Fatal("duplicate")
	}
	l.Change(func(l *Lab) { l.Rows[0].Visible = false })
	if calls != 2 || old.Count <= current.Count {
		t.Fatal("revocation or ownership")
	}
	cancel()
	l.Refresh()
	if calls != 2 {
		t.Fatal("late callback")
	}
}

func TestPatternClear(t *testing.T) {
	p := VideoFixture()
	for _, stop := range []string{"close", "revoke"} {
		token := p.Open(1)
		if p.Poll(token) != "Viewing" {
			t.Fatal("open")
		}
		pixels := p.frame.Pix
		if stop == "close" {
			p.Close(token)
		} else {
			p.Revoke(1)
		}
		if p.frame != nil {
			t.Fatal("retained video")
		}
		for _, v := range pixels {
			if v != 0 {
				t.Fatal("stale video", stop)
			}
		}
	}
}

func TestObservationProjection(t *testing.T) {
	l := Fixture()
	var current *Catalog
	calls := 0
	stop := l.Subscribe(func(c *Catalog) { current = c; calls++ })
	old := current
	if l.UpdateReading("binary_sensor.private", old.Epoch, 1, "hidden") ||
		l.UpdateReading("sensor.air", old.Epoch, 1, "32 AQI") ||
		l.UpdateReading("sensor.air", old.Epoch, 0, "stale") ||
		l.UpdateReading("sensor.air", old.Epoch-1, 1, "old scope") {
		t.Fatal("irrelevant observation admitted")
	}
	if calls != 1 || !l.UpdateReading("sensor.air", old.Epoch, 1, "33 AQI") || calls != 2 {
		t.Fatal("state-only update missing")
	}
	if old.Devices[4].Reading != "32 AQI" || current.Devices[4].Reading != "33 AQI" || current.Devices[4].Revision != 2 {
		t.Fatal("published catalog mutated or replacement missing")
	}
	l.Refresh()
	if calls != 2 {
		t.Fatal("unchanged refresh republished")
	}
	stop()
	l.UpdateReading("sensor.air", old.Epoch, 2, "34 AQI")
	if calls != 2 {
		t.Fatal("stopped subscription delivered")
	}
}

func TestObserveIgnoresHiddenDuplicate(t *testing.T) {
	l := Fixture()
	hidden := l.Rows[0]
	hidden.Visible = false
	l.Rows = append([]Entry{hidden}, l.Rows...)
	var c *Catalog
	defer l.Subscribe(func(next *Catalog) { c = next })()
	q := Request{ID: "light.desk", Epoch: c.Epoch, Revision: 1, Op: Power, Value: 0}
	if l.Submit(q) != Accepted {
		t.Fatal("request rejected")
	}
	l.Observe(q)
	if l.Rows[0].Device.Revision != 1 {
		t.Fatal("hidden duplicate mutated")
	}
	d, _ := c.Find(q.ID)
	if d.Revision != 2 || d.Reading != "Off" || d.Controls[Power].Current != 0 {
		t.Fatal("action observation missing")
	}
}
