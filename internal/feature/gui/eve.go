//go:build !eve_synthetic

package gui

import (
	"github.com/ygelfand/libcountertop/pkg/display/screens"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
)

func eveScreen(shell.View) *screens.Screen { return nil }
