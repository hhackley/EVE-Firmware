//go:build eve_synthetic

package settings

import (
	"github.com/ygelfand/LANovo/internal/feature/shell"
	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"
)

// Caller must use the existing settings PIN gate.
func OpenDaily(route string) {
	var page sharedshell.View
	switch route {
	case "Weather entity":
		page = idlePages().WeatherEntities()
	case "Forecast entity":
		page = idlePages().ForecastEntities()
	case "Weather display":
		page = idlePages().DashboardWeather()
	case "Saver weather":
		page = idlePages().SaverWeather()
	case "Time zone":
		page = basicPages().Zone()
	case "Clock face":
		page = clocks.Page()
	case "Idle display":
		page = idlePages().Page()
	case "Alert sounds":
		page = basicPages().AlertsPage()
	default:
		return
	}
	shell.Get().Push(page)
}
