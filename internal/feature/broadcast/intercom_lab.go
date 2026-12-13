//go:build eve_synthetic

package broadcast

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/ygelfand/LANovo/internal/feature/discovery"
	"github.com/ygelfand/LANovo/internal/feature/tones"
	"github.com/ygelfand/LANovo/internal/feature/voice"
	shared "github.com/ygelfand/libcountertop/pkg/media/broadcast"
	"github.com/ygelfand/libcountertop/pkg/network/peer"
)

// Keep LANovo's authenticated delivery, timeouts and encoder. Limit the
// native sender to the explicitly confirmed IDs, re-resolved at send time.
type directory = shared.Peers
type audience struct {
	directory
	ids []string
}

func (a audience) Peers() []peer.Peer {
	var out []peer.Peer
	for _, id := range a.ids {
		if p, ok := a.Find(id); ok && p.ID == id && p.Standing == peer.Home && slices.Contains(p.Caps, shared.Cap) {
			if _, err := p.SecureAddr(); err == nil {
				out = append(out, p)
			}
		}
	}
	return out
}

// The browser sender normally plays a local copy. Never echo captured
// panel audio to the room.
type silent struct{ device }

func (silent) Claim(string, func(context.Context) error) {}

type response struct {
	bytes.Buffer
	code int
}

func (*response) Header() http.Header { return make(http.Header) }
func (r *response) WriteHeader(n int) { r.code = n }
func deliver(d shared.Dependencies, pcm []byte) (int, error) {
	req, err := http.NewRequest("POST", "/send", bytes.NewReader(pcm))
	if err != nil {
		return 0, err
	}
	var res response
	shared.New(d).WebHandler().ServeHTTP(&res, req)
	var result struct{ Sent int }
	if res.code >= 400 || json.Unmarshal(res.Bytes(), &result) != nil || result.Sent == 0 {
		return 0, errors.New("delivery failed")
	}
	return result.Sent, nil
}

func record(ctx context.Context, frames <-chan []int16, send <-chan struct{}, allowed func() bool) ([]byte, error) {
	const limit = 30 * shared.Rate * 2
	data := make([]byte, limit)
	n := 0
	fail := func() ([]byte, error) { clear(data); return nil, errors.New("recording discarded") }
	timeout := time.NewTimer(30 * time.Second)
	defer timeout.Stop()
	check := time.NewTicker(50 * time.Millisecond)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return fail()
		case <-timeout.C:
			return fail()
		case <-check.C:
			if !allowed() {
				return fail()
			}
		case <-send:
			if n == 0 || !allowed() || ctx.Err() != nil {
				return fail()
			}
			return data[:n], nil
		case f, ok := <-frames:
			if !ok || !allowed() || len(f) > (limit-n)/2 {
				return fail()
			}
			for _, sample := range f {
				binary.LittleEndian.PutUint16(data[n:], uint16(sample))
				n += 2
			}
		}
	}
}
func Panel(ctx context.Context, ids []string, send <-chan struct{}, admitted, sending func()) string {
	if len(ids) == 0 || voice.IntercomHeld() || !voice.IntercomMic() || !voice.VoiceDrained() || busy() {
		return "Microphone unavailable"
	}
	release := voice.HoldIntercom()
	defer release()
	allowed := func() bool { return !busy() && voice.IntercomMic() && voice.VoiceDrained() }
	if ctx.Err() != nil || !allowed() {
		return "Broadcast discarded"
	}
	frames, stop := device{}.Frames()
	admitted()
	pcm, err := record(ctx, frames, send, allowed)
	stop()
	if err != nil {
		return "Broadcast discarded"
	}
	defer clear(pcm)
	if !allowed() || ctx.Err() != nil {
		return "Broadcast discarded"
	}
	sending()
	n, err := deliver(shared.Dependencies{Peers: audience{discovery.Get(), ids}, Sound: silent{}, Tones: tones.Get(), Client: discovery.Client()}, pcm)
	if err != nil {
		return "Broadcast failed"
	}
	return fmt.Sprintf("Submitted to %d of %d displays", n, len(ids))
}

type broadcastSound struct{ device }

func receiveBusy() bool { return busy() || voice.IntercomHeld() || !voice.IntercomReady() }
func (broadcastSound) Claim(name string, run func(context.Context) error) {
	if receiveBusy() {
		return
	}
	release := voice.HoldIntercom()
	claim := speaker.Sound().Claim(name, func(ctx context.Context, _ *speaker.Speaker) error {
		if busy() || !voice.IntercomReady() {
			return nil
		}
		return run(ctx)
	})
	go func() { defer release(); <-claim.Done() }()
}

// A native voice or browser-initiated broadcast uses LANovo's VAD.
// Fence it too, without cancelling the native Listen phase it owns.
func (broadcastSound) Frames() (<-chan []int16, func()) {
	out := make(chan []int16)
	release, ok := voice.ReserveRecording()
	if !ok {
		close(out)
		return out, func() {}
	}
	frames, stop := device{}.Frames()
	done := make(chan struct{})
	go func() {
		defer close(out)
		for {
			select {
			case <-done:
				return
			case f, open := <-frames:
				if !open || busy() || !voice.RecordingAllowed() {
					return
				}
				select {
				case out <- f:
				case <-done:
					return
				}
			}
		}
	}()
	return out, sync.OnceFunc(func() { close(done); stop(); release() })
}
