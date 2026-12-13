//go:build eve_synthetic

package call

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestPrivacyFrameBoundary(t *testing.T) {
	in := make(chan []int16)
	var pass atomic.Bool
	released := 0
	out, stop := protectFrames(in, func() { released++ }, pass.Load)
	for _, live := range []bool{false, true, false} {
		pass.Store(live)
		raw := []int16{11, 22}
		in <- raw
		f := <-out
		if len(f) != 2 || live && (f[0] != 11 || f[1] != 22) || !live && (f[0] != 0 || f[1] != 0) || raw[0] != 11 {
			t.Fatal("privacy or shared buffer mutation")
		}
	}
	stop()
	stop()
	select {
	case _, ok := <-out:
		if ok || released != 1 {
			t.Fatal("release")
		}
	case <-time.After(time.Second):
		t.Fatal("leaked pump")
	}
}
