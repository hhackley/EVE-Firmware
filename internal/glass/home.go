package glass

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Layout preferences choose among published native routes. Recheck the same
// application availability on dispatch, including after a capability change.
func (m Model) homeShortcuts() []symbol {
	list := make([]symbol, 0, 8)
	add := func(id string) {
		if len(list) >= 5 || !slices.Contains(favoritesApps, id) {
			return
		}
		for _, s := range list {
			if s.id == id {
				return
			}
		}
		for _, app := range applications {
			if app.id != id || !app.available(m) {
				continue
			}
			for _, s := range symbols {
				if s.id == id {
					switch id {
					case "media":
						s.label = "Music"
					case "house":
						s.label = "Smart home"
						s.tone = iris
					case "alarms":
						s.tone = pink
					case "clock":
						s.tone = iris
					}
					list = append(list, s)
					return
				}
			}
		}
	}
	for _, id := range m.House.Apps {
		if id != "" {
			add(id)
		}
	}
	for _, id := range []string{"house", "cameras", "intercom", "media", "weather", "timers", "alarms", "clock"} {
		add(id)
	}
	if m.Demo.Enabled && m.Day == nil {
		for _, s := range symbols {
			if len(list) < 5 && (s.id == "laundry" || s.id == "delivery") {
				list = append(list, s)
			}
		}
	}
	return append(list, symbol{"Conversation", "Conversation", blue}, symbol{"Settings", "Settings", steel}, symbol{"Apps", "All apps", iris})
}

func homeTile(i, n int, p bool) image.Rectangle {
	if !p {
		step := min(174, 1216/n)
		return rect((W-n*step)/2+i*step+6, 610, step-12, 144)
	}
	cols := n
	if n > 4 {
		cols = (n + 1) / 2
	}
	rows := (n + cols - 1) / cols
	row := i / cols
	count := min(cols, n-row*cols)
	return rect((H-count*186)/2+i%cols*186+7, choose(rows == 1, 1018, 1100)-(rows-row-1)*162, 172, 146)
}

func (v *View) primaryClock(m Model, now time.Time, x, y int) {
	cfg := m.Management.Config
	cfg.Zone = ""
	clock, date := clockText(cfg, now)
	if m.Day != nil {
		clock, date = m.localTime(now)
	}
	if pilotBuild && (m.Prefs.Native || m.Day == nil || m.Demo.Enabled) && m.Bulletins.Health == "" {
		v.captureClock(x, y)
	}
	if m.Page == "" {
		v.homeClock(x, y, clock, date)
	} else {
		v.drawClock(m.Portrait, x, y, clock, date)
	}
}

const homeInk = 0x333454

func (v *View) homeClock(x, y int, clock, date string) {
	digits, period, _ := strings.Cut(clock, " ")
	size := 90
	if period != "" {
		width := 0
		for _, r := range digits {
			width += int(widths[r-32])
		}
		width = width * size / 64
		v.text(x-42, y, size, homeInk, 310, false, digits)
		v.text(x+width/2+2, y+16, 45, homeInk, 80, false, period)
	} else {
		v.text(x, y, size, homeInk, 396, false, digits)
	}
	v.text(x, y+65, 27, homeInk, 406, false, date)
}

func (v *View) home(m Model, now time.Time, status string, level float64, shortcuts []symbol) {
	p := m.Portrait
	w := v.Rect.Dx()
	x, y := orbCenter(p)
	v.drawAssistant(m, status, now, level)
	v.icon(w-66, 54, homeInk, "Link")
	v.hit(w-98, 22, 64, 64, "System")
	v.icon(w-142, 54, homeInk, "Microphone")
	if m.Muted {
		v.line(w-158, 38, w-126, 70, 4, red)
	}
	v.hit(w-174, 22, 64, 64, "Microphone")
	n, _ := m.Tools.Inbox.pending("")
	hasUrgent := m.Day != nil && n.key != 0 && !n.acknowledged && !n.viewed && m.Phase == "" && n.kind == urgent
	if hasUrgent {
		v.urgentHome(m, n.title)
	}
	if m.bulletinTitle(now) == "" && (p || (!hasUrgent && m.bannerAt(now).key == 0)) {
		cy := choose(p, 137, 58)
		v.primaryClock(m, now, x, cy)
		if m.Day != nil {
			v.hit(x-198, cy-44, 396, 128, "clock")
		}
	}
	if m.Prefs.Native && m.Muted {
		switch {
		case m.Prefs.SwitchMuted:
			status = "Muted by switch"
		case !m.Known:
			status = "Mic unavailable"
		case !m.Prefs.AllowMic:
			status = "Muted in Settings"
		}
	}
	if status == "Follow-up listening" {
		status = "Follow-up window"
	}
	sy := y + choose(p, 224, 218)
	if m.Known && m.Voice && !m.Muted && status != "Success" {
		active := m.Phase != "" && m.Phase != "Error"
		v.well(rect(x-190, sy-32, 64, 64), 32, 0x9475f6, accent)
		if active {
			v.box(x-169, sy-11, 22, 22, 6, white, 1, false)
		} else {
			v.icon(x-158, sy, white, "Microphone")
		}
		v.text(x+36, sy, 32, homeInk, 300, false, status)
		v.hit(x-194, sy-38, 388, 76, "Talk")
	} else {
		v.text(x, sy, 32, homeInk, 404, false, status)
	}
	v.homeWeather(m)
	v.homeStatus(m)
	v.drawShortcuts(shortcuts, p)
}

func (v *View) drawShortcuts(shortcuts []symbol, p bool) {
	for i, s := range shortcuts {
		r := homeTile(i, len(shortcuts), p)
		cx, cy := r.Min.X+r.Dx()/2, r.Min.Y+53
		switch s.id {
		case "Conversation":
			v.well(rect(cx-36, cy-36, 72, 72), 24, wells[blue][0], wells[blue][1])
			v.icon(cx, cy, white, s.id)
		case "Apps":
			v.symbolAt(symbol{id: "everyday", tone: iris}, cx, cy, 72)
		case "media":
			v.symbolAt(symbol{id: "music", tone: pink}, cx, cy, 72)
		case "house":
			v.symbolAt(symbol{id: "Home", tone: iris}, cx, cy, 72)
		default:
			v.symbolAt(s, cx, cy, 72)
		}
		v.text(cx, r.Min.Y+115, 20, ink, r.Dx()-10, false, s.label)
		v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), s.id)
	}
}

func (v *View) homeWeather(m Model) {
	p := m.Portrait
	d := m.Day
	if _, count := m.Demo.pending(""); d == nil && count > 0 {
		v.ambient(m)
	} else {
		r := rect(40, 232, 374, 208)
		if p {
			r = rect(34, 700, 356, 202)
		}
		c := Conditions{}
		if d != nil {
			c = d.Weather
			v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), "weather")
		}
		v.box(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), 44, weatherWash(weatherField(c.Title)), .26, true)
		x, y := r.Min.X+32, r.Min.Y+60
		v.homeSky(r.Max.X-82, y+18, 3, c.Title)
		title := fallback(c.Title, "Unavailable")
		if title[0] >= 'a' && title[0] <= 'z' {
			title = strings.ToUpper(title[:1]) + title[1:]
		}
		v.aligned(x, y, 66, ink, 161, false, fallback(c.Temperature, "Weather"), true)
		v.aligned(x, y+57, 24, ink, 159, false, fallback(c.State, title), true)
		detail := ""
		if c.Feels != "" {
			detail = "Feels like " + c.Feels
		}
		if c.Humidity != "" {
			detail = strings.TrimSpace(detail + "     Humidity " + c.Humidity)
		}
		if detail != "" {
			v.aligned(x, y+105, 19, homeInk, r.Dx()-60, false, detail, true)
		}
	}
}
func (v *View) homeStatus(m Model) {
	p, d := m.Portrait, m.Day
	title, value, action := "EVE", fallback(string(m.Management.State), "Disabled"), "System"
	if houseEnabled(m) {
		title, value, action = choose(m.Prefs.Native, "Smart home", "Home / Lab"), m.House.Catalog.Status+" / "+strconv.Itoa(m.House.Catalog.Count)+" shared", "house"
		if key := m.House.Widgets[0]; key != "" {
			if card := m.widget(key); card.title != "" {
				title, value = card.title+choose(m.Prefs.Native, "", " / Lab"), card.value
			}
		}
	}
	type row struct{ icon, label, action string }
	var rows []row
	if d != nil && d.Count > 0 {
		t := d.Times[0]
		rows = append(rows, row{"timers", choose(t.Paused, "Paused", fallback(t.Name, "Timer")) + "  " + duration(t.Seconds), "timers"})
	} else if d != nil && d.Upcoming != "" {
		rows = append(rows, row{"alarms", "Alarm  " + d.Upcoming, "alarms"})
	}
	if m.Media.Active {
		rows = append(rows, row{"music", fallback(m.Media.Title, m.Media.Source), "media"})
	}
	r := rect(866, 269-len(rows)*36, 374, 134+len(rows)*72)
	if p {
		r = rect(410, 700, 356, 202)
	}
	v.cardGlass(r, 38)
	h := r.Dy() - len(rows)*choose(p, 64, 72)
	x, y := r.Min.X+24, r.Min.Y+h/2
	size := min(72, h-14)
	v.symbolAt(symbol{id: "Home", tone: iris}, x+36, y, size)
	v.aligned(x+92, y-17, 28, homeInk, r.Dx()-160, false, title, true)
	v.aligned(x+92, y+19, 20, homeInk, r.Dx()-160, false, value, true)
	v.line(r.Max.X-36, y-10, r.Max.X-26, y, 3, mutedInk)
	v.line(r.Max.X-26, y, r.Max.X-36, y+10, 3, mutedInk)
	v.hit(r.Min.X, r.Min.Y, r.Dx(), h, action)
	for i, item := range rows {
		dy := choose(p, 64, 72)
		top := r.Min.Y + h + i*dy
		v.box(x, top, r.Dx()-48, 2, 1, white, .65, false)
		v.symbolAt(symbol{id: item.icon, tone: choose(item.icon == "music", pink, orange)}, x+36, top+dy/2, 46)
		v.aligned(x+86, top+dy/2, 20, homeInk, r.Dx()-138, true, item.label, true)
		v.hit(r.Min.X, top, r.Dx(), dy, item.action)
	}
}
