//go:build linux && eve_household && eve_connectivity

package main

import (
	"context"
	"os"
	"sync/atomic"
	"time"

	"github.com/ygelfand/LANovo/internal/component"
	"github.com/ygelfand/LANovo/internal/feature/clock"
	"github.com/ygelfand/LANovo/internal/feature/dhcp"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/terminal"
	shared "github.com/ygelfand/libcountertop/pkg/runtime/component"
)

var privacy = buttons.ReadMicMute

var management = &manager{
	path:      dir,
	connected: func() bool { return dhcp.Get().Lease() != nil },
	validTime: func() bool { return time.Now().Year() >= 2026 && clock.Get().Valid() },
	open:      terminal.OpenHousehold,
}

func init() {
	component.Register(shared.Network, func() *manager { return management }, shared.Order(30))
}

type manager struct {
	path                 string
	connected, validTime func() bool
	open                 func(string, string) (*terminal.Client, error)
	client               atomic.Pointer[terminal.Client]
}

func (*manager) Name() string { return "eve" }
func (m *manager) stage() string {
	if !m.connected() {
		return "waiting-dhcp"
	}
	if !m.validTime() {
		return "waiting-clock"
	}
	if c := m.client.Load(); c != nil {
		return string(c.Snapshot().State)
	}
	// Enroll creates a zero-length reservation before it commits authority.
	a, err := os.Lstat(m.path + "/authority")
	if os.IsNotExist(err) {
		return "unenrolled"
	}
	if err != nil || !a.Mode().IsRegular() || a.Size() == 0 {
		return "pending"
	}
	return "ready"
}

func (m *manager) Run(ctx context.Context) error {
	for m.stage() != "ready" {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
	c, err := m.open(m.path, firmware)
	if err != nil {
		return err
	}
	m.client.Store(c)
	// The existing client owns backoff, config revisions and revocation.
	return c.Run(ctx, privacy)
}
