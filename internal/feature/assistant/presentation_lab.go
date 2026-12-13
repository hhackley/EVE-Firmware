//go:build eve_synthetic

package assistant

import (
	"sync/atomic"

	"github.com/ygelfand/libcountertop/pkg/assistant/turn"
	sharedscreen "github.com/ygelfand/libcountertop/pkg/display/assistant"
)

var GlassVisible atomic.Bool

func presentation(a *sharedscreen.Assistant) func(turn.Showing) {
	return func(s turn.Showing) {
		if GlassVisible.Load() && s.Phase != turn.Idle {
			return
		}
		a.Show(turn.Showing{Phase: s.Phase, Slot: s.Slot})
	}
}
