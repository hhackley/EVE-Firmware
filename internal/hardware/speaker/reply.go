//go:build !eve_synthetic

package speaker

import "github.com/ygelfand/libcountertop/pkg/audio/mix"

type replyEvidence struct{}

func (*replyEvidence) clear()                               {}
func (*replyEvidence) render(*Speaker, []mix.Part, float32) {}
func (*replyEvidence) written(uint64, uint64)               {}
func (*replyEvidence) period(uint64, []int16)               {}

func (*replyEvidence) other() func() { return func() {} }
