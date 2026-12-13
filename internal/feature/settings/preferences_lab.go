//go:build eve_synthetic

package settings

import (
	"github.com/ygelfand/LANovo/internal/feature/homeassistant"
	"github.com/ygelfand/LANovo/internal/feature/triggers"

	"github.com/ygelfand/LANovo/internal/feature/alarm"
	"github.com/ygelfand/LANovo/internal/feature/alerts"
	"github.com/ygelfand/LANovo/internal/feature/network"
	"github.com/ygelfand/LANovo/internal/feature/shell"
	"github.com/ygelfand/libcountertop/pkg/display/alarms"
	native "github.com/ygelfand/libcountertop/pkg/display/settings"
	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"
)

// OpenEditor is called only inside the existing device gate. Never open
// the entire assistant slot page here, since that also offers known voices.
func OpenEditor(key string, slot int) bool {
	if slot < 0 || slot > 1 {
		return false
	}
	s := shell.Get()
	var page sharedshell.View
	switch key {
	case "about":
		page = aboutPage()
	case "commands":
		page = native.VoicePage(triggers.Get().Controls(), homeassistant.Get(), s)
	case "tone":
		page = assistantPages().Tone(slot)
	case "language":
		page = basicPages().Language()
	case "zone":
		page = basicPages().Zone()
	case "date":
		page = basicPages().DateTime()
	case "font":
		page = basicPages().Font()
	case "keyboard":
		page = basicPages().Keyboard()
	case "pin":
		page = basicPages().Lock()
	case "face":
		page = clocks.Page()
	case "idle":
		page = idlePages().Page()
	case "night":
		page = idlePages().Night()
	case "presence":
		page = sensorsPage()
	case "visuals":
		page = idlePages().Visual(0)
	case "photos":
		page = basicPages().Photos()
	case "saverWeather":
		page = idlePages().SaverWeather()
	case "weather":
		page = idlePages().DashboardWeather()
	case "entity":
		page = idlePages().WeatherEntities()
	case "forecast":
		page = idlePages().ForecastEntities()
	case "mediaPrefs":
		page = basicPages().Media()
	case "sounds":
		page = basicPages().AlertsPage()
	case "alarms":
		page = alarms.New(alarms.Options{Shell: s, Alarms: alarm.Get(), Tones: alerts.Get().Tones}).List()
	case "calls":
		page = callsPage()
	case "network":
		page = connectionPage(nil)
	case "wifi":
		page = native.NewWifiPages(network.Get().Wifi(), s).Picker()
	case "AirPlay", "Output", "Bluetooth", "Services", "DIAL", "Mixer":
		OpenMedia(key)
		return true
	default:
		return false
	}
	s.Push(page)
	return true
}
