//go:build eve_synthetic

package gui

import (
	"context"
	"strings"
	"sync"

	"github.com/ygelfand/LANovo/internal/component"
	"github.com/ygelfand/LANovo/internal/feature/clock"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/layout"
	"github.com/ygelfand/LANovo/internal/terminal"
	sharedcomponent "github.com/ygelfand/libcountertop/pkg/runtime/component"
)

type management struct{ client *terminal.Client }

func init() { component.Register(sharedcomponent.Device, labClient, sharedcomponent.Order(46)) }

var labClient = sync.OnceValue(func() *management {
	firmware := strings.ReplaceAll(strings.TrimPrefix(layout.Version, "v"), "_", "-")
	c, _ := terminal.OpenLab("/data/misc/eve-lab", firmware)
	return &management{c}
})

func (*management) Name() string { return "eve-management" }
func (m *management) Start(ctx context.Context) error {
	m.mount(ctx)
	if m.client != nil {
		go m.client.Run(ctx, func() (bool, bool) {
			if !clock.Get().Valid() {
				return false, false
			}
			return buttons.Get().State(buttons.MicMute)
		})
	}
	return nil
}
