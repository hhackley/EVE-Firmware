//go:build !eve_synthetic

package assistant

import (
	"github.com/ygelfand/libcountertop/pkg/assistant/turn"
	sharedscreen "github.com/ygelfand/libcountertop/pkg/display/assistant"
)

func presentation(a *sharedscreen.Assistant) func(turn.Showing) { return a.Show }
