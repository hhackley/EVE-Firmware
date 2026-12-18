//go:build !linux || !tsv01_pilot || !payload || (!eve_synthetic && !eve_native) || eve_glass_primary

package glass

const pilotBuild = false

func lockPainter() func() { return nil }

func measureDraw(string) func()                                             { return nil }
func interrupted() bool                                                     { return false }
func (c canvas) pilotCrest(layerKey, int, int, int) bool                    { return false }
func (c canvas) pilotOrb(layerKey, int, int)                                {}
func (c canvas) pilotField(fieldID)                                         {}
func (v *View) captureClock(int, int)                                       {}
func (v *View) pilotLayer(layerKey) bool                                    { return false }
func (c canvas) pilotSpan(int, int, int, int, int, int, int, float64, bool) {}
