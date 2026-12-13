//go:build eve_synthetic

package microphone

import "errors"

// SetInput uses the same board-specific validators and live applies as HA.
func SetInput(name, value string) error {
	switch name {
	case "gain", "leveling", "denoise", "sensitivity":
		return Get().knobs.Change(name, value)
	}
	return errors.New("unsupported microphone preference")
}

func MaxInputGain() int { return gainMost() }
