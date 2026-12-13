//go:build eve_synthetic

package gui

import (
	"fmt"
	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/config"
	ha "github.com/ygelfand/LANovo/internal/feature/homeassistant"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/wifi"
	"github.com/ygelfand/LANovo/internal/layout"
	"github.com/ygelfand/libcountertop/pkg/system/metrics"
	"time"
)

// Called only on diagnostics entry and explicit refresh. Never retain log files,
// network names, addresses, credentials or assistant content.
func sampleMetrics(old glass.Metrics) glass.Metrics {
	r := metrics.Reader{}
	m := glass.Metrics{At: time.Now(), Wifi: glass.Disconnected, HA: glass.Disconnected}
	if !config.Get().API.Adopted {
		m.HA = glass.Unconfigured
	} else if ha.Get().Connected() {
		m.HA = glass.Healthy
	}
	if wifi.Get().Network() != "" {
		m.Wifi = glass.Healthy
	}
	if s, _, _ := r.Wifi(); s.Known {
		m.Signal = fmt.Sprintf("%.0f dBm", s.Value)
	}
	if u := r.Uptime(); u.Known {
		m.Uptime = (time.Duration(u.Value) * time.Second).Truncate(time.Minute).String()
	}
	if a, b := r.Memory(); a.Known && b.Known && b.Value > 0 {
		m.Memory = fmt.Sprintf("%.0f%%", (b.Value-a.Value)*100/b.Value)
	}
	if b, err := metrics.Free(layout.StateDir); err == nil {
		m.Storage = fmt.Sprintf("%d MiB", b>>20)
	}
	if b, t := r.CPU(); b.Known && t.Known {
		m.Busy, m.Total = b.Value, t.Value
		if old.Total > 0 && t.Value > old.Total && b.Value >= old.Busy {
			m.CPU = fmt.Sprintf("%.0f%%", 100*(b.Value-old.Busy)/(t.Value-old.Total))
		} else {
			m.CPU = "Refresh for sample"
		}
	}
	if board.Detected() == nil {
		z := board.Current().Thermal
		values := r.Thermal()
		for _, name := range z.CPU {
			if n, ok := values[name]; ok && z.PerDegree > 0 {
				m.Temperature = fmt.Sprintf("%.1f C", n/float64(z.PerDegree))
				break
			}
		}
	}
	return m
}
