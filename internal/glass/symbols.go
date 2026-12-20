package glass

import "math"

// Original monochrome drawings on a 32-unit grid. Names identify artwork,
// never permissions or dispatch targets. Provider symbols are generic.
type symbol struct {
	id, label string
	tone      int
}

const (
	iris = iota
	blue
	aqua
	pink
	orange
	steel
	mint
)

var wells = [...][2]int{
	{0xbf9aff, 0x6b42d9}, {0x91d6ff, 0x3664d7}, {0x75e4de, 0x138baf},
	{0xffa8da, 0xc13c96}, {0xffca79, 0xe96a30}, {0xacbddb, 0x52678e}, {0x76dfc9, 0x1e9573},
}
var symbols = [...]symbol{
	{"Home", "Home", iris}, {"cameras", "Cameras", blue}, {"intercom", "Intercom", aqua}, {"music", "Music", pink},
	{"weather", "Weather", blue}, {"timers", "Timers", orange}, {"Settings", "Settings", steel}, {"admin", "Administration", iris},
	{"diagnostics", "Diagnostics", iris}, {"everyday", "Everyday apps", blue}, {"house", "Smart home", mint}, {"media", "Media", pink},
	{"clock", "Clock", orange}, {"alarms", "Alarms", orange}, {"litter", "Litter-Robot", iris}, {"lights", "Lighting", orange},
	{"climate", "Climate", aqua}, {"laundry", "Laundry", blue}, {"delivery", "Deliveries", orange}, {"reminders", "Reminders", pink},
	{"calendar", "Agenda", blue}, {"calendar-view", "Calendar", mint}, {"browser", "Reader", steel}, {"recipes", "Recipes", pink}, {"research", "Research", steel}, {"Notifications", "Notifications", iris}, {"YouTube", "YouTube", pink},
	{"YouTube TV", "YouTube TV", blue}, {"Plex", "Plex", orange}, {"Jellyfin", "Jellyfin", iris}, {"Twitch", "Twitch", aqua},
	{"memory", "Memory", iris},
}

func (c canvas) ring(x, y, r, weight, color int) {
	for j := -r - 1; j <= r+1; j++ {
		for i := -r - 1; i <= r+1; i++ {
			d := math.Abs(math.Sqrt(float64(i*i+j*j)) - float64(r))
			if a := (float64(weight)+1)/2 - d; a > 0 {
				c.blend(x+i, y+j, col(color), a)
			}
		}
	}
}
func (c canvas) symbolAt(s symbol, x, y, size int) {
	t := wells[s.tone]
	c.well(rect(x-size/2, y-size/2, size, size), size/3, t[0], t[1])
	unit := func(i int) int { return int(math.Round(float64(i*size) / 56)) }
	u := func(i int) int { return x + unit(i-16) }
	v := func(i int) int { return y + unit(i-16) }
	stroke := max(2, unit(3))
	path := func(a ...int) {
		for i := 2; i < len(a); i += 2 {
			c.line(u(a[i-2]), v(a[i-1]), u(a[i]), v(a[i+1]), stroke, white)
		}
	}
	dot := func(a, b, r int) { d := unit(r); c.box(u(a)-d, v(b)-d, 2*d, 2*d, d, white, 1, false) }
	circle := func(a, b, r int) { c.ring(u(a), v(b), unit(r), stroke, white) }
	switch s.id {
	case "sofa":
		path(3, 13, 7, 13, 7, 20, 25, 20, 25, 13, 29, 13, 29, 25, 3, 25, 3, 13)
		path(7, 13, 7, 6, 25, 6, 25, 13)
		path(7, 25, 7, 28)
		path(25, 25, 25, 28)
	case "pot":
		path(2, 12, 30, 12)
		path(6, 12, 6, 26, 26, 26, 26, 12)
		path(7, 8, 25, 8)
		path(13, 5, 19, 5)
	case "bed":
		path(2, 6, 2, 26)
		path(2, 21, 30, 21, 30, 26)
		path(3, 16, 29, 16, 29, 21)
		path(6, 13, 12, 13)
	case "display":
		path(2, 5, 30, 5, 30, 23, 2, 23, 2, 5)
		path(16, 23, 16, 28)
		path(9, 28, 23, 28)
	case "broadcast":
		path(3, 11, 12, 11, 28, 4, 28, 25, 12, 19, 3, 19, 3, 11)
		path(9, 19, 12, 28, 17, 28, 14, 20)
	case "Home":
		path(2, 15, 16, 3, 30, 15)
		path(6, 13, 6, 27, 13, 27, 13, 19, 19, 19, 19, 27, 26, 27, 26, 13)
	case "cameras":
		path(3, 8, 20, 8, 20, 24, 3, 24, 3, 8)
		path(20, 14, 29, 9, 29, 23, 20, 18)
	case "intercom":
		for i, h := range []int{3, 8, 13, 7, 3} {
			path(4+i*6, 16-h, 4+i*6, 16+h)
		}
	case "music":
		path(10, 23, 10, 8, 26, 4, 26, 20)
		dot(7, 24, 5)
		dot(23, 21, 5)
	case "weather":
		circle(21, 10, 6)
		dot(8, 20, 6)
		dot(15, 17, 8)
		dot(23, 21, 5)
		path(8, 24, 23, 24)
	case "timers":
		circle(16, 18, 11)
		path(16, 18, 16, 11)
		path(12, 2, 20, 2)
		path(16, 2, 16, 6)
		path(25, 9, 28, 6)
	case "Settings":
		circle(16, 16, 10)
		circle(16, 16, 4)
		for i := range 8 {
			a := float64(i) * math.Pi / 4
			dot(16+int(12*math.Cos(a)), 16+int(12*math.Sin(a)), 3)
		}
	case "speaker":
		path(2, 12, 8, 12, 15, 5, 15, 27, 8, 20, 2, 20, 2, 12)
		path(21, 11, 24, 14, 24, 18, 21, 21)
		path(25, 7, 30, 12, 30, 20, 25, 25)
	case "lock":
		path(9, 13, 9, 8, 12, 4, 20, 4, 23, 8, 23, 13)
		path(5, 13, 27, 13, 27, 28, 5, 28, 5, 13)
		dot(16, 20, 2)
	case "sparkle":
		path(16, 2, 20, 12, 30, 16, 20, 20, 16, 30, 12, 20, 2, 16, 12, 12, 16, 2)
	case "accessibility":
		dot(16, 5, 3)
		path(4, 12, 16, 14, 28, 12)
		path(16, 14, 16, 20, 9, 30)
		path(16, 20, 23, 30)
	case "admin":
		path(5, 7, 16, 3, 27, 7, 26, 19, 22, 25, 16, 29, 10, 25, 6, 19, 5, 7)
		path(11, 15, 15, 19, 22, 12)
	case "diagnostics":
		path(2, 17, 8, 17, 12, 4, 18, 28, 22, 13, 25, 17, 30, 17)
	case "everyday":
		for _, a := range []int{8, 23} {
			for _, b := range []int{8, 23} {
				c.box(u(a)-unit(5), v(b)-unit(5), unit(10), unit(10), unit(3), white, 1, false)
			}
		}
	case "house":
		path(3, 13, 16, 3, 29, 13)
		path(16, 12, 16, 21, 7, 21, 7, 27)
		path(16, 21, 25, 21, 25, 27)
		dot(7, 27, 3)
		dot(25, 27, 3)
		dot(16, 13, 3)
	case "media":
		path(4, 5, 28, 5, 28, 24, 4, 24, 4, 5)
		path(13, 10, 20, 15, 13, 19, 13, 10)
		path(11, 29, 21, 29)
	case "clock":
		circle(16, 16, 13)
		path(16, 7, 16, 16, 23, 20)
	case "alarms":
		circle(16, 18, 10)
		path(16, 12, 16, 18, 11, 18)
		path(3, 9, 9, 3)
		path(23, 3, 29, 9)
		path(9, 26, 6, 29)
		path(23, 26, 26, 29)
	case "litter":
		path(4, 6, 11, 11, 21, 11, 28, 6, 28, 20, 23, 26, 9, 26, 4, 20, 4, 6)
		dot(11, 17, 2)
		dot(21, 17, 2)
		dot(16, 22, 2)
	case "lights":
		circle(16, 12, 9)
		path(12, 24, 20, 24)
		path(14, 29, 18, 29)
	case "climate":
		circle(16, 23, 6)
		path(12, 18, 12, 6, 16, 3, 20, 6, 20, 18)
		path(16, 13, 16, 23)
		path(25, 8, 28, 8)
		path(25, 14, 28, 14)
	case "laundry":
		path(5, 3, 27, 3, 27, 29, 5, 29, 5, 3)
		circle(16, 18, 7)
		dot(10, 7, 2)
	case "delivery":
		path(3, 9, 16, 3, 29, 9, 29, 23, 16, 29, 3, 23, 3, 9, 16, 15, 29, 9)
		path(16, 15, 16, 29)
	case "reminders":
		for i := range 3 {
			y := 7 + i*9
			path(4, y, 6, y+2, 10, y-3)
			path(15, y, 28, y)
		}
	case "recipes":
		path(16, 8, 12, 5, 4, 5, 4, 25, 12, 25, 16, 28, 20, 25, 28, 25, 28, 5, 20, 5, 16, 8, 16, 28)
		path(8, 12, 12, 12)
		path(20, 12, 24, 12)
	case "browser":
		path(6, 3, 21, 3, 27, 9, 27, 29, 6, 29, 6, 3)
		path(21, 3, 21, 9, 27, 9)
		path(11, 15, 22, 15)
		path(11, 21, 22, 21)
	case "memory":
		path(7, 4, 25, 4, 25, 28, 7, 28, 7, 4)
		path(12, 4, 12, 28)
		path(17, 11, 21, 11)
		path(17, 18, 21, 18)
	case "calendar", "calendar-view":
		path(4, 7, 28, 7, 28, 28, 4, 28, 4, 7)
		path(4, 13, 28, 13)
		path(10, 3, 10, 9)
		path(22, 3, 22, 9)
		dot(11, 20, 3)
	case "research":
		circle(13, 13, 10)
		path(20, 20, 29, 29)
	case "Notifications":
		path(4, 23, 8, 18, 8, 12, 11, 7, 16, 5, 21, 7, 24, 12, 24, 18, 28, 23, 4, 23)
		dot(16, 28, 2)
		dot(16, 4, 2)
	case "YouTube":
		path(8, 4, 27, 16, 8, 28, 8, 4)
	case "YouTube TV":
		path(3, 10, 29, 10, 29, 27, 3, 27, 3, 10)
		path(9, 3, 16, 10, 23, 3)
		path(12, 18, 20, 18)
	case "Plex":
		path(3, 5, 28, 5, 28, 27, 3, 27, 3, 5)
		for _, i := range []int{9, 16, 23} {
			path(i, 5, i, 11)
			path(i, 21, i, 27)
		}
	case "Jellyfin":
		path(3, 10, 16, 3, 29, 10, 16, 17, 3, 10)
		path(3, 16, 16, 23, 29, 16)
		path(3, 22, 16, 29, 29, 22)
	case "Twitch":
		path(4, 5, 28, 5, 28, 23, 15, 23, 9, 29, 9, 23, 4, 23, 4, 5)
		path(12, 11, 12, 17)
		path(20, 11, 20, 17)
	default:
		circle(16, 16, 12)
		dot(16, 16, 3)
	}
}
