package glass

import (
	"image"
	"strconv"
	"strings"
)

type settingsCategory struct {
	route, label, icon, description string
}

var settingsCategories = [...]settingsCategory{
	{"Display", "Display", "display", "Brightness, idle timeout and clock format"},
	{"Audio", "Sound", "speaker", "Volume and native audio controls"},
	{"Privacy", "Privacy", "lock", "Microphone switch, shutter and PIN policy"},
	{"Accessibility", "Accessibility", "accessibility", "Reduced motion and native interface size"},
	{"Appearance", "Appearance", "sparkle", "Glass rendering quality"},
	{"Assistant", "Assistant", "Microphone", "Voice availability on this terminal"},
	{"Terminal", "Terminal information", "System", "Firmware, clock and public status"},
	{"Connectivity", "Connectivity", "Link", "Wi-Fi and native network settings"},
	{"admin", "Administration", "admin", "Operations stay in original LANovo"},
	{"diagnostics", "Diagnostics", "diagnostics", "Existing terminal status summary"},
	{"More preferences", "More preferences", "Settings", "Existing native options and handoffs"},
}

var kitchenSettingsCategories = [...]settingsCategory{
	{"Display", "Display", "lights", "Brightness, rotation and idle display"},
	{"Audio", "Sound", "media", "Master volume and speaker test"},
	{"Privacy", "Voice & privacy", "Microphone", "Microphone access and wake settings"},
	{"Connectivity", "Connectivity", "System", "Wi-Fi and EVE Core status"},
	{"Interface", "Clock & interface", "clock", "Clock format and motion"},
	{"Device status", "Diagnostics", "diagnostics", "Device info and status"},
}

func findSettingsCategory(route string) (settingsCategory, bool) {
	for _, category := range settingsCategories {
		if category.route == route {
			return category, true
		}
	}
	return settingsCategory{}, false
}

func cameraPrivacy(p Preferences) string {
	switch {
	case !p.CameraPresent:
		return "Unavailable"
	case !p.CameraKnown:
		return "Position unknown"
	case p.CameraCovered:
		return "Cover closed"
	default:
		return "Cover open"
	}
}

func assistantAvailability(m Model) string {
	switch {
	case !m.Known:
		return "Microphone state unknown"
	case m.Muted:
		return "Blocked by microphone privacy"
	case !m.Voice:
		return "Unavailable"
	default:
		return "Available"
	}
}

var settingsProfiles = [...]struct {
	title, action, detail string
	fps                   int
}{
	{"High", "quality/high", "Higher cadence during active assistant motion.", 30},
	{"Balanced", "quality/balanced", "Moderate cadence during active assistant motion.", 15},
	{"Performance", "quality/performance", "Lowest cadence during active assistant motion.", 4},
}

func requestedSettingsFPS(fps int) int {
	if fps == 15 || fps == 30 {
		return fps
	}
	return 4
}

func settingsGeometry(portrait bool) (rail, detail image.Rectangle) {
	if portrait {
		return image.Rectangle{}, rect(34, 125, 732, 1094)
	}
	return rect(34, 122, 278, 637), rect(332, 122, 914, 637)
}

func (c canvas) settingsBase(portrait bool) {
	rail, detail := settingsGeometry(portrait)
	if !rail.Empty() {
		c.veil(rail, 30)
	}
	c.veil(detail, 35)
}

func (v *View) preferences(m Model) {
	v.headerControls("EVE Settings", "Back")
	rail, detail := settingsGeometry(m.Portrait)
	route := m.Nav.route()
	u := m.UI
	if !rail.Empty() {
		v.aligned(rail.Min.X+23, rail.Min.Y+36, 17, mutedInk, 205, true, "Categories", true)
		for i, category := range settingsCategories {
			v.settingsCategory(m, category, rail.Min.X+10, rail.Min.Y+59+i*51, rail.Dx()-20, 50, false,
				u.Editing.Key == "" && u.Pending == "" && !u.Loading)
		}
	}
	if u.Loading || u.Pending != "" || u.Editing.Key != "" {
		v.preferenceEditor(m, detail)
		return
	}

	x, y, span := detail.Min.X+30, detail.Min.Y+39, detail.Dx()-60
	if route == "" {
		v.aligned(x, y, 38, ink, span, true, "Overview", true)
		v.aligned(x, y+43, 21, mutedInk, span, false, "Choose what to adjust on this terminal.", true)
		if m.Portrait {
			for i, category := range settingsCategories {
				v.settingsCategory(m, category, x-10, y+77+i*87, span+20, 83, true, true)
			}
		} else {
			v.settingsReadout(x, y+125, span, "Screen layout", choose(m.Portrait, "Portrait", "Landscape"), "Orientation follows the native display.")
			v.settingsReadout(x, y+224, span, "Voice assistant", assistantAvailability(m), "Availability follows the native voice and privacy controls.")
			v.settingsReadout(x, y+323, span, "Installed firmware", fallback(m.Firmware, "Unavailable"), "See Terminal information for public device status.")
			if m.Prefs.Native {
				v.settingsReadout(x, y+422, span, "Speaker", choose(m.Prefs.Speaker, "Available", "Unavailable"), "Use Sound to adjust volume and test playback.")
			} else {
				v.settingsReadout(x, y+422, span, "Device settings", choose(m.Prefs.Locked, "PIN configured", "PIN unset"), "The native policy applies when a preference needs approval.")
			}
		}
		return
	}

	category, _ := findSettingsCategory(route)
	title := fallback(category.label, route)
	v.aligned(x, y, 37, ink, span, true, title, true)
	description := fallback(category.description, "Manage these preferences through their existing owner.")
	if m.Prefs.Native && route == "Appearance" && m.Prefs.Locked {
		description = "Rendering quality is locked by the device PIN policy."
	}
	if route == "Appearance" {
		if !m.Prefs.Native || !m.Prefs.Locked {
			description = choose(m.Prefs.Native, "Rendering quality is saved on this terminal.", "Rendering quality applies until Glass restarts.")
		}
	}
	v.aligned(x, y+42, 20, mutedInk, span, false, description, true)
	if route == "Appearance" {
		v.renderingQuality(m, x, y+84, span)
	} else {
		options := m.options()
		cols := 1
		if route == "More preferences" && !m.Portrait {
			cols = 2
		}
		pitch := 67
		if m.Portrait {
			pitch = 79
		} else if route == "Privacy" && m.Prefs.Native {
			pitch = 60
		}
		for i, option := range options {
			yy := y + 80 + i/cols*pitch
			left := x + i%cols*(span/cols)
			v.preferenceRow(option, left, yy, span/cols-choose(cols == 2, 12, 0), pitch)
		}
		if route == "Privacy" {
			v.aligned(x, y+80+len(options)*pitch+28, 19, mutedInk, span, false, "Use the physical controls to change microphone or camera privacy.", true)
		}
	}
	if u.Hint != "" {
		v.aligned(x, detail.Max.Y-22, 19, accent, span, true, u.Hint, true)
	}
}

func (v *View) headerControls(title, back string) {
	w := v.Rect.Dx()
	v.aligned(36, 53, 32, ink, w-388, true, title, true)
	v.pageControl(w-342, 24, 98, "Back", back, false)
	v.pageControl(w-234, 24, 98, "Apps", "Apps", false)
	v.pageControl(w-126, 24, 98, "Home", "Home", false)
}

func (v *View) pageControl(x, y, w int, title, action string, prominent bool) {
	fill, color := white, accent
	if prominent {
		fill, color = accent, white
	}
	if action == "" {
		color = mutedInk
	}
	v.box(x, y, w, 60, 17, fill, .84, false)
	v.text(x+w/2, y+29, 20, color, w-16, true, title)
	if action != "" {
		v.hit(x, y, w, 60, action)
	}
}

func (v *View) settingsCategory(m Model, c settingsCategory, x, y, w, h int, full, enabled bool) {
	selected := m.Nav.Depth > 0 && m.Nav.Stack[0] == c.route
	if selected {
		v.box(x, y, w, h, 18, lavender, .78, false)
	}
	mid := y + h/2
	switch c.icon {
	case "Link", "Microphone", "System":
		v.icon(x+27, mid, accent, c.icon)
	default:
		v.symbolAt(symbol{c.icon, c.label, choose(selected, iris, steel)}, x+27, mid, 35)
	}
	if full {
		v.line(x+9, y+h, x+w-9, y+h, 1, lavender)
		description := c.description
		if m.Prefs.Native && c.route == "admin" {
			description = "Administrator guidance for updates and recovery"
		}
		if !m.Admin.Enabled && (c.route == "admin" || c.route == "diagnostics") {
			description = "Unavailable"
		}
		v.aligned(x+57, mid-12, 23, ink, w-101, true, c.label, true)
		v.aligned(x+57, mid+16, 17, mutedInk, w-101, false, description, true)
		v.text(x+w-24, mid, 22, accent, 28, true, ">")
	} else {
		v.aligned(x+55, mid, 18, ink, w-65, selected, c.label, true)
	}
	if enabled && (c.route != "admin" && c.route != "diagnostics" || m.Admin.Enabled) {
		v.hit(x, y, w, h, "category/"+c.route)
	}
}

func (v *View) settingsReadout(x, y, w int, title, value, note string) {
	v.aligned(x, y, 22, ink, w/2, true, title, true)
	v.aligned(x+w/2, y, 21, accent, w/2, true, value, true)
	v.aligned(x, y+30, 18, mutedInk, w, false, note, true)
	v.line(x, y+52, x+w, y+52, 1, lavender)
}

func preferenceNote(key string) string {
	switch key {
	case "brightness":
		return "Configured level saved by the native display."
	case "after":
		return "Native idle policy determines when the display goes idle."
	case "hours":
		return "Saved in the native clock preferences."
	case "size":
		return "Changes native screens. Glass layout stays the same."
	case "motion":
		return "Limits animation in Glass. This preference is saved locally."
	case "level0", "level1", "level2", "level3", "level4":
		return "Saved by the native volume controls."
	case "wifi", "network":
		return "Connection details and edits stay in LANovo."
	}
	return ""
}

func (v *View) preferenceRow(o Option, x, y, w, h int) {
	mid := y + (h-6)/2
	desc := preferenceNote(o.Key)
	v.aligned(x+5, mid-choose(desc != "", 10, 0), 20, ink, w*3/5-8, true, o.Title, true)
	if desc != "" {
		v.aligned(x+5, mid+15, 15, mutedInk, w*3/5-4, false, desc, true)
	}
	if o.Toggle {
		v.toggle(x+w-69, mid-16, o.Level == 1)
		v.text(x+w-106, mid, 17, accent, 50, true, o.Value)
	} else {
		value := o.Value
		if o.Valid(o.Level) {
			value = preferenceDisplay(o, o.Level)
		}
		v.aligned(x+w*3/5, mid, 18, choose(o.Key == "", mutedInk, accent), w*2/5-29, o.Key != "", value, true)
		if o.Key != "" {
			v.text(x+w-14, mid, 23, accent, 24, true, ">")
		}
	}
	v.line(x, y+h-4, x+w, y+h-4, 1, lavender)
	if o.Key != "" {
		v.hit(x, y, w, h-5, "pref/"+o.Key)
	}
}

func (v *View) renderingQuality(m Model, x, y, w int) {
	for i, profile := range settingsProfiles {
		top := y + i*100
		selected := requestedSettingsFPS(m.FPS) == profile.fps
		v.ring(x+20, top+39, 10, 2, accent)
		if selected {
			v.box(x+14, top+33, 12, 12, 6, accent, 1, false)
		}
		v.aligned(x+48, top+24, 21, ink, w-80, true, profile.title, true)
		v.aligned(x+48, top+54, 17, mutedInk, w-80, false, profile.detail, true)
		v.line(x, top+79, x+w, top+79, 1, lavender)
		if !selected && !(m.Prefs.Native && m.Prefs.Locked) {
			v.hit(x, top, w, 76, profile.action)
		}
	}
	v.aligned(x, y+337, 19, mutedInk, w, false, "Motion only runs where supported. Actual cadence can be lower.", true)
	v.aligned(x, y+369, 19, mutedInk, w, false, "Reduced motion takes precedence over rendering quality.", true)
}

func (v *View) preferenceEditor(m Model, pane image.Rectangle) {
	x, y, w := pane.Min.X+31, pane.Min.Y+49, pane.Dx()-62
	u := m.UI
	if u.Loading || u.Pending != "" {
		title, note := "Waiting for Home Assistant", "Cancel to return to Settings."
		if u.Pending != "" {
			title, note = "Device approval", choose(m.Prefs.Waiting, "Too many PIN attempts. Try again later.", "Continue to the native device PIN prompt.")
		}
		v.aligned(x, y, 37, ink, w, true, title, true)
		v.aligned(x, y+48, 21, mutedInk, w, false, note, true)
		if u.Pending != "" && u.Editing.Key != "" {
			v.aligned(x, y+83, 19, ink, w, true, "Requested preference   "+preferenceDisplay(u.Editing, u.Draft), true)
		}
		v.pageControl(x, y+116, 140, "Cancel", "Cancel", false)
		if u.Pending != "" {
			v.pageControl(x+156, y+116, 150, "Continue", choose(m.Prefs.Waiting, "", "Continue"), !m.Prefs.Waiting)
		}
		return
	}
	o, n := u.Editing, u.Draft
	v.aligned(x, y, 37, ink, w, true, o.Title, true)
	v.aligned(x, y+56, 21, mutedInk, w, false, "Current preference   "+preferenceDisplay(o, o.Level), true)
	v.aligned(x, y+111, 31, accent, w, true, "Draft   "+preferenceDisplay(o, n), true)
	switch {
	case o.Toggle:
		v.toggle(x+16, y+165, n == 1)
		v.hit(x, y+150, 100, 61, choose(n == 1, "Less", "More"))
	case o.Choices != "":
		choices := strings.Split(o.Choices, "|")
		if len(choices) <= 6 {
			width := w / len(choices)
			for i := range choices {
				v.pageControl(x+i*width, y+151, width-6, preferenceDisplay(o, i), "value/"+strconv.Itoa(i), i == n)
			}
		} else {
			v.pageControl(x, y+151, 100, "-", choose(n > o.Min, "Less", ""), false)
			v.pageControl(x+116, y+151, 100, "+", choose(n < o.Max, "More", ""), false)
		}
	default:
		left, width := x+90, w-180
		v.pageControl(x, y+151, 72, "-", choose(n > o.Min, "Less", ""), false)
		v.pageControl(x+w-72, y+151, 72, "+", choose(n < o.Max, "More", ""), false)
		percent := 100 * (n - o.Min) / (o.Max - o.Min)
		v.progress(left, y+175, width, percent, accent)
		v.box(left+(width-1)*(n-o.Min)/(o.Max-o.Min)-13, y+168, 26, 26, 13, accent, 1, false)
		v.preferenceSlider = houseSlider{Rectangle: rect(left, y+150, width, 60), min: o.Min, steps: (o.Max - o.Min) / o.Step, step: o.Step}
		v.aligned(left, y+230, 16, mutedInk, width, false, o.Display(o.Min), true)
		v.text(left+width-23, y+230, 16, mutedInk, 62, false, o.Display(o.Max))
	}
	note := preferenceNote(o.Key)
	if o.Key == "brightness" {
		note = "The configured value is separate from measured screen brightness."
	}
	if o.Key == "word" || o.Key == "pipeline" {
		note = "The requested selection is sent to Home Assistant."
	}
	if note != "" {
		v.aligned(x, y+285, 19, mutedInk, w, false, note, true)
	}
	if u.Hint != "" {
		v.aligned(x, y+320, 19, accent, w, true, u.Hint, true)
	}
	v.pageControl(x, y+362, 140, "Cancel", "Cancel", false)
	valid := o.Valid(n) && o.Level != n
	v.pageControl(x+156, y+362, 150, "Apply", choose(valid, "Apply", ""), valid)
}

func (v *View) settingsBackground(layout recipe, portrait bool, variant int) {
	layers.Lock()
	defer layers.Unlock()
	src := layers.load(layerKey{layout: layout, field: settingsField, portrait: portrait, cards: variant})
	copy(v.Pix, src.Pix)
}

func preferenceDisplay(o Option, n int) string {
	value := o.Display(n)
	switch o.Key {
	case "after":
		if value == "Core" {
			return value
		}
		if value == "never" {
			return "Never"
		}
		if strings.HasSuffix(value, "m") {
			return strings.TrimSuffix(value, "m") + " min"
		}
		return strings.TrimSuffix(value, "s") + " sec"
	case "size":
		if value == "xlarge" {
			return "Extra large"
		}
		return strings.ToUpper(value[:1]) + value[1:]
	}
	return value
}
