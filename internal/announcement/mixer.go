package announcement

// Fence is an exclusive local-output reservation. The provider must revoke
// synchronously before any capture or external routing change. Start methods
// enqueue only, returning false strictly before any playback can happen.
type Fence interface {
	Valid() bool
	Start(voice string, r Request) bool
	State() string
	StopAndDrain()
	Unlock()
}
type Busy struct{ Call, Broadcast, Capture, Assistant, Timer, Alarm, External, Unknown bool }
type Mixer struct {
	Reserve func() Fence
	Busy    func() Busy
	// Attenuate returns an owner-scoped release. If absent, Pause must
	// resume only if playback generation and user intent are unchanged.
	Attenuate, Pause func() func()
}
type reservation struct {
	*Mixer
	f        Fence
	restore  func()
	released bool
}

func (m Mixer) Acquire() Lease {
	if m.Reserve == nil || m.Busy == nil || m.Busy() != (Busy{}) {
		return nil
	}
	f := m.Reserve()
	if f == nil {
		return nil
	}
	l := &reservation{Mixer: &m, f: f}
	if !l.safe() {
		l.Release()
		return nil
	}
	if m.Attenuate != nil {
		l.restore = m.Attenuate()
	}
	if l.restore == nil && m.Pause != nil {
		l.restore = m.Pause()
	}
	if l.restore == nil {
		l.Release()
		return nil
	}
	return l
}
func (l *reservation) safe() bool { return !l.released && l.f.Valid() && l.Busy() == (Busy{}) }
func (l *reservation) Request(r Request) bool {
	if !l.safe() {
		return false
	}
	// Tone before speech is part of a single provider request. A fallback
	// may only run if no earlier provider accepted any part of the request.
	for _, v := range []string{"configured", "local", "tone"} {
		if v == "tone" && !r.Tone {
			break
		}
		if l.safe() && l.f.Start(v, r) {
			return true
		}
	}
	return false
}
func (l *reservation) Poll() string {
	if !l.safe() {
		return "cancelled"
	}
	return l.f.State()
}
func (l *reservation) Release() {
	if l.released {
		return
	}
	l.released = true
	l.f.StopAndDrain()
	if l.restore != nil {
		l.restore()
	}
	l.f.Unlock()
}
