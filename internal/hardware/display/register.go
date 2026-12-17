//go:build !tsv01_pilot

package display

import (
	"time"

	"github.com/ygelfand/LANovo/internal/component"
	sharedcomponent "github.com/ygelfand/libcountertop/pkg/runtime/component"
	"github.com/ygelfand/libcountertop/pkg/runtime/service"
)

func init() {
	component.Register(sharedcomponent.Hardware, Get, sharedcomponent.Order(5),
		sharedcomponent.Supervise(service.Restart(time.Second, 30*time.Second)))
}
