//go:build !tsv01_pilot

package touch

import (
	"time"

	"github.com/ygelfand/LANovo/internal/component"
	sharedcomponent "github.com/ygelfand/libcountertop/pkg/runtime/component"
	"github.com/ygelfand/libcountertop/pkg/runtime/service"
)

func init() {
	component.Register(sharedcomponent.Hardware, Get, sharedcomponent.Order(30),
		sharedcomponent.Supervise(service.Restart(time.Second, time.Minute)))
}
