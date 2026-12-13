//go:build eve_synthetic

package speaker

import (
	"context"
	"sync"
	"time"

	"github.com/ygelfand/LANovo/internal/envelope"
	"github.com/ygelfand/libcountertop/pkg/audio/mix"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

// Only a uniquely attributed reply may arm this marker. Render precedes
// Played, which precedes Write. Neither callback alone proves device output.
type replyEvidence struct {
	mu                           sync.Mutex
	visible                      uint64
	meter                        replyMeter
	owner, after, until, through uint64
	selected, waiting, verified  bool
}

func (r *replyEvidence) clear() {
	r.other()()
}
func (r *replyEvidence) other() func() {
	r.mu.Lock()
	r.meter = replyMeter{}
	r.owner = 0
	r.selected = false
	r.waiting = false
	r.verified = false
	return r.mu.Unlock
}
func (s *Speaker) PlayReply(ctx context.Context, id uint64, mono []int16) {
	if id == 0 || !s.open() || len(mono) == 0 {
		return
	}
	out := s.convertVoice(mono)
	r := &s.reply
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	lane := s.Lane(schema.StreamVoice)
	if r.owner != id && lane.Queued() == 0 {
		r.meter = replyMeter{}
		r.owner = id
		r.after = lane.Pulled()
		r.until = r.after
		r.selected = false
		r.waiting = false
		r.verified = false
	}
	if r.owner == id {
		r.until += uint64(len(out) / Channels)
	}
	lane.Play(out)
}
func (r *replyEvidence) render(s *Speaker, parts []mix.Part, gain float32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.selected = false
	r.meter.current = 0
	if r.owner == 0 || ((r.waiting || r.verified) && r.visible != r.owner) || gain <= 0 {
		return
	}
	for _, part := range parts {
		if part.Stream != schema.StreamVoice || part.Level <= 0 {
			continue
		}
		end := s.Lane(schema.StreamVoice).Pulled()
		if end > r.until || end < r.after+uint64(len(part.Samples)/Channels) {
			continue
		}
		if r.visible == r.owner {
			r.meter.current = envelope.RMS(part.Samples)
		}
		if r.waiting || r.verified {
			return
		}
		for _, sample := range part.Samples {
			if sample != 0 {
				r.selected = true
				return
			}
		}
	}
}
func (r *replyEvidence) period(from uint64, out []int16) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.visible != 0 && r.visible == r.owner {
		m := &r.meter
		m.pending[m.next] = reading{from + uint64(len(out)/Channels), m.current, time.Now()}
		m.next = (m.next + 1) % len(m.pending)
	}
	if !r.selected {
		return
	}
	r.selected = false
	for _, sample := range out {
		if sample != 0 {
			r.through = from + uint64(len(out)/Channels)
			r.waiting = true
			return
		}
	}
}
func (r *replyEvidence) written(end, queued uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.visible != 0 && r.visible == r.owner && end >= queued {
		m := &r.meter
		now := time.Now()
		for i := range m.pending {
			a := &m.pending[(m.next+i)%len(m.pending)]
			if a.end != 0 && a.end <= end-queued {
				if now.Sub(a.at) < 200*time.Millisecond {
					m.level.Push(a.rms, now.Add(-time.Duration(end-queued-a.end)*time.Second/Rate))
				}
				*a = reading{}
			}
		}
	}
	if r.waiting && end >= queued && end-queued >= r.through {
		r.waiting = false
		r.verified = true
	}
}
func (s *Speaker) ReplyStarted(id uint64) bool {
	r := &s.reply
	r.mu.Lock()
	defer r.mu.Unlock()
	return id != 0 && r.owner == id && r.verified
}

// Match scalars to the device cursor, never to enqueue time or mixed PCM.
type reading struct {
	end uint64
	rms float64
	at  time.Time
}
type replyMeter struct {
	current float64
	pending [periods + 1]reading
	next    int
	level   envelope.Level
}

func (s *Speaker) ReplyLevel(id uint64) float64 {
	r := &s.reply
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.visible != id {
		r.visible = id
		r.meter = replyMeter{}
	}
	if id == 0 || id != r.owner || !r.verified {
		return 0
	}
	return r.meter.level.Read(time.Now())
}
