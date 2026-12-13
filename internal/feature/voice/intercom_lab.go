//go:build eve_synthetic

package voice

import (
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"sync"
	"sync/atomic"
	"time"
)

// Hold from the native stage, before dial/answer workers start, through
// teardown. A second owner cannot release the first owner's admission fence.
var intercomOwners atomic.Int32
var drainPending atomic.Bool

// Check on demand so a stopped driver cannot strand a drain goroutine.
func audioReserved() bool {
	if IntercomHeld() {
		return true
	}
	if drainPending.Load() {
		if !VoiceDrained() {
			return true
		}
		drainPending.Store(false)
	}
	return IntercomHeld()
}

func IntercomHeld() bool { return intercomOwners.Load() > 0 }
func HoldIntercom() func() {
	release := reserveIntercom(Get().CancelVoice)
	return sync.OnceFunc(func() { drainPending.Store(true); release() })
}
func reserveIntercom(cancel func()) func() {
	intercomOwners.Add(1)
	cancel()
	return sync.OnceFunc(func() { intercomOwners.Add(-1) })
}
func IntercomReady() bool {
	return !State().Active() && active.Load() == 0 && armed.Load() == 0 && !Get().Turn().Busy()
}
func IntercomMic() bool {
	return unmuted() && IntercomReady()
}
func VoiceDrained() bool {
	s := speaker.Get()
	return s.Lane(config.StreamVoice).Queued() == 0 && !s.Heard(config.StreamVoice, 250*time.Millisecond)
}

// The native VAD has its own Listen phase, so test turn ownership rather
// than Busy here. A competing hold immediately invalidates this recording.
func ReserveRecording() (func(), bool) {
	admission.Lock()
	defer admission.Unlock()
	if audioReserved() || !recordingSafe() {
		return nil, false
	}
	return reserveIntercom(func() {}), true
}
func recordingSafe() bool {
	return unmuted() && !State().Active() && active.Load() == 0 && armed.Load() == 0 && VoiceDrained()
}
func RecordingAllowed() bool { return intercomOwners.Load() == 1 && recordingSafe() }
