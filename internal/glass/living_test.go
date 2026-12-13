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
