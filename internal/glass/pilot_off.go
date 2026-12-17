//go:build !linux || !tsv01_pilot || !payload || !eve_synthetic || eve_glass_primary

package glass

const pilotBuild = false

func lockPainter() func() { return nil }

func measureDraw(string) func()              { return nil }
func interrupted() bool                      { return false }
func (c canvas) pilotOrb(layerKey, int, int) {}
func (c canvas) pilotField(fieldID)          {}
func (v *View) captureClock(int, int)        {}
