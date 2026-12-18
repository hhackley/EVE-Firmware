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
	cancel     context.CancelFunc // UI thread only
}

func (v *conversation) set(phase string) {
	if p := v.phase.Load(); p == nil || *p != phase {
		v.phase.Store(&phase)
		if v.changed != nil {
			v.changed()
		}
	}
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
	// 20 ms periods, 300 ms pre-roll and 720 ms trailing silence.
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
	return (u.heard && u.quiet >= 36) || len(u.pcm) >= 640000
}

func (n *nativePanel) talk() { n.beginVoice("") }
func (n *nativePanel) beginVoice(notice string) {
	n.hotword.stop()
	v := &n.chat
	if !v.running.CompareAndSwap(false, true) {
		v.stop()
		return
	}
	ctx, cancel := context.WithTimeout(n.home.ctx, 15*time.Minute)
	v.cancel = cancel
	go func() {
		defer v.running.Store(false)
		defer cancel()
		defer v.set("")
		defer v.level.Store(0)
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
		if err := n.dialog(ctx, notice); err != nil && ctx.Err() == nil {
			v.set("Error")
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
	}()
}

func (n *nativePanel) dialog(ctx context.Context, notice string) error {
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
	defer sp.Drain()
	for turn, window := 0, 8; window > 0 && turn < 16; turn++ {
		var u utterance
		start := time.Now()
		if notice == "" {
			deadline := start.Add(time.Duration(window) * time.Second)
			v.input.Lock()
			err := mic.Kitchen(ctx, n.permitted, func(frame []int16) bool {
				power := rms(frame)
				v.level.Store(int32(min(100., power/20)))
				done := u.add(frame, power)
				if turn > 0 && !u.heard {
					v.set("Follow-up listening")
				} else {
					v.set("Listening")
				}
				return !done && (u.heard || time.Now().Before(deadline))
			})
			v.input.Unlock()
			v.level.Store(0)
			if err != nil || !u.heard {
				return err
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
		xruns := sp.PlaybackUnderruns()
		var jitter speechStart
		lane := sp.Lane(schema.StreamVoice)
		var started, lastPacket time.Time
		var gap time.Duration
		var initial, free int
		var gaps, splits, startXRuns, mixerBase, splitBase, hwBase uint64
		play := func(raw []byte, rate int) error {
			for len(raw) > 0 {
				for lane.Queued() > speaker.Rate*startupMS/1000 {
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
				frame := make([]int16, speechFrames(len(raw)/2, rate, started.IsZero()))
				for i := range frame {
					frame[i] = int16(binary.LittleEndian.Uint16(raw))
					raw = raw[2:]
				}
				if started.IsZero() {
					started = time.Now()
					free = sp.PlaybackFreeEstimate()
					hwBase = sp.PlaybackUnderruns()
					_, splitBase, mixerBase, _ = sp.Stats()
				}
				if rate == 24000 {
					stereo := make([]int16, 0, len(frame)*4)
					for _, sample := range up.Run(frame) {
						stereo = append(stereo, sample, sample)
					}
					sp.PlayStream(schema.StreamVoice, stereo)
				} else {
					sp.PlayVoice(frame)
				}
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
		if err != nil {
			return err
		}
		if err := jitter.flush(play); err != nil {
			return err
		}
		v.level.Store(0)
		for sp.Queued() > 0 && ctx.Err() == nil {
			time.Sleep(10 * time.Millisecond)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(max(0, sp.Delay()) + 350*time.Millisecond):
		}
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
	return min(available, rate/50)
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
