package glass

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

func BenchmarkCenter(b *testing.B) {
	for _, p := range []bool{false, true} {
		for _, scene := range []string{"empty", "groups", "detail", "update", "rotate", "restricted"} {
			b.Run(fmt.Sprintf("%s/%t", scene, p), func(b *testing.B) {
				m := Model{Page: "Notifications", Portrait: p, Day: &Daily{ClockValid: true, Connected: true}}
				if scene != "empty" && scene != "restricted" {
					for i := 0; i < 4; i++ {
						m.syncEvent(instant.Add(time.Duration(i-3)*12*time.Hour), "Weather", fmt.Sprint(i), "Wind advisory", strings.Repeat("Strong winds expected through this evening. ", 6), urgent)
					}
					if scene == "detail" {
						m.Apply("View/4.1")
					}
				}
				var v View
				v.Draw(m, instant)
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if scene == "rotate" {
						m.Portrait = !m.Portrait
					}
					if scene == "update" {
						m.Tools.Inbox.items[0].viewed = i%2 == 0
					}
					v.Draw(m, instant)
				}
			})
		}
	}
}

func TestCenterLifecycle(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		now := time.Date(2026, 12, 9, 18, 20, 0, 0, time.UTC)
		d := Daily{ClockValid: true, Connected: true}
		m := Model{Page: "clock", Reduced: true, Portrait: portrait}
		m.ObserveDay(&d, now)
		var v View
		tap := func(a string) {
			t.Helper()
			if !findTap(v.Draw(m, now), a) {
				t.Fatal("missing", a)
			}
			m.Apply(a)
		}
		tap("Notifications")
		if m.notices().count != 0 || m.FrameActive() {
			t.Fatal("empty")
		}
		empty := bytes.Clone(v.Draw(m, now).Pix)
		private := d
		private.MessageID = "private"
		private.MessageTitle = "HIDDEN"
		private.MessageUrgent = true
		m.ObserveDay(&private, now)
		m.Apply("View/1.1")
		if *m.Day != d || m.Nav.Depth != 0 || !bytes.Equal(empty, v.Draw(m, now).Pix) {
			t.Fatal("private metadata")
		}
		for i := range 6 {
			d.Weather = Conditions{WarningID: fmt.Sprint(i), Warning: "Same", Headline: strings.Repeat("long", 500)}
			m.ObserveDay(&d, now.Add(time.Duration(i-5)*time.Hour*12))
		}
		q := &m.Tools.Inbox
		before := *q
		m.ObserveDay(&d, now)
		if *q != before || q.count != 6 || len(q.items[0].body) > 1024 || m.notices().newCount != 1 {
			t.Fatal("identity")
		}
		if label, _ := q.items[2].stamp(now, &d); label != "Earlier" {
			t.Fatal(label)
		}
		m.Apply("View/1.1")
		if m.Nav.Depth != 0 {
			t.Fatal("off page")
		}
		tap("More")
		tap("View/1.1")
		m.Apply("Ack/6.1")
		if q.items[0].acknowledged {
			t.Fatal("modal")
		}
		tap("Back")
		if m.Nav.Offset != 4 {
			t.Fatal("lost page")
		}
		tap("Earlier")
		tap("Unread")
		tap("View/6.1")
		if m.notices().newCount != 0 || q.items[0].acknowledged {
			t.Fatal("view")
		}
		tap("Ack/6.1")
		m.Apply("Ack/6.1")
		if !q.items[0].pending() || m.notices().pending != 1 || findTap(v.Draw(m, now), "Ack/6.1") {
			t.Fatal("ack")
		}
		tap("Dismiss/6.1")
		if q.items[0].resolved || !q.items[0].dismissed || m.Day.Weather.WarningID != "5" {
			t.Fatal("dismiss")
		}
		tap("Back")
		tap("Acknowledged")
		tap("View/6.1")
		tap("Back")
		tap("Back")
		if m.Page != "clock" {
			t.Fatal("lost return")
		}
	}
}

func TestCenterWithdrawal(t *testing.T) {
	m := Model{Page: "Notifications", Day: &Daily{ClockValid: true}}
	var b Bulletin
	b.Health = "Current"
	b.History[0].ID = "a"
	b.History[0].Priority = 2
	m.ObserveBulletins(b, instant)
	m.Apply("View/1.1")
	if !m.Tools.Inbox.items[0].important {
		t.Fatal("priority")
	}
	m.ObserveBulletins(Bulletin{}, instant)
	m.Apply("Ack/1.1")
	if m.Tools.Inbox != (Demo{}) || findTap(Render(m, instant), "Dismiss/1.1") {
		t.Fatal("withdrawn")
	}
	m.ObserveBulletins(b, instant)
	m.Apply("Ack/1.1")
	if m.Tools.Inbox.items[0].acknowledged || m.Tools.Inbox.items[0].key == 1 {
		t.Fatal("stale")
	}
	m.ObserveDay(nil, instant)
	if m.Tools.Inbox != (Demo{}) || m.Tools.SelectedNotice != "" {
		t.Fatal("unmounted")
	}
	d := Daily{TimerRinging: true, TimerName: "PRIVATE", TimerKey: "t"}
	m.ObserveDay(&d, instant)
	d.TimerRinging = false
	d.ClockValid = true
	m.ObserveDay(&d, instant)
	n := m.Tools.Inbox.items[0]
	if _, stamp := n.stamp(instant, &d); stamp != "" || strings.Contains(n.body, "PRIVATE") {
		t.Fatal("name or unknown time")
	}
}

func TestCenterRetained(t *testing.T) {
	var v View
	m := Model{Page: "Notifications", Day: &Daily{ClockValid: true}}
	for i := range 24 {
		m.syncEvent(instant, "Weather", fmt.Sprint(i), "Example", strings.Repeat("a", 1024), urgent)
	}
	sample := func() uint64 { runtime.GC(); var s runtime.MemStats; runtime.ReadMemStats(&s); return s.HeapAlloc }
	draw := func() {
		for range 6 {
			m.Portrait = !m.Portrait
			v.Draw(m, instant)
		}
	}
	before := sample()
	draw()
	warm := sample()
	draw()
	after := sample()
	t.Logf("before %d warm %d after %d", before, warm, after)
	runtime.KeepAlive(&v)
}
