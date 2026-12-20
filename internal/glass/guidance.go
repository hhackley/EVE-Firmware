package glass

import "image"

type guideStep struct {
	icon, title, first, second string
}

var administrationGuide = [...]guideStep{
	{"display", "1. Return to original LANovo", "Use the terminal's native drawer and open Settings.", "LANovo owns all administrative operations."},
	{"admin", "2. Follow the device PIN policy", "LANovo prompts when the operation requires a PIN.", "Glass retains no administrator session."},
	{"clock", "Recovery is independent", "Use the native recovery path and the approved", "same-device procedure if Glass is unavailable."},
}

var recoveryGuide = [...]guideStep{
	{"display", "1. Return to original LANovo", "Use the original interface for native recovery access.", "Recovery remains available independently of EVE Glass."},
	{"admin", "2. Contact the terminal administrator", "Give the operator access to this terminal.", "LANovo applies its existing local access policy."},
	{"clock", "3. Follow the approved procedure", "The operator verifies the recovery materials", "for this same terminal before proceeding."},
}

var kitchenSupportGuide = [...]guideStep{
	{"display", "Verify terminal status", "Diagnostics shows local connectivity and hardware.", "Use Settings for available device preferences."},
	{"admin", "Contact the administrator", "Use the existing Core operator process", "for updates and enrollment changes."},
	{"clock", "Follow the recovery guide", "The administrator verifies recovery materials", "for this terminal before proceeding."},
}

func guideGeometry(portrait bool) (hero, instructions image.Rectangle) {
	if portrait {
		return rect(34, 125, 732, 326), rect(34, 471, 732, 700)
	}
	return rect(34, 128, 450, 618), rect(505, 128, 741, 618)
}

func (c canvas) guidanceBase(portrait, recovery, kitchen bool) {
	hero, content := guideGeometry(portrait)
	c.veil(hero, 37)
	c.veil(content, 37)

	label, badge := "Administration", "Original LANovo"
	head, first, second := "Manage this terminal", "Administrative tools live in the original", "LANovo interface."
	steps := administrationGuide
	if recovery {
		label, badge = "Recovery", "Public guide"
		head, first, second = "Recover this terminal", "Use original LANovo and the approved", "procedure for this same terminal."
		steps = recoveryGuide
	}
	if kitchen {
		badge = "Administrator access"
		first, second = "Contact the Core administrator for", "enrollment, updates and recovery."
		steps = kitchenSupportGuide
	}
	x, y, w := hero.Min.X+36, hero.Min.Y+45, hero.Dx()-72
	c.symbolAt(symbol{"admin", label, iris}, x+37, y+39, 74)
	c.aligned(x, y+112, 18, accent, w, true, badge, true)
	c.aligned(x, y+160, 37, ink, w, true, head, true)
	c.aligned(x, y+216, 20, mutedInk, w, false, first, true)
	c.aligned(x, y+244, 20, mutedInk, w, false, second, true)
	if !portrait {
		note1, note2 := "Approve each protected action", "in original LANovo."
		if recovery {
			note1, note2 = "A terminal administrator performs", "protected recovery operations."
		}
		if kitchen {
			note1, note2 = "Protected operations require", "administrator access on Core."
		}
		c.line(x, y+333, x+w, y+333, 1, lavender)
		c.aligned(x, y+382, 21, ink, w, true, note1, true)
		c.aligned(x, y+411, 21, ink, w, true, note2, true)
	}
	x, y, w = content.Min.X+30, content.Min.Y+44, content.Dx()-60
	c.aligned(x, y, 29, ink, w, true, choose(recovery, "Before recovery", choose(kitchen, "Terminal support", "Using native Settings")), true)
	pitch := choose(portrait, 159, 148)
	for i, step := range steps {
		top := y + 46 + i*pitch
		c.symbolAt(symbol{step.icon, step.title, steel}, x+24, top+26, 47)
		c.aligned(x+63, top+18, 23, ink, w-70, true, step.title, true)
		c.aligned(x+63, top+58, 20, mutedInk, w-70, false, step.first, true)
		c.aligned(x+63, top+86, 20, mutedInk, w-70, false, step.second, true)
		if i+1 < len(steps) {
			c.line(x, top+111, x+w, top+111, 1, lavender)
		}
	}
	if portrait {
		note := "Each protected action requires its own native approval."
		if recovery {
			note = "A terminal administrator performs protected recovery operations."
		}
		if kitchen {
			note = "Kitchen updates are delivered by the Core administrator."
		}
		c.aligned(x, y+596, 20, ink, w, true, note, true)
	}
}
