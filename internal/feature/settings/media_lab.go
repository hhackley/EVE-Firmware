//go:build eve_synthetic

package settings

import (
	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/feature/a2dp"
	"github.com/ygelfand/LANovo/internal/feature/chromecast"
	"github.com/ygelfand/LANovo/internal/feature/sendspin"
	"github.com/ygelfand/LANovo/internal/feature/shell"
	"github.com/ygelfand/LANovo/internal/feature/volume"
	"github.com/ygelfand/LANovo/internal/parts"
	sharedMedia "github.com/ygelfand/libcountertop/pkg/display/settings"
	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"
)

func OpenMedia(a string) {
	if board.Detected() != nil {
		return
	}
	s := shell.Get()
	switch a {
	case "AirPlay":
		if len(parts.AirPlay()) > 0 {
			s.Push(airplayPage())
		}
	case "Bluetooth":
		s.Push(sharedMedia.BluetoothSpeakerPage(a2dp.Get()))
	case "Output":
		s.Push(sharedMedia.NewBluetoothOutPage(a2dp.Get(), s).Page())
	case "Mixer":
		s.Push(volume.Page())
	case "DIAL":
		s.Push(dialPage())
	case "Services":
		s.Push(sharedMedia.FeaturesPage(func() []sharedMedia.Feature {
			c := config.Get()
			return receiverFeatures(c.Sendspin.Enabled, c.Cast.Receiver, sendspin.Get().SetEnabled, chromecast.Get().SetReceiver)
		}, s.Push))
	}
}

// The native settings root is retained, but the lab has no streaming owner.
func appendStreaming(features []sharedMedia.Feature) []sharedMedia.Feature { return features }

// Construct a closed list rather than inheriting future native features.
func receiverFeatures(syncOn, castOn bool, setSync, setCast func(bool)) []sharedMedia.Feature {
	return []sharedMedia.Feature{
		{Key: "features.sendspin", On: syncOn, Set: setSync},
		{Key: "features.cast", On: castOn, Set: setCast},
		{Key: "features.dial", Page: func() sharedshell.View { return dialPage() }},
		{Key: "features.airplay", Page: func() sharedshell.View { return airplayPage() }},
	}
}
