//go:build !eve_synthetic

package settings

import (
	"github.com/ygelfand/LANovo/internal/feature/rtspd"
	native "github.com/ygelfand/libcountertop/pkg/display/settings"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/say"
)

func appendStreaming(features []native.Feature) []native.Feature {
	return append(features, native.Feature{Key: "features.rtsp", Page: func() shell.View {
		return native.ServicePage(say.T("features.rtsp"), rtspd.Get().Settings())
	}})
}
