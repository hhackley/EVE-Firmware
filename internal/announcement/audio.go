package announcement

import (
	"slices"
	"time"
)

// Audio must atomically inhibit capture and reject calls, broadcasts, timers,
// alarms, assistant activity, untrusted routes and unknown privacy state.
// A lease owns only its own duck or pause. Release must not undo user changes.
type Audio interface{ Acquire() Lease }
type Lease interface {
	Request(Request) bool
	Poll() string
	Release()
}
type Request struct {
	Text       string
	Volume     int
	Tone, Test bool
}

func (e *Engine) status(id, state string) {
	for i, r := range e.History {
		if r.ID == id {
			e.History[i].State = state
			if state == "Superseded" || state == "Expired" {
				e.History[i].Resolved = true
			}
			return
		}
	}
}
func (e *Engine) finish(state string) {
	if e.lease != nil {
		e.lease.Release()
		e.lease = nil
		e.status(e.playing.ID, state)
		e.Active = ""
		e.playing = Event{}
	}
}
func (e *Engine) remove(id, state string) {
	if e.playing.ID == id {
		e.finish(state)
	}
	e.queue = slices.DeleteFunc(e.queue, func(a Event) bool { return a.ID == id })
	e.status(id, state)
}
func (e *Engine) clear(state string) {
	e.finish(state)
	for _, a := range e.queue {
		e.status(a.ID, state)
	}
	e.queue = nil
}
func (e *Engine) Configure(p Policy, room string) {
	e.clear("Settings changed")
	e.Policy = p
	e.room = room
}
func (e *Engine) Step(now time.Time, audio Audio) {
	e.Tick(now)
	if e.lease != nil {
		switch e.lease.Poll() {
		case "playing":
			e.Active = e.playing.Name
			e.status(e.playing.ID, "Speaking")
			return
		case "pending":
			return
		case "complete":
			e.finish("Completed")
		case "tone":
			e.finish("Tone only")
		default:
			e.finish("Stopped or failed")
		}
	}
	for len(e.queue) > 0 {
		k := 0
		for i, a := range e.queue {
			if a.priority() > e.queue[k].priority() {
				k = i
			}
		}
		a := e.queue[k]
		e.queue = slices.Delete(e.queue, k, k+1)
		if now.Before(a.Sent) || now.Sub(a.Sent) >= Fresh || !e.Policy.allows(e.room, now.Hour(), a.priority(), a.Kind) {
			e.status(a.ID, "Visual only")
			continue
		}
		if audio != nil {
			e.lease = audio.Acquire()
		}
		if e.lease == nil {
			e.status(a.ID, "Audio unavailable")
			continue
		}
		e.playing = a
		if e.lease.Request(Request{Text: a.text(), Volume: e.Policy.Volume, Tone: e.Policy.Tone && a.priority() == 4 && a.Kind != "Cancel" && a.Kind != "Expired"}) {
			e.status(a.ID, "Requested")
			return
		}
		e.finish("Audio unavailable")
	}
}

// Tests never enter the signed feed, urgency queue or emergency override.
func (e *Engine) Test(audio Audio, now time.Time) {
	if e.lease != nil || len(e.queue) > 0 {
		return
	}
	a := Event{ID: "local-test", Name: "Test announcement"}
	e.record(a, "Visual test")
	e.History[0].Body = "This is an EVE test announcement."
	if audio == nil || !e.Policy.allows(e.room, now.Hour(), 3, "Test") {
		e.History[0].State = "Visual test only"
		return
	}
	e.lease = audio.Acquire()
	if e.lease == nil {
		return
	}
	e.playing = a
	if !e.lease.Request(Request{Text: e.History[0].Body, Test: true, Volume: e.Policy.Volume}) {
		e.finish("Audio unavailable")
	} else {
		e.status(a.ID, "Requested")
	}
}
