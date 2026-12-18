//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary && kitchen_wake_bundle

package main

import _ "embed"

//go:embed kitchen-wake.tar.gz
var embeddedWake []byte

func init() { wakeBundle = embeddedWake }
