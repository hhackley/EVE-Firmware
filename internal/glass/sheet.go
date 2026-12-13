package glass

import "image"

// Caption uses the panel's own embedded typeface in host contact sheets.
func Caption(dst *image.RGBA, x, y, size, limit int, label string) {
	canvas{dst}.text(x, y, size, ink, limit, true, label)
}
