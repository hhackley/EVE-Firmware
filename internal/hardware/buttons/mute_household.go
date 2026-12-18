//go:build (eve_household || eve_native) && linux

package buttons

import (
	"fmt"
	"os"
	"strings"
)

// ReadMicMute samples only the slider without grabbing volume input devices.
func ReadMicMute() (bool, bool) {
	for _, l := range lines() {
		if l.button != MicMute {
			continue
		}
		path := fmt.Sprintf("/sys/class/gpio/gpio%d/value", l.gpio)
		if _, err := os.Stat(path); os.IsNotExist(err) && export(l.gpio) != nil {
			break
		}
		value, err := os.ReadFile(path)
		s := strings.TrimSpace(string(value))
		if err != nil || (s != "0" && s != "1") {
			break
		}
		return (s == "1") != l.activeLow, true
	}
	return false, false
}
