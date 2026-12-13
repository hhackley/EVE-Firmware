//go:build eve_synthetic

package gui

import (
	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/feature/a2dp"
	"github.com/ygelfand/LANovo/internal/feature/chromecast"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/parts"
	np "github.com/ygelfand/libcountertop/pkg/media/nowplaying"
)

func castState(enabled, failed, listening, playing bool) string {
	switch {
	case !enabled:
		return "Off"
	case failed:
		return "Startup failed"
	case playing:
		return "Media session"
	case listening:
		return "Listening"
	default:
		return "Not listening"
	}
}
func receivers(b *glass.Playback, t np.Source, n np.Now) {
	if board.Detected() != nil {
		return
	}
	b.Board = true
	b.Helper = len(parts.AirPlay()) > 0
	c := config.Get()
	b.Air = "Helper unavailable"
	if b.Helper {
		b.Air = "Off"
		if c.AirPlay.Enabled {
			b.Air = "Enabled"
		}
	}
	if n.Brand == np.AirPlay && b.Active {
		b.Air = "Media session"
	}
	b.Blue = "Off"
	if c.Bluetooth.Speaker {
		b.Blue = "No source connected"
	}
	peers, _ := a2dp.Get().Connections()
	if len(peers) > 0 {
		b.Blue = "Connected"
		for _, p := range peers {
			if p.Active {
				b.Blue = "Active input"
			}
		}
	}
	if t.Kind() == np.FromBluetooth && b.Active {
		b.Blue = "Media session"
	}
	r := chromecast.Get()
	b.Cast = castState(c.Cast.Receiver, r.Startup().Failed, r.Listening(), r.Playing() != nil)
	b.Sync = c.Sendspin.Enabled
}
