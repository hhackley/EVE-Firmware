//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ygelfand/LANovo/internal/hardware/mic"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"github.com/ygelfand/LANovo/internal/kitchen"
)

var wakeBundle []byte

// The embedded bundle travels with the single wireless application. Only
// executable code, the generic acoustic model and its notices go to disk.
func installWake(root string, bundle []byte) (string, error) {
	if len(bundle) == 0 {
		return "", errors.New("wake bundle unavailable")
	}
	digest := sha256.Sum256(bundle)
	dir := filepath.Join(root, fmt.Sprintf("wake-%x", digest[:12]))
	if _, err := os.Stat(filepath.Join(dir, "spot")); err == nil {
		return dir, nil
	}
	stage, err := os.MkdirTemp(root, ".wake-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	gz, err := gzip.NewReader(bytes.NewReader(bundle))
	if err != nil {
		return "", err
	}
	defer gz.Close()
	files := tar.NewReader(gz)
	for {
		h, err := files.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		name := filepath.Clean(h.Name)
		if !filepath.IsLocal(name) {
			return "", errors.New("invalid wake asset name")
		}
		path := filepath.Join(stage, name)
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(path, 0700)
		case tar.TypeReg:
			mode := os.FileMode(0600)
			if name == "spot" {
				mode = 0700
			}
			var f *os.File
			f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
			if err == nil {
				_, copyErr := io.Copy(f, files)
				err = errors.Join(copyErr, f.Close())
			}
		default:
			err = errors.New("invalid wake asset type")
		}
		if err != nil {
			return "", err
		}
	}
	if err := os.Rename(stage, dir); err != nil {
		if _, check := os.Stat(filepath.Join(dir, "spot")); check != nil {
			return "", err
		}
	}
	return dir, nil
}

type spotter struct {
	in  io.WriteCloser
	out *bufio.Scanner
	r   io.ReadCloser
}

func startSpotter(ctx context.Context, dir string, sensitivity int) (*spotter, func(), error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "spot"), filepath.Join(dir, "model"),
		filepath.Join(dir, "hey-eve.dict"), filepath.Join(dir, "candidates.kws"), strconv.Itoa(sensitivity))
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		in.Close()
		return nil, nil, err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return nil, nil, err
	}
	close := func() {
		cancel()
		_ = cmd.Wait()
	}
	s := &spotter{in: in, out: bufio.NewScanner(out), r: out}
	if !s.scan(2*time.Second) || s.out.Text() != "ready" {
		close()
		return nil, nil, errors.New("wake decoder unavailable")
	}
	return s, close, nil
}

func (s *spotter) scan(timeout time.Duration) bool {
	if pipe, ok := s.r.(*os.File); ok {
		_ = pipe.SetReadDeadline(time.Now().Add(timeout))
	}
	return s.out.Scan()
}

func (s *spotter) process(frame []int16) (int, error) {
	var packet [641]byte
	request := packet[:1]
	request[0] = 'R'
	if frame != nil {
		if len(frame) != 320 {
			return -1, errors.New("invalid wake PCM period")
		}
		request = packet[:]
		request[0] = 'P'
		for i, x := range frame {
			binary.LittleEndian.PutUint16(request[1+i*2:], uint16(x))
		}
	}
	if _, err := s.in.Write(request); err != nil {
		return -1, err
	}
	if !s.scan(500 * time.Millisecond) {
		return -1, errors.New("wake decoder stopped")
	}
	return strconv.Atoi(s.out.Text())
}

type wakeTurn struct {
	cancel context.CancelFunc
	result <-chan wakeAudio
}

type wakeAudio struct {
	utterance
	err error
}

type wakeRun struct {
	cancel context.CancelFunc
	ready  atomic.Bool
	hits   chan wakeTurn
	done   chan error
}

type wakeState struct {
	run  *wakeRun
	next time.Time
	fail bool
}

func (w *wakeState) stop() {
	if w.run != nil {
		w.run.cancel()
		w.run = nil
	}
}

func (w *wakeState) label(enabled, available, paused bool) string {
	switch {
	case !enabled:
		return "Off"
	case len(wakeBundle) == 0 || !available:
		return "Unavailable"
	case paused:
		return "Paused"
	case w.fail:
		return "Unavailable"
	case w.run != nil && w.run.ready.Load():
		return "Ready"
	default:
		return "Waiting"
	}
}

type wakeFrames struct {
	tail [20][320]int16 // at most 400 ms of passive PCM, in memory only
	next int
	size int
}

func (r *wakeFrames) add(frame []int16) {
	copy(r.tail[r.next][:], frame)
	r.next = (r.next + 1) % len(r.tail)
	r.size = min(r.size+1, len(r.tail))
}

func (r *wakeFrames) seed(u *utterance, lag int) {
	// Keep audio from just before the estimated end. A few wake-word
	// phonemes are preferable to clipping an immediately attached request.
	keep := min(r.size, (max(0, lag)+3)/2)
	for i := keep; i > 0; i-- {
		frame := r.tail[(r.next+len(r.tail)-i)%len(r.tail)][:]
		u.add(frame, rms(frame))
	}
}

func (n *nativePanel) listenWake(sensitivity int) {
	ctx, cancel := context.WithCancel(n.home.ctx)
	run := &wakeRun{cancel: cancel, hits: make(chan wakeTurn, 1), done: make(chan error, 1)}
	n.hotword.run = run
	go func() {
		defer cancel()
		dir, err := installWake(kitchen.Root, wakeBundle)
		if err == nil && ctx.Err() == nil && n.permitted() {
			err = n.captureWake(ctx, run, dir, sensitivity)
		}
		run.done <- err
		n.chat.notify()
	}()
}

func (n *nativePanel) captureWake(ctx context.Context, run *wakeRun, dir string, sensitivity int) error {
	spot, close, err := startSpotter(ctx, dir, sensitivity)
	if err != nil {
		return err
	}
	sp := speaker.Get()
	return n.chat.captureWakeFrames(ctx, run, mic.Kitchen, n.permitted, func() bool {
		return sp.Queued() > 0 || sp.Sounding() || n.chat.echoPending()
	}, spot.process, close)
}

type frameCapture func(context.Context, func() bool, func([]int16) bool) error

func (v *conversation) captureWakeFrames(ctx context.Context, run *wakeRun, capture frameCapture,
	allowed, sounding func() bool, process func([]int16) (int, error), stop func()) error {
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	var history wakeFrames
	var u utterance
	var processErr error
	var result chan wakeAudio
	var deadline time.Time
	masked := false
	v.input.Lock()
	err := capture(ctx, allowed, func(frame []int16) bool {
		if result != nil {
			if sounding() {
				u = utterance{}
				return time.Now().Before(deadline)
			}
			power := rms(frame)
			v.level.Store(int32(min(100., power/20)))
			return !u.add(frame, power) && (u.heard || time.Now().Before(deadline))
		}
		if sounding() {
			if !masked {
				if run.ready.Swap(false) {
					v.notify()
				}
				history = wakeFrames{}
				_, processErr = process(nil)
				masked = true
			}
			return processErr == nil
		}
		masked = false
		if run.ready.CompareAndSwap(false, true) {
			v.notify()
		}
		history.add(frame)
		lag, err := process(frame)
		if err != nil {
			processErr = err
			return false
		}
		if lag >= 0 && ctx.Err() == nil && allowed() && !sounding() {
			history.seed(&u, lag)
			history = wakeFrames{}
			result = make(chan wakeAudio, 1)
			deadline = time.Now().Add(8 * time.Second)
			run.hits <- wakeTurn{run.cancel, result}
			v.notify()
			// Stop inference without reopening the existing ALSA capture.
			go stop()
			stop = nil
		}
		return true
	})
	v.input.Unlock()
	if processErr != nil {
		err = processErr
	}
	if result != nil {
		if err != nil {
			u = utterance{}
		}
		result <- wakeAudio{u, err}
	}
	return err
}

func (n *nativePanel) wakeTick(now time.Time, idle, allowed bool) bool {
	w := &n.hotword
	if !idle || !allowed || !n.settings.WakeEnabled || len(wakeBundle) == 0 || n.chat.running.Load() {
		w.stop()
		return false
	}
	if w.run == nil {
		if !now.Before(w.next) {
			n.listenWake(n.settings.WakeSensitivity)
		}
		return false
	}
	select {
	case turn := <-w.run.hits:
		w.run = nil // the conversation now owns cancellation of this capture
		n.asleep.Store(false)
		n.startVoice("", &turn)
		return true
	default:
	}
	select {
	case err := <-w.run.done:
		w.stop()
		w.fail = err != nil && !errors.Is(err, context.Canceled)
		if w.fail {
			w.next = now.Add(10 * time.Second)
		}
	default:
		if w.run.ready.Load() {
			w.fail = false
		}
	}
	return false
}
