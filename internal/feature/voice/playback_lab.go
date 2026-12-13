//go:build eve_synthetic

package voice

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"github.com/ygelfand/LANovo/internal/interaction"
	"github.com/ygelfand/libcountertop/pkg/assistant/turn"
)

// Download playback uses Dependencies.Speaker directly. Streamed playback
// uses the Claim callback's speaker. Serialize both with announcements so
// a delayed URL result cannot inherit another claim's generation.
type directSink struct {
	voiceSpeaker
	serial sync.Mutex
	id     uint64
	ctx    context.Context
}

func (d *directSink) PlayVoice(pcm []int16) {
	if d.ctx == nil || d.ctx.Err() != nil {
		return
	}
	if d.id == 0 {
		d.voiceSpeaker.PlayVoice(pcm)
		return
	}
	s := State()
	if d.id != s.ID || !s.Active() {
		return
	}
	if len(pcm) != 0 {
		life.Apply(d.id, interaction.Audio)
	}
	d.Speaker.PlayReply(d.ctx, d.id, pcm)
}
func (d *directSink) run(ctx context.Context, id uint64, fn func(context.Context, turn.Speaker) error) error {
	if !d.serial.TryLock() {
		return errors.New("voice output occupied")
	}
	defer d.serial.Unlock()
	d.ctx, d.id = ctx, id
	defer func() { d.ctx = nil; d.id = 0 }()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fn(ctx, d)
}

type replySound struct {
	voiceSound
	sink *directSink
}

func (r replySound) Announce(fn func(context.Context, turn.Speaker) error) turn.Claim {
	return r.voiceSound.Announce(func(ctx context.Context, _ turn.Speaker) error {
		if r.sink.run(ctx, 0, fn) != nil {
			return errors.New("announcement unavailable")
		}
		return nil
	})
}

type observed struct {
	turn.Claim
	done chan struct{}
}

// Consume failure locally. The upstream error branch logs the entire URL.
func (c *observed) Err() error            { return nil }
func (c *observed) Stopped() bool         { return c.Claim.Stopped() || c.Claim.Err() != nil }
func (c *observed) Done() <-chan struct{} { return c.done }

func (r replySound) Claim(name string, fn func(context.Context, turn.Speaker) error) turn.Claim {
	id := active.Load()
	c := r.voiceSound.Claim(name, func(ctx context.Context, _ turn.Speaker) error {
		if id == 0 || name != "reply" || State().ID != id || !State().Active() {
			return context.Canceled
		}
		return r.sink.run(ctx, id, fn)
	})
	held := &observed{c, make(chan struct{})}
	go held.watch(id, life, speaker.Get().ReplyStarted)
	return held
}
func (c *observed) watch(id uint64, m *interaction.Machine, started func(uint64) bool) {
	defer close(c.done)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if started(id) {
				m.Apply(id, interaction.Playback)
			}
		case <-c.Claim.Done():
			switch {
			case c.Claim.Stopped():
				m.Apply(id, interaction.Stop)
			case c.Claim.Err() != nil:
				m.Apply(id, interaction.Failure)
			case started(id):
				m.Apply(id, interaction.Playback)
				m.Apply(id, interaction.Drained)
			default:
				m.Apply(id, interaction.Failure)
			}
			return
		}
	}
}
