//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/hardware/mic"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/audio/resample"
	"github.com/ygelfand/libcountertop/pkg/audio/upsample"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type voiceTiming struct{ turn, startup, buffer string }

type conversation struct {
	input   sync.Mutex
	phase   atomic.Pointer[string]
	changed func()
	timing  atomic.Pointer[voiceTiming]

	level      atomic.Int32
	permission atomic.Bool
	running    atomic.Bool
	echoUntil  atomic.Int64
	cancel     context.CancelFunc // UI thread only
}

func (v *conversation) set(phase string) {
	if p := v.phase.Load(); p == nil || *p != phase {
		v.phase.Store(&phase)
		v.notify()
	}
}
func (v *conversation) notify() {
	if v.changed != nil {
		v.changed()
	}
}
func (v *conversation) echoPending() bool {
	return time.Now().UnixNano() < v.echoUntil.Load()
}

func (v *conversation) status() string {
	if p := v.phase.Load(); p != nil {
		return *p
	}
	return ""
}
func (v *conversation) stop() {
	if v.cancel != nil {
		v.cancel()
	}
}
func (n *nativePanel) permitted() bool {
	s, b := n.state.Load(), n.slider.Load()
	if !n.chat.permission.Load() || !n.sound.Load() || s == nil || s.Core != terminal.Connected || !s.Known || s.Blocked || b == nil || b.muted || !b.known {
		return false
	}
	muted, known := buttons.ReadMicMute()
	return known && !muted
}

func rms(frame []int16) float64 {
	var sum float64
	for _, x := range frame {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum / float64(max(1, len(frame))))
}

type utterance struct {
	pcm         []byte
	noise       float64
	loud, quiet int
	heard       bool
}

func (u *utterance) add(frame []int16, power float64) bool {
	// 20 ms periods, 300 ms pre-roll and 1 s trailing silence.
	if !u.heard && len(u.pcm) >= 9600 {
		copy(u.pcm, u.pcm[640:])
		u.pcm = u.pcm[:len(u.pcm)-640]
	}
	for _, x := range frame {
		u.pcm = binary.LittleEndian.AppendUint16(u.pcm, uint16(x))
	}
	if power > max(145, u.noise*3) {
		u.loud++
		u.quiet = 0
		if u.loud >= 5 {
			u.heard = true
		}
	} else {
		if !u.heard {
			u.noise = .92*u.noise + .08*power
		}
		u.loud = 0
		u.quiet++
	}
	return (u.heard && u.quiet >= 50) || len(u.pcm) >= 640000
}

func (n *nativePanel) talk() { n.beginVoice("") }
func (n *nativePanel) beginVoice(notice string) {
	n.hotword.stop()
	n.startVoice(notice, nil)
}
func (n *nativePanel) startVoice(notice string, wake *wakeTurn) {
	v := &n.chat
	if !v.running.CompareAndSwap(false, true) {
		if wake != nil {
			wake.cancel()
		} else {
			v.stop()
		}
		return
	}
	ctx, cancel := context.WithTimeout(n.home.ctx, 15*time.Minute)
	v.cancel = cancel
	if notice == "" {
		v.set("Listening")
	} else {
		v.set("Thinking")
	}
	go func() {
		defer func() {
			cancel()
			v.level.Store(0)
			v.phase.Store(nil)
			v.running.Store(false)
			v.notify()
		}()
		if wake != nil {
			unlink := context.AfterFunc(ctx, wake.cancel)
			defer unlink()
			defer wake.cancel()
		}
		go func() {
			tick := time.NewTicker(40 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					if !n.permitted() {
						cancel()
						return
					}
				}
			}
		}()
		if err := n.dialog(ctx, notice, wake); err != nil && ctx.Err() == nil {
			v.set("Error")
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
	}()
}

func (n *nativePanel) dialog(ctx context.Context, notice string, wake *wakeTurn) error {
	v := &n.chat
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	session := hex.EncodeToString(id[:])
	c, err := terminal.OpenHousehold(kitchen.Root, "0.0.13")
	if err != nil {
		return err
	}
	sp := speaker.Get()
	lane := sp.Lane(schema.StreamVoice)
	for turn, window := 0, 8; window > 0 && turn < 16; turn++ {
		var u utterance
		if notice == "" {
			var captureErr error
			if wake != nil {
				select {
				case result := <-wake.result:
					u, captureErr = result.utterance, result.err
				case <-ctx.Done():
					return ctx.Err()
				}
				wake = nil
			} else {
				u, captureErr = n.captureTurn(ctx, sp, turn > 0, time.Duration(window)*time.Second)
			}
			v.level.Store(0)
			if captureErr != nil || !u.heard {
				return captureErr
			}
			if len(u.pcm) >= 640000 {
				return terminal.Invalid
			}
		} else {
			v.input.Lock()
			v.input.Unlock()
		}
		if ctx.Err() != nil || !n.permitted() {
			return context.Canceled
		}
		v.set("Thinking")
		sent := time.Now()
		first := true
		var queued time.Duration
		up := resample.NewRational(24000, speaker.Rate, 1)
		up.Headroom(.9)
		fallback, _ := upsample.New(upsample.Sinc, speaker.Rate)
		xruns := sp.PlaybackUnderruns()
		var jitter speechStart
		var started, lastPacket time.Time
		var gap time.Duration
		var initial, free int
		var gaps, splits, startXRuns, mixerBase, splitBase, hwBase uint64
		play := func(raw []byte, rate int) error {
			for len(raw) > 0 {
				frames := speechFrames(len(raw)/2, rate, started.IsZero())
				for lane.Queued()+frames*speaker.Rate/rate > speaker.Rate*(startupMS+20)/1000 {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					time.Sleep(10 * time.Millisecond)
				}
				if ctx.Err() != nil || !n.permitted() {
					return context.Canceled
				}
				// Prime the continuously running mixer in one push. A GPIO read
				// or scheduling delay between periods must not expose a partial start.
				frame := make([]int16, frames)
				for i := range frame {
					frame[i] = int16(binary.LittleEndian.Uint16(raw))
					raw = raw[2:]
				}
				var stereo []int16
				if rate == 24000 {
					stereo = make([]int16, 0, len(frame)*4)
					for _, sample := range up.Run(frame) {
						stereo = append(stereo, sample, sample)
					}
				} else {
					stereo = fallback.Run(frame, make([]int16, 0, len(frame)*6))
				}
				if started.IsZero() {
					started = time.Now()
					free = sp.PlaybackFreeEstimate()
					hwBase = sp.PlaybackUnderruns()
					_, splitBase, mixerBase, _ = sp.Stats()
				}
				sp.PlayStream(schema.StreamVoice, stereo)
				if initial == 0 {
					initial = lane.Queued()
				}
				power := rms(frame)
				v.level.Store(int32(min(100., power/24)))
				if power > 30 && first {
					first = false
					queued = time.Since(sent)
				}
				if !first {
					v.set("Speaking")
				}
			}
			return nil
		}
		window, err = c.Voice(ctx, session, notice, n.clockHeader(), u.pcm, func(raw []byte, rate int) error {
			now := time.Now()
			if started.IsZero() || lastPacket.Sub(started) < time.Second {
				if !lastPacket.IsZero() {
					gap = max(gap, now.Sub(lastPacket))
				}
				// Sample before refills only. The final drain is a normal empty period.
				if !started.IsZero() {
					_, splice, empty, _ := sp.Stats()
					gaps, splits = empty-mixerBase, splice-splitBase
					startXRuns = sp.PlaybackUnderruns() - hwBase
				}
				lastPacket = now
			}
			return jitter.push(raw, rate, play)
		}, func(cmd terminal.VoiceAction) error {
			q := localCommand{ctx, cmd, make(chan error, 1)}
			select {
			case n.commands <- q:
				if v.changed != nil {
					v.changed()
				}
			case <-ctx.Done():
				return ctx.Err()
			}
			select {
			case err := <-q.ack:
				return err
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		if err == nil {
			err = jitter.flush(play)
		}
		if err == nil && !started.IsZero() {
			err = waitForSpeech(ctx, lane.Queued, sp.Delay)
		}
		if err != nil {
			if !started.IsZero() {
				lane.Drain()
				v.echoUntil.Store(time.Now().Add(max(0, sp.Delay()) + 350*time.Millisecond).UnixNano())
			}
			return err
		}
		v.level.Store(0)
		if !first && notice == "" {
			timing := fmt.Sprintf("%.2fs / %.2fs · %d xruns", queued.Seconds(), time.Since(sent).Seconds(), sp.PlaybackUnderruns()-xruns)
			v.timing.Store(&voiceTiming{
				turn:    timing,
				startup: fmt.Sprintf("%d empty · %d partial · %d xruns", gaps, splits, startXRuns),
				buffer:  fmt.Sprintf("%d / ~%d frames · %d ms", initial, free, gap.Milliseconds()),
			})
		}
		if first || notice != "" {
			return nil
		}
		v.level.Store(0)
	}
	return nil
}
func (n *nativePanel) captureTurn(ctx context.Context, sp *speaker.Speaker, follow bool, window time.Duration) (utterance, error) {
	v := &n.chat
	var u utterance
	v.input.Lock()
	defer v.input.Unlock()
	deadline := time.Now().Add(window)
	announced := false
	err := mic.Kitchen(ctx, n.permitted, func(frame []int16) bool {
		if sp.Queued() > 0 || sp.Sounding() || v.echoPending() {
			u = utterance{}
			return time.Now().Before(deadline)
		}
		if !announced {
			if follow {
				v.set("Follow-up listening")
			}
			announced = true
		}
		power := rms(frame)
		v.level.Store(int32(min(100., power/20)))
		done := u.add(frame, power)
		if u.heard {
			v.set("Listening")
		}
		return !done && (u.heard || time.Now().Before(deadline))
	})
	return u, err
}

func waitForSpeech(ctx context.Context, queued func() int, delay func() time.Duration) error {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for queued() > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
	timer := time.NewTimer(max(0, delay()) + 350*time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (n *nativePanel) audioLevel() float32 {
	if n.chat.status() == "Thinking" {
		return 0
	}
	return float32(n.chat.level.Load()) / 100
}

// Two typical 80 ms OpenAI packets before the first voice queue push. Subsequent
// packets pass through immediately, sharing the same turn's resampler.
const startupMS = 160

func speechFrames(available, rate int, first bool) int {
	if first {
		return min(available, rate*startupMS/1000)
	}
	// Queue the available 80 ms packet in one batch. Splitting it into
	// 20 ms writes left ready PCM outside the mixer during scheduling gaps.
	return min(available, rate*80/1000)
}

type speechStart struct {
	pcm     []byte
	rate    int
	started bool
}

func (b *speechStart) push(raw []byte, rate int, play func([]byte, int) error) error {
	if b.started {
		return play(raw, rate)
	}
	if b.rate != 0 && rate != b.rate {
		if err := b.flush(play); err != nil {
			return err
		}
		return play(raw, rate)
	}
	b.rate = rate
	b.pcm = append(b.pcm, raw...)
	if len(b.pcm) < rate*2*startupMS/1000 {
		return nil
	}
	return b.flush(play)
}
func (b *speechStart) flush(play func([]byte, int) error) error {
	if len(b.pcm) == 0 {
		return nil
	}
	pcm := b.pcm
	b.pcm = nil
	b.started = true
	return play(pcm, b.rate)
}
