//go:build eve_synthetic

package call

import (
	"github.com/ygelfand/LANovo/internal/feature/voice"
	"github.com/ygelfand/libcountertop/pkg/media/call"
	"sync"
	"sync/atomic"
)

type heldStage struct{ call.Stage }

func callStage(s call.Stage) call.Stage { return heldStage{s} }
func (s heldStage) Hold() func() {
	release := voice.HoldIntercom()
	ready.Store(false)
	done := s.Stage.Hold()
	return sync.OnceFunc(func() { done(); release() })
}

type callSound struct{ device }

// Do not mix incoming speech into the prior assistant reply. Once the
// previous lane is quiet, normal full duplex audio must not gate itself.
var ready atomic.Bool

func audioReady() bool {
	if !ready.Load() && voice.IntercomReady() && voice.VoiceDrained() {
		ready.Store(true)
	}
	return ready.Load() && voice.IntercomReady()
}
func (callSound) Play(p []int16) {
	if audioReady() {
		device{}.Play(p)
	}
}

func (callSound) Frames() (<-chan []int16, func()) {
	frames, stop := device{}.Frames()
	return protectFrames(frames, stop, func() bool { return audioReady() && voice.IntercomMic() })
}

func protectFrames(frames <-chan []int16, stop func(), allowed func() bool) (<-chan []int16, func()) {
	out := make(chan []int16)
	done := make(chan struct{})
	go func() {
		defer close(out)

		for {
			select {
			case <-done:
				return
			case f, ok := <-frames:
				if !ok {
					return
				}

				if !allowed() {
					f = make([]int16, len(f))
				}
				select {
				case out <- f:
				case <-done:
					return
				}
			}
		}
	}()
	return out, sync.OnceFunc(func() { close(done); stop() })
}
