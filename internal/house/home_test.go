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
