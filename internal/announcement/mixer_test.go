package announcement

import "testing"

type fakeFence struct {
	voice, accept string
	closed        bool
}

func (f *fakeFence) Valid() bool                    { return !f.closed }
func (f *fakeFence) Start(v string, r Request) bool { f.voice = v; return v == f.accept }
func (f *fakeFence) State() string                  { return "playing" }
func (f *fakeFence) StopAndDrain()                  { f.closed = true }
func (f *fakeFence) Unlock()                        {}
func TestMixer(t *testing.T) {
	var busy Busy
	level, duck := 50, false
	var f *fakeFence
	m := Mixer{Busy: func() Busy { return busy }, Reserve: func() Fence { return f }, Attenuate: func() func() { duck = true; return func() { duck = false } }}
	for _, b := range []Busy{{Call: true}, {Broadcast: true}, {Assistant: true}, {Capture: true}, {Alarm: true}, {Timer: true}, {External: true}, {Unknown: true}} {
		busy = b
		if m.Acquire() != nil {
			t.Fatal(b)
		}
	}
	busy = Busy{}
	for _, voice := range []string{"configured", "local", "tone", ""} {
		f = &fakeFence{accept: voice}
		l := m.Acquire()
		if !duck || l.Request(Request{Tone: true}) != (voice != "") || voice != "" && f.voice != voice {
			t.Fatal("fallback", voice)
		}
		level = 67
		busy.Call = true
		if l.Poll() != "cancelled" {
			t.Fatal("call")
		}
		l.Release()
		busy.Call = false
		if duck || level != 67 || !f.closed {
			t.Fatal("restore")
		}
	}
	m.Attenuate = nil
	paused := false
	m.Pause = func() func() { paused = true; return func() { paused = false } }
	f = &fakeFence{}
	l := m.Acquire()
	if !paused {
		t.Fatal("pause")
	}
	l.Release()
	if paused {
		t.Fatal("resume")
	}
}
