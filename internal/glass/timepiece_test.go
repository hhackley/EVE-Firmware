package glass

import (
	"fmt"
	"testing"
	"time"
)

func BenchmarkTimepiece(b *testing.B) {
	for _, p := range []bool{false, true} {
		for _, s := range []string{"clock", "alarms", "edit", "timers", "active", "multi", "ring"} {
			b.Run(fmt.Sprintf("%s/%t", s, p), func(b *testing.B) {
				d := Daily{ClockValid: true, Connected: true, AlarmCount: 1}
				d.Alarms[0] = Wake{ID: "a", Hour: 7, Enabled: true, Snooze: 9}
				m := Model{Day: &d, Page: s, Portrait: p}
				switch s {
				case "edit":
					m.Page = "alarms"
					m.Apply("alarm/0")
				case "active", "multi":
					m.Page = "timers"
					d.Count = 3
					for i := range 3 {
						d.Times[i] = Countdown{ID: fmt.Sprint(i), Total: 600, Seconds: 300}
					}
					if s == "active" {
						d.Count = 1
						m.Apply("timer/0")
					}
				case "ring":
					m.Page = "clock"
					d.AlarmRinging = true
					d.Ring = d.Alarms[0]
				}
				var v View
				v.Draw(m, instant)
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					d.Times[0].Seconds = 300 - i%300
					v.Draw(m, instant.Add(time.Duration(i)*time.Second))
				}
			})
		}
	}
}

func TestTimepiece(t *testing.T) {
	for _, portrait := range []bool{true, false} {
		d := Daily{ClockValid: true, Connected: true, Count: 2}
		d.Times[0] = Countdown{ID: "x", Seconds: 5, Total: 10}
		d.Times[1] = Countdown{ID: "y", Seconds: 0, Total: 10}
		m := Model{Page: "clock", Day: &d, Portrait: portrait, Reduced: true}
		var v View
		tap := func(a string) {
			t.Helper()
			if !findTap(v.Draw(m, instant), a) {
				t.Fatal(a)
			}
			m.Apply(a)
		}
		tap("show/alarms")
		tap("show/clock")
		tap("timer/1")
		if m.Tools.Timer.ID != "y" || m.alerting() || d.Times[1].status(true) != "Waiting" {
			t.Fatal("zero is not completion")
		}
		m.WaitTimer("Pause", instant)
		m.ObserveDay(&d, instant.Add(12*time.Second))
		if m.Tools.WaitID != "" || m.Tools.Hint == "" {
			t.Fatal("timeout")
		}
		m.WaitTimer("Pause", instant)
		d.Times[1].Paused = true
		m.ObserveDay(&d, instant.Add(time.Second))
		if m.Tools.WaitID != "" {
			t.Fatal("confirmation")
		}
		tap("Cancel timer")
		if findTap(v.Draw(m, instant), "Resume") {
			t.Fatal("modal leak")
		}
		tap("Back")
		tap("Back")
		if m.Page != "clock" {
			t.Fatal("summary return")
		}
		tap("show/timers")
		tap("New timer")
		tap("Timer label")
		if m.Tools.TimerLabel != "Workout" {
			t.Fatal("label")
		}
		for _, s := range []int{0, 86400, -1} {
			m.Tools.Duration = s
			if m.Apply("Start timer") != "" {
				t.Fatal(s)
			}
		}
		id := m.Tools.TimerDraft
		tap("Back")
		tap("New timer")
		if m.CreatingTimer(id) {
			t.Fatal("stale result")
		}
	}
}
func TestTimepieceProgress(t *testing.T) {
	d := Daily{Count: 1, Connected: true}
	d.Times[0] = Countdown{ID: "x", Seconds: 10, Total: 10}
	m := Model{Page: "timers", Day: &d}
	m.Apply("timer/0")
	var v View
	v.Draw(m, instant)
	full := v.RGBAAt(450, 363)
	d.Times[0].Seconds = 4
	v.Draw(m, instant.Add(6*time.Second))
	if full == v.RGBAAt(450, 363) {
		t.Fatal("elapsed arc unchanged")
	}
}

func BenchmarkClockMount(b *testing.B) {
	var v View
	m := Model{Page: "clock", Day: &Daily{ClockValid: true}}
	for i := 0; i < b.N; i++ {
		m.Portrait = i%2 != 0
		v.Draw(m, instant)
	}
}
