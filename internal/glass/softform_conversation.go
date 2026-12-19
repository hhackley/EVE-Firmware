//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"time"
)

func (s *softScene) conversation(v *View, now time.Time) {
	m := s.m
	portrait := m.Portrait
	ready := m.Voice && m.Known && !m.Muted
	active := ready && m.Phase != ""
	orb := rect(40, 138, 364, 341)
	if portrait {
		orb = rect(209, 124, 382, 358)
	}
	voice := rect(32, 552, 1216, 128)
	if portrait {
		voice = rect(28, 998, 744, 148)
	}
	if active {
		orb, voice = rect(37, 124, 330, 309), rect(396, 576, 852, 104)
		if portrait {
			orb, voice = rect(242, 108, 316, 296), rect(28, 1004, 744, 142)
		}
	}
	s.livingOrb(v, orb, now)

	micState := "Microphone ready"
	switch {
	case m.Prefs.SwitchMuted:
		micState = "Physical switch muted"
	case !m.Known:
		micState = "Microphone unconfirmed"
	case m.Muted:
		micState = "Microphone muted"
	case !m.Voice:
		micState = "Voice unavailable"
	}

	if active {
		exchange := rect(396, 108, 852, 444)
		if portrait {
			exchange = rect(28, 432, 744, 548)
		}
		s.exchange(exchange)
		if !portrait {
			s.layer(rect(32, 468, 340, 212), micState, func(v *View) {
				softCard(v, v.Rect, softSkyBlue)
				softArt(v, "Microphone", 93, 525, 76)
				label(v, 142, 523, 28, 202, true, false, softInk, "Voice status")
				softLines(v, 54, 576, 23, 292, softNav, micState)
				softChip(v, rect(54, 607, 286, 50), "Microphone details", "Microphone", 21, false)
			})
		}
	} else {
		welcome, shortcuts := rect(436, 108, 812, 170), rect(436, 300, 812, 228)
		if portrait {
			welcome, shortcuts = rect(28, 522, 744, 158), rect(28, 704, 744, 270)
		}
		s.layer(welcome, nil, func(v *View) {
			softCard(v, welcome, softPeach)
			x, y := welcome.Min.X+28, welcome.Min.Y
			label(v, x, y+57, 48, welcome.Dx()-56, true, false, softInk, "Hi, I’m EVE.")
			label(v, x, y+112, 25, welcome.Dx()-56, false, false, softInk, "Ask a question or tell me what you need.")
		})
		s.conversationShortcuts(shortcuts)
	}

	button := "Tap to talk"
	if active {
		button = choose(m.Phase == "Error", "Try again", "Stop voice")
	}
	title, note := micState, "Speak and listen on this terminal."
	if !ready {
		note = "Open mic details to check."
	} else if active {
		note = "Stop voice to end this exchange."
		if m.Phase == "Error" {
			note = "Tap Try again to start a new request."
		}
		if !portrait {
			title = "Voice controls"
		}
	}
	s.layer(voice, struct {
		ready               bool
		button, title, note string
	}{ready, button, title, note}, func(v *View) {
		softCard(v, voice, softMint)
		x, y := voice.Min.X, voice.Min.Y+voice.Dy()/2-3
		softArt(v, "Microphone", x+63, y, choose(portrait, 89, 76))
		label(v, x+119, y-15, 30, voice.Dx()-370, true, false, softInk, title)
		label(v, x+119, y+19, 21, voice.Dx()-370, false, false, softNav, note)
		right := rect(voice.Max.X-231, y-29, 204, 58)
		if ready {
			softChip(v, right, button, "Talk", 24, true)
		} else {
			softChip(v, right, "Mic details", "Microphone", 22, false)
		}
	})
}

func (s *softScene) conversationShortcuts(r image.Rectangle) {
	if s.m.Day == nil {
		return
	}
	links := softLinks(s.m, []string{"weather", "timers", "alarms"})
	s.layer(r, linkKey(links), func(v *View) {
		x, y := r.Min.X, r.Min.Y
		label(v, x, y+22, 33, r.Dx(), true, false, softInk, "Quick actions")
		step := (r.Dx() + 16) / len(links)
		for i, l := range links {
			card := rect(x+i*step, y+63, step-16, r.Dy()-63)
			softCard(v, card, swatch(l.id))
			cx := card.Min.X + card.Dx()/2
			softArt(v, l.id, cx, card.Min.Y+card.Dy()*2/5, 96)
			label(v, cx, card.Max.Y-38, 28, card.Dx()-28, true, true, softInk, l.name)
			v.hit(card.Min.X, card.Min.Y, card.Dx(), card.Dy(), l.action)
		}
	})
}

func (s *softScene) exchange(r image.Rectangle) {
	s.layer(r, nil, func(v *View) {
		softCard(v, r, softLavender)
		label(v, r.Min.X+26, r.Min.Y+45, 34, r.Dx()-52, true, false, softInk, "Current exchange")
	})
	phase, note, icon := s.m.Phase, "Speak into the microphone when you’re ready.", "Microphone"
	switch phase {
	case "Thinking":
		note, icon = "EVE is preparing a spoken reply.", "Conversation"
	case "Speaking", "Replying":
		note, icon = "Listen for EVE’s reply through this terminal’s speaker.", "media"
	case "Follow-up listening":
		note = "You can speak again without tapping the microphone."
	case "Error":
		phase, note, icon = "Please try again", "The voice exchange could not finish.", "Conversation"
	case "Confirm on a private device":
		note, icon = "Finish the confirmation on your private device.", "Conversation"
	}
	panel := rect(r.Min.X+26, r.Min.Y+91, r.Dx()-52, r.Dy()-118)
	s.layer(panel, [3]string{phase, note, icon}, func(v *View) {
		softCard(v, panel, softPeach)
		cx, cy := panel.Min.X+panel.Dx()/2, panel.Min.Y+panel.Dy()/2
		softArt(v, icon, cx, cy-65, 106)
		label(v, cx, cy+24, 44, panel.Dx()-52, true, true, softInk, phase)
		label(v, cx, cy+86, 24, panel.Dx()-52, false, true, softInk, note)
	})
}
