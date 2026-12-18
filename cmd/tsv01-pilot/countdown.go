//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

type localCommand struct {
	ctx context.Context
	cmd terminal.VoiceAction
	ack chan bool
}

type countdown struct {
	item glass.Countdown
	end  time.Time
	last time.Time
}

func (n *nativePanel) addTimer(now time.Time, seconds int, label string) bool {
	if len(n.clocks) >= 24 || seconds < 1 || seconds > 86400 {
		return false
	}
	item := glass.Countdown{ID: fmt.Sprint(now.UnixNano()), Name: label, Total: seconds, Seconds: seconds}
	n.clocks = append(n.clocks, countdown{item: item, end: now.Add(time.Duration(seconds) * time.Second)})
	return true
}

func (n *nativePanel) timerAction(m *glass.Model, action string) {
	now := time.Now()
	if action == "Start timer" {
		m.Tools.Pending = false
		if n.addTimer(now, m.Tools.Duration, m.Tools.TimerLabel) {
			m.Apply("Back")
		} else {
			m.Tools.Hint = "Timer unavailable"
		}
		return
	}
	for i := len(n.clocks) - 1; i >= 0; i-- {
		t := &n.clocks[i]
		if action == "Stop timers" {
			if !t.item.Paused && !now.Before(t.end) {
				n.clocks = append(n.clocks[:i], n.clocks[i+1:]...)
			}
			continue
		}
		if t.item.ID != m.Tools.Timer.ID {
			continue
		}
		switch action {
		case "Cancel timer":
			n.clocks = append(n.clocks[:i], n.clocks[i+1:]...)
			m.Apply("Back")
		case "Pause":
			t.item.Paused = true
		case "Resume":
			if t.item.Paused {
				t.item.Paused = false
				t.end = now.Add(time.Duration(t.item.Seconds) * time.Second)
			}
		}
		return
	}
}

func (n *nativePanel) tickClocks(now time.Time, d *glass.Daily, m *glass.Model) {
	select {
	case q := <-n.commands:
		accepted := false
		if q.ctx.Err() == nil && m.Voice && !m.Muted {
			if q.cmd.Timer > 0 {
				accepted = n.addTimer(now, q.cmd.Timer, "Kitchen timer")
			} else if n.home.video != nil && (m.Page == "" || m.Page == "Conversation") {
				for i, c := range n.home.video.rows {
					if c.ID == q.cmd.Camera && !c.Offline {
						m.Cancel()
						m.Apply("Apps")
						m.Apply("cameras")
						m.Apply(fmt.Sprintf("camera/%d", i+1))
						m.Apply("watch")
						accepted = m.Viewer.State == "Opening"
						break
					}
				}
			}
		}
		q.ack <- accepted
	default:
	}
	d.Connected = true
	for i := range n.clocks {
		t := &n.clocks[i]
		if !t.item.Paused {
			t.item.Seconds = max(0, int((t.end.Sub(now)+time.Second-1)/time.Second))
		}
		if t.item.Seconds == 0 {
			if !d.TimerRinging {
				d.TimerRinging, d.TimerName, d.TimerKey = true, t.item.Name, t.item.ID
				n.chat.stop()
				n.hotword.stop()
				n.asleep.Store(false)
				if now.Sub(t.last) > 3*time.Second && now.Sub(t.end) < time.Minute {
					t.last = now
					n.tone()
				}
			}
			continue
		}
		d.Times[d.Count] = t.item
		d.Count++
		if t.item.ID == m.Tools.Timer.ID {
			m.Tools.Timer = t.item
		}
	}
}
