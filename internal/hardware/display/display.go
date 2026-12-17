package display

import (
	"sync"

	"github.com/ygelfand/libcountertop/pkg/display/geometry"
	"github.com/ygelfand/libcountertop/pkg/display/panel"

	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/layout"
)

func Mounted() geometry.Orientation { return geometry.Orientation(board.Current().Mounted) }

func config() panel.Config {
	b := board.Current()
	return panel.Config{
		Framebuffer: layout.FBDevice,
		Socket:      layout.SurfaceSocket,
		Width:       b.PanelWidth,
		Height:      b.PanelHeight,
		Mounted:     Mounted(),
		Overlay:     panel.Overlay{Ion: layout.IonDevice, DispMgr: layout.DispMgrDevice},
	}
}

var get = sync.OnceValue(func() *panel.Driver { return panel.NewDriver(config) })

func Get() *panel.Driver { return get() }
