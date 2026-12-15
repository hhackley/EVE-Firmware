//go:build eve_synthetic

package gui

import (
	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/feature/privacy"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/hardware/wifi"
)

func diagnosticHardware() glass.DiagnosticHardware {
	var h glass.DiagnosticHardware
	radio := wifi.Get()
	switch {
	case radio.Network() != "":
		h.WiFi = glass.WiFiConnected
	case radio.MAC() != "":
		h.WiFi = glass.WiFiDisconnected
	default:
		h.WiFi = glass.WiFiUnavailable
	}
	if board.Detected() != nil {
		h.Camera = glass.CameraUnavailable
	} else if !board.Current().HasCamera() {
		h.Camera = glass.CameraUnsupported
	} else if covered, known := buttons.Get().State(buttons.CameraCover); covered || privacy.Get().CameraCovered() {
		h.Camera = glass.CameraCovered
	} else if known {
		h.Camera = glass.CameraUncovered
	}
	return h
}
