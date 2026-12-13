package terminal

import "testing"

func TestDisplayIsolation(t *testing.T) {
	a, b := &Client{id: uuid}, &Client{id: "20000000-0000-4000-8000-000000000002"}
	a.set(Connected)
	x, s := a.DisplayInfo()
	y, u := b.DisplayInfo()
	if x == y || len(x) != 8 || s.IsZero() || !u.IsZero() {
		t.Fatal("scope")
	}
	if id, _ := (&Client{id: "bad"}).DisplayInfo(); id != "" {
		t.Fatal("identifier")
	}
}
