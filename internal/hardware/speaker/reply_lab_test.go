//go:build eve_synthetic

package speaker

import (
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"testing"
)

func TestReplyEvidence(t *testing.T) {
	s := newSpeaker()
	s.SetVolume(1)
	r := &s.reply
	r.owner = 9
	r.until = period
	rendered(s, media(1000, 1000))
	r.written(period, 0)
	if s.ReplyStarted(9) {
		t.Fatal("shared audio")
	}
	lane := s.Lane(schema.StreamVoice)
	lane.Play([]int16{900, 900})
	parts, _, _ := s.engine.Parts(0, period*Channels)
	rendered(s, parts)
	if s.ReplyStarted(9) {
		t.Fatal("before write")
	}
	r.written(period, period)
	if s.ReplyStarted(9) {
		t.Fatal("buffered")
	}
	r.written(period*2, period)
	if !s.ReplyStarted(9) || s.ReplyStarted(8) {
		t.Fatal("wrong ownership")
	}
	s.Drain()
	if s.ReplyStarted(9) {
		t.Fatal("after drain")
	}
}

func TestReplyLevel(t *testing.T) {
	s := newSpeaker()
	s.SetVolume(1)
	r := &s.reply
	r.owner = 9
	r.until = period
	r.verified = true
	s.ReplyLevel(9)
	rendered(s, media(30000, 30000))
	r.written(period, 0)
	if s.ReplyLevel(9) != 0 {
		t.Fatal("media")
	}
	p := make([]int16, period*Channels)
	for i := range p {
		p[i] = 8192
	}
	s.Lane(schema.StreamVoice).Play(p)
	parts, _, _ := s.engine.Parts(0, len(p))
	rendered(s, parts)
	r.written(period, period)
	if s.ReplyLevel(9) != 0 {
		t.Fatal("queued")
	}
	r.written(period, 0)
	if s.ReplyLevel(9) == 0 {
		t.Fatal("missing")
	}
	if s.ReplyLevel(10) != 0 || s.ReplyLevel(9) != 0 {
		t.Fatal("replacement")
	}
	r.clear()
	if s.ReplyLevel(9) != 0 {
		t.Fatal("cancel")
	}
}
