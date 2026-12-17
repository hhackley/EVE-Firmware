package touch

import (
	"sync"

	"github.com/ygelfand/libcountertop/pkg/display/geometry"
	"github.com/ygelfand/libcountertop/pkg/input/touch"

	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/hardware/display"
)

type panel struct{}

func (panel) Native() (w, h int) {
	return board.Current().PanelWidth, board.Current().PanelHeight
}

func (panel) Orientation() geometry.Orientation { return display.Get().Orientation() }

var get = sync.OnceValue(func() *touch.Screen {
	return touch.New(device(), panel{})
})

func device() string {
	names := board.Current().Touch
	for _, name := range names {
		if _, err := touch.Find(name); err == nil {
			return name
		}
	}
	return names[0]
}

func Get() *touch.Screen { return get() }
