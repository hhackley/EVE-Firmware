//go:build linux && eve_household && eve_connectivity && eve_native

package main

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/hardware/wifi"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func init() {
	startPanel = (appStore{"/data/misc/lanovo/bin", dir}).supervise
	privacy = func() (bool, bool) {
		muted, ok := buttons.ReadMicMute()
		_, err := os.Stat("/dev/snd/pcmC0D0c")
		return !ok || muted || err != nil || !kitchen.Load().AllowMic, true
	}
}

func panelState() kitchen.State {
	s := kitchen.State{Core: terminal.Offline, Blocked: true}
	if !platformAvailable.Load() {
		return s
	}
	radio := wifi.Get()
	s.Radio = radio.MAC() != ""
	s.Associated = radio.Network() != ""
	s.Clock = management.validTime()
	muted, known := buttons.ReadMicMute()
	_, err := os.Stat("/dev/snd/pcmC0D0c")
	s.Known = known && err == nil
	s.Blocked = muted || !s.Known
	if c := management.client.Load(); c != nil {
		snap := c.Snapshot()
		cfg := snap.Config
		if snap.State == terminal.Connected && management.connected() && s.Associated {
			s.Core = terminal.Connected
		}
		if snap.State != terminal.Revoked && snap.State != terminal.Invalid {
			s.Zone, s.Locale, s.Indicator = cfg.Zone, cfg.Locale, cfg.Indicator
			s.Brightness, s.Idle = int(cfg.Brightness), int(cfg.Idle)
		}
	}
	return s
}

func publish(ctx context.Context, w *os.File) {
	defer w.Close()
	enc := json.NewEncoder(w)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var last kitchen.State
	for {
		s := panelState()
		if s != last {
			if enc.Encode(s) != nil {
				return
			}
			last = s
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
