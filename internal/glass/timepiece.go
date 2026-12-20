package glass

import (
	"fmt"
	"image"
	"math"
	"time"
)

func timePage(page string) bool { return page == "clock" || page == "alarms" || page == "timers" }

func (v *View) timeBackground(m Model) {
	layout := timeShell
	if m.Page == "clock" && m.Nav.route() == "" {
		layout = clockShell
	}
	rows := 0
	if m.Page == "timers" && m.Nav.route() == "" {
		rows = min(4, max(0, m.Day.Count-m.Nav.Offset))
	}
	key := layerKey{layout: layout, portrait: m.Portrait, field: dusk, cards: rows}
	if pilotBuild && v.pilotLayer(key) {
		return
	}
	layers.Lock()
	defer layers.Unlock()
	src := layers.load(key)
	copy(v.Pix, src.Pix)
}

// Only public geometry is shared. Names, clock hands and progress stay local.
func (c canvas) timeBase(layout recipe, rows int) {
	w, h := c.Rect.Dx(), c.Rect.Dy()
	if layout == timeShell {
		span := min(984, w-96)
		c.veil(rect((w-span)/2-22, 132+(h-H)/3, span+44, 615), 48)
		for i := range rows {
			c.panel((w-span)/2, 155+(h-H)/3+i*105, span, 92, 30)
		}
		return
	}
	if w == H {
		c.veil(rect(40, 140, 720, 244), 44)
		c.veil(rect(40, 404, 720, 282), 44)
		c.veil(rect(40, 706, 720, 260), 44)
		c.veil(rect(40, 986, 720, 252), 44)
	} else {
		c.veil(rect(48, 132, 766, 290), 44)
		c.veil(rect(834, 132, 398, 290), 44)
		c.veil(rect(48, 442, 688, 310), 44)
		c.veil(rect(756, 442, 476, 310), 44)
	}
	x, y := choose(w == H, 400, 1033), choose(w == H, 545, 277)
	c.panel(x-121, y-121, 242, 242, 121)
	for i := range 60 {
		a, b := polar(x, y, 110, float64(i)/60)
		u, v := polar(x, y, choose(i%5 == 0, 96, 105), float64(i)/60)
		c.line(a, b, u, v, choose(i%5 == 0, 4, 2), choose(i%5 == 0, ink, secondary))
	}
}
func polar(x, y, r int, turn float64) (int, int) {
	s, c := math.Sincos(turn * 2 * math.Pi)
	return x + int(math.Round(s*float64(r))), y - int(math.Round(c*float64(r)))
}
func (c canvas) progressRing(x, y, r int, t Countdown) {
	if t.Total <= 0 {
		return
	}
	portion := clip(float64(t.Seconds) / float64(t.Total))
	for j := -r; j <= r; j++ {
		for i := -r; i <= r; i++ {
			dist := i*i + j*j
			if dist > r*r || dist < (r-10)*(r-10) {
				continue
			}
			angle := math.Atan2(float64(i), float64(-j)) / (2 * math.Pi)
			if angle < 0 {
				angle++
			}
			color := col(white)
			if angle < portion {
				color = col(violet).mix(col(0xaf78ef), angle)
			}
			c.blend(x+i, y+j, color, clip(5-math.Abs(math.Sqrt(float64(dist))-float64(r-5))))
		}
	}
}

func (v *View) clockOverview(m Model, now time.Time) {
	d, p := m.Day, m.Portrait
	x, y := choose(p, 400, 431), choose(p, 216, 224)
	clock, date := m.localTime(now)
	v.text(x, y, 112, ink, 670, true, clock)
	v.text(x, y+80, 28, secondary, 670, false, date)
	v.button(x-110, y+98, 220, "Clock settings", "Clock settings")
	x, y = choose(p, 400, 1033), choose(p, 545, 277)
	if d.ClockValid && !now.IsZero() {
		minute := float64(now.Minute()) / 60
		u, b := polar(x, y, 62, (float64(now.Hour())+minute)/12)
		v.line(x, y, u, b, 9, ink)
		u, b = polar(x, y, 90, minute)
		v.line(x, y, u, b, 6, accent)
		v.box(x-9, y-9, 18, 18, 9, ink, 1, false)
	} else {
		v.text(x, y, 22, secondary, 180, true, "Waiting")
	}
	x, y = choose(p, 400, 392), choose(p, 706, 442)
	v.text(x-235, y+42, 26, ink, 190, true, "Timers")
	v.button(x+164, y+12, 152, "View timers", "show/timers")
	if d.Count == 0 {
		v.text(x, y+157, 25, secondary, 580, false, choose(d.Connected, "No timers running", "Home Assistant offline"))
	}
	n := min(3, d.Count)
	for i, t := range d.Times[:n] {
		cx, cy := x+(2*i+1-n)*108, y+choose(p, 160, 183)
		v.progressRing(cx, cy, 86, t)
		v.text(cx, cy-24, 17, secondary, 130, true, fallback(t.Name, "Timer"))
		v.text(cx, cy+6, 26, ink, 146, true, remainingText(t.Seconds))
		v.text(cx, cy+37, 16, accent, 130, true, t.status(d.Connected))
		v.hit(cx-96, cy-90, 192, 180, fmt.Sprintf("timer/%d", i))
	}
	x, y = choose(p, 400, 994), choose(p, 986, 442)
	v.text(x-147, y+42, 26, ink, 150, true, "Alarms")
	v.button(x+56, y+12, 156, "View alarms", "show/alarms")
	v.mark(x-160, y+148, "bell", accent)
	v.text(x+32, y+132, 29, ink, 354, true, choose(d.ClockValid, fallback(d.Upcoming, "No upcoming alarm"), "Waiting for clock"))
	v.text(x+32, y+177, 21, secondary, 350, false, d.NextName)
}
func remainingText(s int) string {
	if s < 3600 {
		return fmt.Sprintf("%02d:%02d", s/60, s%60)
	}
	return duration(s)
}
func (t Countdown) status(online bool) string {
	switch {
	case t.Failed:
		return "Action failed"
	case !online:
		return "Offline"
	case t.Paused:
		return "Paused"
	case t.Seconds == 0:
		return "Waiting"
	default:
		return "Running"
	}
}

// IgnoreCountdown permits coalescing second-only changes on routes without digits.
func (m Model) IgnoreCountdown() bool {
	return everydayPage(m.Page) || m.Page == "alarms" || m.Page == "clock" && m.Nav.Depth > 0 || m.Page == "timers" && m.Nav.route() == "New timer"
}

type TimeWidget struct {
	Digits, Progress image.Rectangle
	Timer            int
	ID               string
	Dial             image.Point
}

func (t TimeWidget) Read(m Model, now time.Time) (string, float64) {
	if m.Day == nil {
		return "", 0
	}
	if t.Timer == -1 {
		text, _ := m.localTime(now)
		return text, 0
	}
	if t.Timer < 0 || t.Timer >= m.Day.Count {
		return "", 0
	}
	item := m.Day.Times[t.Timer]
	if item.ID != t.ID {
		return "", 0
	}
	return remainingText(item.Seconds), clip(float64(item.Seconds) / float64(max(1, item.Total)))
}

func (v *View) TimeWidgets() []TimeWidget { return v.timeWidgets }
