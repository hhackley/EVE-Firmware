//go:build !eve_synthetic

package voice

import (
	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/libcountertop/pkg/assistant/turn"
)

func prepare(*turn.Dependencies)              {}
func observe(*Voice, *esphome.VoiceSatellite) {}
