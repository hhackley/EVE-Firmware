package glass

import (
	"bytes"
	"testing"
	"time"
)

func BenchmarkLiving(b *testing.B) {
	m := sample()
	m.FPS = 15
	for _, p := range []bool{false, true} {
		m.Portrait = p
		for _, phase := range []string{"Idle", "Listening", "Thinking", "Speaking", "Transition"} {
			b.Run(phase+choose(p, "Portrait", "Landscape"), func(b *testing.B) {
				m.Phase = choose(phase == "Idle", "", phase)
				v := Render(m, instant)
				i := 0
				for b.Loop() {
					if phase == "Transition" {
						m.Phase = choose(i%2 == 0, "Thinking", "Speaking")
					}
					v.Draw(m, instant.Add(time.Duration(i%800)*time.Second/15))
					i++
				}
			})
		}
	}
}

func TestLiving(t *testing.T) {
	var o orbMotion
	o.amplitude(instant, 16)
	if o.amplitude(instant, 39) != 16 || o.amplitude(instant.Add(210*time.Millisecond), 39) != 27.5 || o.amplitude(instant.Add(time.Second), 39) != 39 {
		t.Fatal("ease")
	}
	m := sample()
	var v View
	for _, fps := range []int{4, 15, 30} {
		m.FPS = fps
		m.Portrait = !m.Portrait
		for _, phase := range []string{"Listening", "Speaking", "Thinking", "Replying", "", "Follow-up listening"} {
			m.Phase = phase
			v.Draw(m, instant)
			before := bytes.Clone(v.Pix)
			v.DrawLevel(m, instant, 1)
			if !v.OrbOnly() || bytes.Equal(before, v.Pix) == (phase == "Listening" || phase == "Speaking") {
				t.Fatal(fps, phase)
			}
		}
	}
	m.Reduced = true
	m.Phase = "Listening"
	if !bytes.Equal(bytes.Clone(v.Draw(m, instant).Pix), v.DrawLevel(m, instant.Add(time.Second), 1).Pix) {
		t.Fatal("reduced")
	}
}

func TestLivingFloat(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := sample()
		m.Portrait = portrait
		start := time.Unix(0, 0)
		v := Render(m, start)
		x, y := orbCenter(portrait)
		edge := func() int {
			rim := y - 175
			for j := rim + 1; j < y-140; j++ {
				if v.RGBAAt(x, j).G > v.RGBAAt(x, rim).G {
					rim = j
				}
			}
			return rim
		}
		lo, hi := edge(), edge()
		for i := 1; i <= 24; i++ {
			v.Draw(m, start.Add(time.Duration(i)*250*time.Millisecond))
			lo, hi = min(lo, edge()), max(hi, edge())
		}
		if hi-lo < 3 || hi-lo > 10 {
			t.Fatalf("rim travel %d", hi-lo)
		}
		for _, state := range []string{"", "Listening", "Thinking", "Speaking"} {
			m.Phase = state
			v.Draw(m, start)
			at := start.Add(1500 * time.Millisecond)
			v.Draw(m, at)
			if !v.OrbOnly() || !bytes.Equal(v.Pix, Render(m, at).Pix) {
				t.Fatal("partial redraw", portrait, state)
			}
			m.Reduced = true
			before := bytes.Clone(v.Draw(m, start).Pix)
			if !bytes.Equal(before, v.DrawLevel(m, at, 1).Pix) {
				t.Fatal("reduced", portrait, state)
			}
			m.Reduced = false
		}
	}
}

func TestLivingFill(t *testing.T) {
	m := sample()
	at := time.Unix(0, 0)
	x, y := orbCenter(false)
	// Sample beyond the ribbons at two zero crossings of lift and breath.
	v := Render(m, at)
	idle := v.RGBAAt(x-116, y)
	if v.Draw(m, at.Add(time.Minute)).RGBAAt(x-116, y) == idle {
		t.Fatal("idle fill did not drift")
	}
	for _, state := range []string{"Listening", "Speaking"} {
		m.Phase = state
		v.Draw(m, at)
		quiet := v.RGBAAt(x-116, y)
		if v.DrawLevel(m, at, 1).RGBAAt(x-116, y) == quiet {
			t.Fatal(state, "fill ignored level")
		}
		if v.DrawLevel(m, at, 0).RGBAAt(x-116, y) != quiet {
			t.Fatal(state, "fill retained level")
		}
	}
}

func TestLivingShellBounds(t *testing.T) {
	for _, p := range []bool{false, true} {
		m := sample()
		m.Portrait = p
		m.Phase = "Speaking"
		r := AnimationBounds(p)
		x, y := orbCenter(p)
		at := time.Unix(0, 0)
		v := Render(m, at)
		before := bytes.Clone(v.Pix)
		for i := 1; i <= 12; i++ {
			v.DrawLevel(m, at.Add(time.Duration(i)*time.Second), 1)
			if !v.OrbOnly() {
				t.Fatal("expected partial redraw")
			}
			for j := 0; j < v.Rect.Dy(); j++ {
				start, end := j*v.Stride, (j+1)*v.Stride
				left, right := end, end
				if j >= r.Min.Y && j < r.Max.Y {
					left, right = v.PixOffset(r.Min.X, j), v.PixOffset(r.Max.X, j)
				}
				if !bytes.Equal(before[start:left], v.Pix[start:left]) || !bytes.Equal(before[right:end], v.Pix[right:end]) {
					t.Fatal("redraw escaped orb bounds", p, i, j)
				}
			}
		}
		// A vertical strip above the fill and ribbons crosses all three rims.
		changed := 0
		for j := y - 170; j < y-90; j++ {
			at := v.PixOffset(x, j)
			if abs(int(before[at+1])-int(v.Pix[at+1])) > 12 {
				changed++
			}
		}
		if changed < 6 {
			t.Fatal("stationary glass", p, changed)
		}
	}
}
