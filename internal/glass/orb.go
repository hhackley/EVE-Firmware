package glass

import "math"

// Three offset lobes with separate edge highlights and a shared spectral wash.
func (c canvas) orb(x, y, r int) {
	roundness := 1.
	if r == 194 {
		roundness = .42
	}
	for j := -r; j <= r; j++ {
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
				a = a.mix(col(0x8173ed), .09*glow(d/.09, 0))
				if d > 0 {
					continue
				}
				lit := clip(.54 + .5*math.Cos(angle*3+z*1.6))
				a = a.mix(tint, (.29+.15*z)*clip(-d*10))
				a = a.mix(col(0xff98fd), .56*glow((u-.63)*4, (v-.28)*2.4))
				a = a.mix(col(0x7abaff), .44*glow((u+.6)*3, (v+.03)*2))
				a = a.mix(col(white), .25*glow((u-.32)*3, (v+.64)*8)+.42*glow((u+.24)*3, (v-.72)*7))
				a = a.mix(col(white), (.13+.27*lit)*glow(d/.16, 0)+.22*glow((v-.72)*4, 0)+(.08+.60*lit)*glow(d/.014, 0))
			}
			c.put(x+i, y+j, a)
		}
	}
	if r < 60 {
		c.box(x-r/2, y-r/2, r, r, r/2, 0xe0e6ff, .86, false)
		return
	}
}

// The public shell supplies the base. Only the inner light moves.
// Speaking is a playback lifecycle indicator, never a level meter.
func (c canvas) activity(state string, frame, rate int) {
	x, y := orbCenter(c.Rect.Dx() == H)
	phase := float64(frame) * 2 * math.Pi / float64(rate*3)
	wave := math.Sin(phase)
	ribbon := func(height float64) {
		for i := -104; i <= 104; i++ {
			u := float64(i) / 104
			for k := range 3 {
				h := math.Sin(phase+u*4+float64(k)*.8) * height * (1 - u*u)
				c.box(x+i-2, y+int(h)-2, 4, 4, 2, white, .75-float64(k)*.22, false)
			}
		}
	}
	path := func(cx, cy, ra, rb, tilt float64, n int, opacity float64) {
		co, si := math.Cos(tilt), math.Sin(tilt)
		for k := range 480 {
			t := float64(k) * math.Pi / 240
			p, q := ra*math.Cos(t), rb*math.Sin(t)
			c.box(x+int(cx+p*co-q*si)-2, y+int(cy+p*si+q*co)-2, 4, 4, 2, n, opacity, false)
		}
	}
	line := func(a, b, d, e, w, n int) { c.line(x+a, y+b, x+d, y+e, w, n) }
	switch state {
	case "Follow-up listening":
		path(0, 0, 95, 46, -.5, white, .45)
		c.box(x+int(83*math.Cos(phase)+22*math.Sin(phase))-6, y+int(-45*math.Cos(phase)+40*math.Sin(phase))-6, 12, 12, 6, white, 1, false)
	case "Listening":
		for k := range 3 {
			f := math.Mod(phase/math.Pi+float64(k)/3, 1)
			path(0, 0, 36+70*f, 36+70*f, 0, white, .85*(1-f))
		}
		c.box(x-10, y-25, 20, 34, 10, white, 1, false)
		line(-18, 2, -10, 16, 4, white)
		line(-10, 16, 10, 16, 4, white)
		line(10, 16, 18, 2, 4, white)
		line(0, 16, 0, 26, 4, white)
	case "Thinking":
		ribbon(19)
		for k := range 3 {
			a := phase + float64(k)*math.Pi*2/3
			path(0, 0, 94, 48, a, white, .42)
			c.box(x+int(94*math.Cos(a))-10, y+int(94*math.Sin(a))-10, 20, 20, 10, white, .96, false)
		}
		c.box(x-19, y-19, 38, 38, 19, white, .9, false)
	case "Starting", "Replying":
		// Preparation has no speech waveform.
		for i := range 3 {
			r := 10 + int(4*math.Sin(phase-float64(i)))
			c.box(x+(i-1)*44-r, y-r, 2*r, 2*r, r, white, .92, false)
		}
	case "Speaking":
		ribbon(49 + 9*wave)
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
	case "Offline", "Voice unavailable":
		path(-41, 0, 40, 27, -.6, secondary, .35)
		path(41, 0, 40, 27, -.6, secondary, .35)
		line(-24, 51, 24, -51, 16, white)
		line(-24, 51, 24, -51, 6, secondary)
	default:
		ribbon(14 + 6*wave)
	}
}
