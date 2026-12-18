// Package kitchen defines the small boundary between management and Glass.
package kitchen

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/ygelfand/LANovo/internal/terminal"
)

const Root = "/data/misc/eve"
const SettingsPath = Root + "/panel.json"

// No identity, room, credentials, SSID or raw diagnostics cross this boundary.
type State struct {
	Core                                     terminal.State
	Zone, Locale, Indicator                  string
	Brightness, Idle                         int
	Associated, Radio, Clock, Known, Blocked bool
}

type Settings struct {
	Brightness, Volume, FPS    int
	Timeout                    string
	AllowMic, Reduced, Hours24 bool
	WakeEnabled                bool
	WakeSensitivity            int
}

func Load() Settings {
	defaults := Settings{Volume: 25, FPS: 15, WakeSensitivity: 1}
	s := defaults
	if !Read(SettingsPath, &s) {
		return defaults
	}
	if s.WakeSensitivity < 0 || s.WakeSensitivity > 2 {
		s.WakeSensitivity = defaults.WakeSensitivity
	}
	return s
}

func Read(path string, target any) bool {
	b, e := os.ReadFile(path)
	return e == nil && json.Unmarshal(b, target) == nil
}

var ErrDurability = errors.New("renamed but directory sync unconfirmed")

func Save(path string, data any) error {
	b, e := json.Marshal(data)
	if e != nil {
		return e
	}
	dir := filepath.Dir(path)
	f, e := os.CreateTemp(dir, ".panel-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return ErrDurability
	}
	defer d.Close()
	if d.Sync() != nil {
		return ErrDurability
	}
	return nil
}
