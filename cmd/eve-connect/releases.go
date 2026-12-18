//go:build linux && eve_household && eve_connectivity && eve_native

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ygelfand/LANovo/internal/kitchen"
)

type appStore struct{ binDir, root string }

const maxApp = 64 << 20

type slots struct{ Active, Previous, Rejected string }

func valid(id string) bool {
	_, e := hex.DecodeString(id)
	return len(id) == 64 && e == nil && id == strings.ToLower(id)
}
func (store appStore) executable(id string) string { return store.binDir + "/eve-" + id }
func matches(r io.Reader, id string) bool {
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(r, maxApp+1))
	return e == nil && n > 0 && n <= maxApp && hex.EncodeToString(h.Sum(nil)) == id
}
func (store appStore) installed(id string) bool {
	if !valid(id) {
		return false
	}
	f, e := os.Open(store.executable(id))
	if e != nil {
		return false
	}
	defer f.Close()
	return matches(f, id)
}
func stage(root, id string, r io.Reader) error {
	if !valid(id) {
		return fmt.Errorf("invalid release")
	}
	f, e := os.CreateTemp(root, ".download-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if !matches(io.TeeReader(r, f), id) {
		return fmt.Errorf("invalid application")
	}
	if e = f.Chmod(0700); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), filepath.Join(root, "eve-"+id)); e != nil {
		return e
	}
	d, e := os.Open(root)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func (store appStore) poll(ctx context.Context, s slots) string {
	c := management.client.Load()
	if c == nil {
		return ""
	}
	r, e := c.Application(ctx, "release")
	if e != nil {
		return ""
	}
	b, e := io.ReadAll(io.LimitReader(r, 66))
	r.Close()
	id := strings.TrimSpace(string(b))
	if e != nil || !valid(id) || id == s.Active || id == s.Rejected {
		return ""
	}
	if store.installed(id) {
		return id
	}
	body, e := c.Application(ctx, "application")
	if e != nil {
		return ""
	}
	defer body.Close()
	if stage(store.binDir, id, body) != nil {
		return ""
	}
	return id
}

func (store appStore) supervise(ctx context.Context) {
	b, _ := os.ReadFile(store.root + "/baseline")
	base := strings.TrimSpace(string(b))
	selection := store.root + "/release.json"
	var s slots
	if !kitchen.Read(selection, &s) || !valid(s.Active) {
		s = slots{Active: base}
	}
	for ctx.Err() == nil {
		next := store.runPanel(ctx, s)
		if ctx.Err() != nil {
			return
		}
		if next != "" {
			candidate := slots{Active: next, Previous: s.Active}
			if kitchen.Save(selection, candidate) == nil {
				if valid(s.Previous) && s.Previous != base && s.Previous != next && s.Previous != s.Active {
					os.Remove(store.executable(s.Previous))
				}
				s = candidate
			}
			continue
		}
		if !valid(s.Previous) {
			s.Previous = base
		}
		if s.Active != s.Previous {
			s = slots{Active: s.Previous, Previous: base, Rejected: s.Active}
			_ = kitchen.Save(selection, s)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

// Reap the sole UI owner before switching versions. A trial gets 45 seconds
// to submit real pixels, then must keep servicing the window command queue.
func (store appStore) runPanel(parent context.Context, s slots) string {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	status := func(state string) {
		_ = kitchen.Save(store.root+"/panel.status", struct{ Build, State string }{s.Active, state})
	}
	status("starting")
	if !store.installed(s.Active) {
		return ""
	}
	cmd := exec.CommandContext(ctx, store.executable(s.Active))
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	input, w, e := os.Pipe()
	if e != nil {
		return ""
	}
	cmd.Stdin = input
	out, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		input.Close()
		w.Close()
		return ""
	}
	input.Close()
	go publish(ctx, w)
	defer func() { cancel(); _ = cmd.Wait() }()
	pulse := make(chan bool)
	go func() {
		defer close(pulse)
		scan := bufio.NewScanner(out)
		for scan.Scan() {
			if scan.Text() == "ready" {
				select {
				case pulse <- true:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	timeout := time.NewTimer(45 * time.Second)
	defer timeout.Stop()
	updates := time.NewTicker(time.Minute)
	defer updates.Stop()
	result := make(chan string, 1)
	ready, busy := false, false
	for {
		select {
		case <-ctx.Done():
			return ""
		case <-timeout.C:
			status("timeout")
			return ""
		case _, ok := <-pulse:
			if !ok {
				status("exited")
				return ""
			}
			if !ready {
				status("running")
				ready = true
			}
			timeout.Reset(30 * time.Second)
		case <-updates.C:
			if ready && !busy {
				busy = true
				go func() { result <- store.poll(ctx, s) }()
			}
		case next := <-result:
			busy = false
			if next != "" {
				return next
			}
		}
	}
}
