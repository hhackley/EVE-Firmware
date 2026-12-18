package glass

import (
	"encoding/binary"
	"math"
	"time"
)

// The home shader runs under the layer lock. Keep its three translucent
// textures separately so motion never has to repeat the per-pixel shader.
const shellSide = 389

var shells [3][shellSide * shellSide]uint64
var shellsReady bool

// Three offset lobes with separate edge highlights and a shared spectral wash.
func (c canvas) orb(x, y, r int) {
	if pilotBuild {
		defer measureDraw("Orb")()
	}
	cache := r == 194 && !shellsReady
	roundness := 1.
	if r == 194 {
		roundness = .42
	}
	for j := -r; j <= r; j++ {
		if pilotBuild && j&7 == 0 && interrupted() {
			return
		}
		for i := -r; i <= r; i++ {
			u, v := float64(i)/float64(r), float64(j)/float64(r)
			a := c.at(x+i, y+j)
			tint := col(0x82acff).mix(col(0x574dea), glow((u+.18)*1.55, (v+.28)*1.8)).mix(col(0xff91ec), clip(.41+u*.65+v*.32))
			for k := range 3 {
				z := float64(k)
				p, q := (u+.018*z)/(1-.104*z), (v-.061*z)/(.89-.075*z)
				d := math.Sqrt(p*p + q*q)
				angle := math.Atan2(q, p)
				d -= .89 + roundness*(.038*math.Sin(3*angle+.45+z*2)+(.033+.018*z)*math.Cos(4*angle-.2-z*.43)+.033*math.Sin(2*angle+z*2))
				if d > .13 {
					continue
				}
				var pigment rgb
				alpha := 0.
				over := func(t rgb, f float64) {
					f = clip(f)
					pigment = pigment.mix(t, f)
					alpha += (1 - alpha) * f
				}
				over(col(0x8173ed), .09*glow(d/.09, 0))
				if d <= 0 {
					lit := clip(.54 + .5*math.Cos(angle*3+z*1.6))
					over(tint, (.29+.15*z)*clip(-d*10))
					over(col(0xff98fd), .56*glow((u-.63)*4, (v-.28)*2.4))
					over(col(0x7abaff), .44*glow((u+.6)*3, (v+.03)*2))
					over(col(white), .25*glow((u-.32)*3, (v+.64)*8)+.42*glow((u+.24)*3, (v-.72)*7))
					over(col(white), (.13+.27*lit)*glow(d/.16, 0)+.22*glow((v-.72)*4, 0)+(.08+.60*lit)*glow(d/.014, 0))
				}
				a = rgb{pigment.r + a.r*(1-alpha), pigment.g + a.g*(1-alpha), pigment.b + a.b*(1-alpha)}
				if cache {
					shells[k][(j+r)*shellSide+i+r] = uint64(pigment.r+.5) | uint64(pigment.g+.5)<<16 | uint64(pigment.b+.5)<<32 | uint64(255*alpha+.5)<<48
				}
			}
			c.put(x+i, y+j, a)
		}
	}
	if cache {
		shellsReady = true
	}
	if r < 60 {
		c.box(x-r/2, y-r/2, r, r, r/2, 0xe0e6ff, .86, false)
		return
	}
}

// Integer harmonics keep motion continuous across the two-minute wrap.
func orbPhase(now time.Time) float64 {
	return float64((now.UnixMilli()%120000+120000)%120000) * math.Pi / 60000
}

func orbLift(phase float64) int {
	return int(math.Round(3 * math.Sin(phase*19)))
}

// Each channel occupies a 16-bit lane so one fixed-point interpolation
// handles all four premultiplied channels without colour bleeding.
func shellMix(a, b, w uint64) uint64 {
	return ((a*(256-w) + b*w) >> 8) & 0x00ff00ff00ff00ff
}

func (v *View) movingShells(portrait bool, phase, drive, circulation, level float64) {
	if pilotBuild {
		defer measureDraw("Orb")()
	}
	x, y := orbCenter(portrait)
	lift := 3 * math.Sin(phase*19)
	bounds := AnimationBounds(portrait)
	for k := range shells {
		z := float64(k)
		t := phase*(11+4*z) + 2.1*z
		wave := phase*(17-3*z) + z
		// Stagger a shared orbit across the shells while thinking.
		orbit := phase*26 + 2.1*z
		cx := float64(x) + (6.5+3.5*z)*drive*math.Sin(t) + (7+2*z)*circulation*math.Sin(orbit)
		cy := float64(y) + lift + (4+2.5*z)*drive*math.Cos(t+.35*math.Sin(wave)) + (5+2*z)*circulation*math.Cos(orbit)
		scale := .956 + .018*z + (.022+.007*z)*drive*math.Sin(wave+.7) + (.042+.014*z)*level
		// Leave room for the soft halo even at peak playback excursion.
		scale = min(scale, (float64(bounds.Max.Y)-cy-4)/158, (cy-float64(bounds.Min.Y)-4)/158)
		for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
			if pilotBuild && py&7 == 0 && interrupted() {
				return
			}
			h := float64(py) - cy
			sy := int((194 + h/scale) * 256)
			if sy < 0 || sy >= (shellSide-1)*256 {
				continue
			}
			// Bend the centreline and vary the width along the lobe.
			mid := cx + (5+1.25*z)*drive*math.Sin(h*.027+wave)
			width := scale + (.028+.01*z)*drive*math.Sin(h*.032-t)
			// Ease into the width limit so a swell cannot crease the rim.
			limit := (OrbWidth/2 - 4 - math.Abs(mid-float64(x))) / (179 - 14*z)
			const soft = .08
			overlap := max(0, soft-math.Abs(width-limit))
			width = min(width, limit) - overlap*overlap/(4*soft)
			pad := max(0, 124-py)
			left := max(bounds.Min.X+pad, int(math.Ceil(mid-194*width)))
			right := min(bounds.Max.X-pad, int(math.Ceil(mid+194*width)))
			at := v.PixOffset(left, py)
			dst := v.Pix[at : at+4*(right-left)]
			row := shells[k][(sy>>8)*shellSide:]
			fy := uint64(sy & 255)
			step := int(65536 / width)
			sx := int((194 + (float64(left)-mid)/width) * 65536)
			for ; len(dst) > 0; dst, sx = dst[4:], sx+step {
				i := sx >> 16
				fx := uint64(sx >> 8 & 255)
				top := shellMix(row[i], row[i+1], fx)
				bottom := shellMix(row[i+shellSide], row[i+shellSide+1], fx)
				src := shellMix(top, bottom, fy)
				if src == 0 {
					continue
				}
				bg := uint64(binary.LittleEndian.Uint32(dst))
				bg = (bg & 255) | (bg&0xff00)<<8 | (bg&0xff0000)<<16
				out := src + shellMix(0, bg, 256-(src>>48))
				dst[0], dst[1], dst[2] = byte(out), byte(out>>16), byte(out>>32)
			}
		}
	}
}

// Two soft pools of ice blue and rose drift behind the ribbons. Reuse the
// eased ribbon height to turn the slow idle drift into a wider circulation.
func (c canvas) orbFill(x, y int, phase, height, level float64) {
	energy := clip((height - 16) / 23)
	angle := phase*9 + .55*math.Sin(phase*5)
	mix := func(v byte, target, weight int) byte {
		return byte(int(v) + ((target-int(v))*weight+32768)>>16)
	}
	for k, tint := range [...][3]int{{145, 226, 255}, {255, 180, 238}} {
		a := angle + float64(k)*(math.Pi+.38*math.Sin(phase*13))
		dx := (1-2*float64(k))*34*(1-energy) + (21+29*energy)*math.Cos(a)
		cx := x - int(math.Round(dx))
		cy := y + int(math.Round((30+13*energy)*math.Sin(a)))
		const radius = 86
		strength := (44 + 18*energy + 40*level) * 256 / sq(radius*radius)
		for j := -radius + 1; j < radius; j++ {
			width := radius*radius - j*j
			half := int(math.Sqrt(float64(width)))
			at := c.PixOffset(cx-half, cy+j)
			row := c.Pix[at : at+4*(2*half+1)]
			for i := -half; i <= half; i++ {
				// Quadratic falloff reaches zero smoothly at the edge.
				w := int(strength * sq(float64(width-i*i)))
				row[0] = mix(row[0], tint[0], w)
				row[1] = mix(row[1], tint[1], w)
				row[2] = mix(row[2], tint[2], w)
				row = row[4:]
			}
		}
	}
}

// Only harmless geometry eases. Audio, icons and labels switch immediately.
type orbMotion struct {
	at            time.Time
	start, target float64
}

func (o *orbMotion) amplitude(now time.Time, target float64) float64 {
	if o.at.IsZero() || now.Before(o.at) {
		*o = orbMotion{now, target, target}
	}
	f := clip(now.Sub(o.at).Seconds() / .42)
	value := o.start + (o.target-o.start)*f*f*(3-2*f)
	if o.target != target {
		*o = orbMotion{now, value, target}
	}
	return value
}

func (v *View) activity(state string, m Model, now time.Time, level float64) {
	c := v.canvas
	x, y := orbCenter(m.Portrait)
	frame, rate := m.Frame(now), m.rate()
	// Common 120 s timebase survives cadence changes and the short scheduler wrap.
	phase := 0.
	moving := m.FrameActive() && state != "Success"
	if moving {
		phase = orbPhase(now)
		y += orbLift(phase)
	} else {
		v.motion = orbMotion{}
	}
	if !moving || state != "Listening" && state != "Speaking" || !(level > 0) {
		level = 0
	}
	level = clip(level)
	target := 16.
	drive, circulation := 1., 0.
	switch state {
	case "Thinking":
		target = 39
		drive, circulation = 1.32, 1
	case "Listening":
		target = 23
		drive = 1.18
	case "Speaking":
		target = 30
		drive = 1.62
	case "Replying", "Follow-up listening":
		target = 20
		drive = 1.08
	}
	height := v.motion.amplitude(now, target)
	// Ease in decorative paths while keeping the state symbol immediate.
	reveal := 1.
	if v.motion.start != target {
		reveal = clip((height - v.motion.start) / (target - v.motion.start))
	}
	if !moving {
		v.motion = orbMotion{}
		v.shellDrive, v.circulation = orbMotion{}, orbMotion{}
	} else {
		drive = v.shellDrive.amplitude(now, drive)
		circulation = v.circulation.amplitude(now, circulation)
		// Apply the already-smoothed envelope directly, without retaining audio.
		pulse := level
		if state == "Listening" {
			pulse *= .45
		}
		v.movingShells(m.Portrait, phase, drive+.72*pulse, circulation, pulse)
		c.orbFill(x, y, phase, height, level)
	}
	breath := math.Sin(phase * 17)
	flow := phase*21 + .38*math.Sin(phase*11)
	wavePhase := phase * 29
	ribbon := func() {
		// The supplied envelope already has attack and release. Never retain it.
		voice := 0.
		if state == "Speaking" {
			voice = level
		}
		span := 92 + int(math.Round(4*breath+12*level+10*voice))
		dx, dy := 3*math.Sin(phase*9), 4*math.Sin(phase*13)
		tint := col(0xd5e5fa).mix(col(0xf5c5e8), .5+.5*math.Sin(phase*7))
		for k := range 3 {
			z := float64(k)
			tone := col(white).mix(tint, z*.43)
			swell := math.Sin(wavePhase + z*1.8)
			amp := height + 3*breath + 18*level + voice*(26+8*swell)
			lag := flow + z*.91 + .24*swell
			for i := -span; i <= span; i++ {
				u := float64(i) / float64(span)
				taper := 1 - u*u
				curl := math.Sin(wavePhase - u*3 + z)
				h := dy + taper*(amp*math.Sin(lag+u*(4+voice)+.32*curl)+(6+7*voice)*curl)
				a := (.81 - .16*z + .06*breath + .13*level) * min(1, taper*5)
				row := int(math.Floor(h))
				for j := -5; j <= 5; j++ {
					d := math.Abs(float64(row+j) - h)
					c.blend(x+i+int(math.Round(dx)), y+row+j, tone, a*(.8*clip(2+.8*level-d)+.2*clip(1-d/5)))
				}
			}
		}
	}
	phase *= 31
	path := func(cx, cy, ra, rb, tilt float64, n int, opacity float64) {
		co, si := math.Cos(tilt), math.Sin(tilt)
		steps := 480
		if rate == 4 {
			steps = 320
		}
		for k := range steps {
			t := float64(k) * 2 * math.Pi / float64(steps)
			p, q := ra*math.Cos(t), rb*math.Sin(t)
			c.box(x+int(cx+p*co-q*si)-2, y+int(cy+p*si+q*co)-2, 4, 4, 2, n, opacity, false)
		}
	}
	line := func(a, b, d, e, w, n int) { c.line(x+a, y+b, x+d, y+e, w, n) }
	switch state {
	case "Follow-up listening":
		ribbon()
		path(0, 0, 95, 46, -.5, white, .45)
		c.box(x+int(83*math.Cos(phase)+22*math.Sin(phase))-6, y+int(-45*math.Cos(phase)+40*math.Sin(phase))-6, 12, 12, 6, white, 1, false)
	case "Listening":
		ribbon()
		for k := range 2 {
			f := math.Mod(flow/math.Pi+float64(k)/2, 1)
			pulse := math.Sin(math.Pi * f)
			radius := 34 + 60*f + 13*level*pulse
			path(0, 0, radius, radius*(.94+.035*breath), flow, white, reveal*(.26+.38*level)*pulse*pulse)
		}
		c.box(x-10, y-25, 20, 34, 10, white, 1, false)
		line(-18, 2, -10, 16, 4, white)
		line(-10, 16, 10, 16, 4, white)
		line(10, 16, 18, 2, 4, white)
		line(0, 16, 0, 26, 4, white)
	case "Thinking":
		ribbon()
		for k := range 3 {
			a := flow + float64(k)*math.Pi*2/3
			drift := math.Sin(a + wavePhase)
			tilt := a + .16*drift
			radius := 89 + 5*drift
			path(0, 0, radius, 53+8*math.Cos(a), tilt, white, reveal*(.17+.05*drift))
			r := 5 + int(math.Round(drift))
			c.box(x+int(math.Round(radius*math.Cos(tilt)))-r, y+int(math.Round(radius*math.Sin(tilt)))-r, 2*r, 2*r, r, white, .94*reveal, false)
		}
		c.box(x-19, y-19, 38, 38, 19, white, .9, false)
	case "Starting", "Replying":
		ribbon()
		for i := range 3 {
			r := 10 + int(4*math.Sin(phase-float64(i)))
			c.box(x+(i-1)*44-r, y-r, 2*r, 2*r, r, white, .92, false)
		}
	case "Speaking":
		ribbon()
	case "Confirm on a private device":
		for k := range 4 {
			p := []int{0, -78, 78, 0, 0, 78, -78, 0, 0, -78}
			line(p[k*2], p[k*2+1], p[k*2+2], p[k*2+3], 6, white)
		}
		c.text(x, y, 67, amber, 100, true, "?")
	case "Success":
		f := min(1, float64(frame)/float64(rate)/1.2)
		path(0, 0, 64+42*f, 64+42*f, 0, green, .55*(1-f))
		line(-48, 0, -14, 33, 14, white)
		line(-14, 33, 50, -40, 14, white)
	case "Please try again":
		path(0, 0, 67, 67, 0, white, .8)
		c.text(x, y, 84, red, 100, true, "!")
	case "Microphone muted":
		c.box(x-17, y-49, 34, 64, 17, secondary, 1, false)
		line(-34, 0, -25, 24, 7, secondary)
		line(-25, 24, 0, 33, 7, secondary)
		line(0, 33, 25, 24, 7, secondary)
		line(25, 24, 34, 0, 7, secondary)
		line(0, 33, 0, 53, 7, secondary)
		line(-50, -53, 50, 53, 16, white)
		line(-50, -53, 50, 53, 9, red)
	case "Voice unavailable":
		// Leave the glass clear. The caption reports readiness.
		return
	case "Offline":
		path(-41, 0, 40, 27, -.6, secondary, .35)
		path(41, 0, 40, 27, -.6, secondary, .35)
		line(-24, 51, 24, -51, 16, white)
		line(-24, 51, 24, -51, 6, secondary)
	default:
		ribbon()
	}
}
