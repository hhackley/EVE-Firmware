//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWakeCaptureHandoff(t *testing.T) {
	var v conversation
	run := &wakeRun{hits: make(chan wakeTurn, 1)}
	stopped := make(chan struct{})
	replays, resets, opens := 0, 0, 0
	playing := true
	process := func(frame []int16) (int, error) {
		if frame == nil {
			resets++
			return -1, nil
		}
		if playing {
			t.Fatal("speaker audio reached wake decoder")
		}
		replays++
		if replays == 16 {
			return 31, nil
		}
		return -1, nil
	}
	firstWord := make([]int16, 320)
	for i := range firstWord {
		firstWord[i] = 650
	}
	capture := func(_ context.Context, _ func() bool, consume func([]int16) bool) error {
		opens++
		if v.input.TryLock() {
			t.Fatal("capture ran without the input lock")
		}
		silence := make([]int16, 320)
		for range 4 {
			consume(firstWord) // own speaker, dropped
		}
		playing = false
		for range 10 {
			consume(silence)
		}
		for range 6 {
			consume(firstWord) // leading request audio, before the wake receipt
		}
		if len(run.hits) != 1 {
			t.Fatal("wake was not handed off during capture")
		}
		for i := 0; i < 50; i++ {
			if consume(silence) != (i < 49) {
				t.Fatal("incorrect endpoint")
			}
		}
		return nil
	}
	err := v.captureWakeFrames(context.Background(), run, capture, func() bool { return true },
		func() bool { return playing }, process, func() { close(stopped) })
	if err != nil || opens != 1 || resets != 1 || replays != 16 {
		t.Fatal(err, opens, resets, replays)
	}
	turn := <-run.hits
	result := <-turn.result
	if result.err != nil || !result.heard || len(result.pcm) != (16+50)*640 {
		t.Fatal("first request lost", result.err, result.heard, len(result.pcm))
	}
	if sample := binary.LittleEndian.Uint16(result.pcm[10*640:]); sample != 650 {
		t.Fatal("clipped the first word", sample)
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("decoder still running after activation")
	}
}

func TestWakeCapturePrivacy(t *testing.T) {
	for _, revokeAtHit := range []bool{true, false} {
		var v conversation
		allowed := true
		frames := 0
		run := &wakeRun{hits: make(chan wakeTurn, 1)}
		capture := func(_ context.Context, permit func() bool, consume func([]int16) bool) error {
			for permit() {
				frames++
				if !consume(make([]int16, 320)) {
					return nil
				}
				if !revokeAtHit {
					allowed = false
				}
			}
			return context.Canceled
		}
		process := func([]int16) (int, error) {
			if revokeAtHit {
				allowed = false
			}
			return 31, nil
		}
		err := v.captureWakeFrames(context.Background(), run, capture, func() bool { return allowed },
			func() bool { return false }, process, func() {})
		if !errors.Is(err, context.Canceled) || frames != 1 {
			t.Fatal(err, frames)
		}
		if revokeAtHit {
			if len(run.hits) != 0 {
				t.Fatal("activated after privacy was enabled")
			}
		} else {
			turn := <-run.hits
			result := <-turn.result
			if !errors.Is(result.err, context.Canceled) || len(result.pcm) != 0 {
				t.Fatal("retained canceled capture")
			}
		}
	}
}

func TestWakeOffCancelsPassiveCapture(t *testing.T) {
	n := new(nativePanel)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n.hotword.run = &wakeRun{cancel: cancel}
	if n.wakeTick(time.Now(), true, true) || n.hotword.run != nil || ctx.Err() == nil {
		t.Fatal("disabled wake retained capture")
	}
	if label := n.hotword.label(false, true, false); label != "Off" {
		t.Fatal(label)
	}
}

func TestEmbeddedWakeBundle(t *testing.T) {
	if len(wakeBundle) == 0 {
		t.Skip("release bundle not linked")
	}
	root := t.TempDir()
	dir, err := installWake(root, wakeBundle)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"spot", "hey-eve.dict", "candidates.kws", "model/mdef", "POCKETSPHINX-LICENSE", "MUSL-LICENSE"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Size() == 0 {
			t.Fatal(name, err)
		}
		if name == "spot" && info.Mode().Perm() != 0700 {
			t.Fatal("helper is not executable by its owner")
		}
	}
	if again, err := installWake(root, wakeBundle); err != nil || again != dir {
		t.Fatal("bundle installation is not reusable", again, err)
	}
}
