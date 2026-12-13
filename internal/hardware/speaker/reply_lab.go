//go:build eve_synthetic

package speaker

import (
	"context"
	"sync"

	"github.com/ygelfand/libcountertop/pkg/audio/mix"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

// Only a uniquely attributed reply may arm this marker. Render precedes
// Played, which precedes Write. Neither callback alone proves device output.
type replyEvidence struct {
	mu                           sync.Mutex
	owner, after, until, through uint64
	selected, waiting, verified  bool
}

func (r *replyEvidence) clear() {
	r.other()()
}
func (r *replyEvidence) other() func() {
	r.mu.Lock()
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
	if r.owner == 0 || r.waiting || r.verified || gain <= 0 {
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
