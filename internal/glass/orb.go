package glass

import "math"

// Three offset lobes with separate edge highlights and a shared spectral wash.
func (c canvas) orb(x, y, r int) {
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
				d -= .89 + .038*math.Sin(3*angle+.45+z*2) + (.033+.018*z)*math.Cos(4*angle-.2-z*.43) + .033*math.Sin(2*angle+z*2)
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

// The lobe field is cached once. Reproject it locally for each voice state.
// All waveform paths are decorative and have no audio input.
func (c canvas) activity(state string, frame, rate int) {
	const x, y = 656, 273
	phase := float64(frame) * 2 * math.Pi / float64(rate*3)
	wave := math.Sin(phase)
	rx, ry := 182., 164.
	tone := 0
	alpha := 0.
	switch state {
	case "Follow-up listening", "Listening":
		rx, ry, tone, alpha = 198+4*wave, 166+5*wave, 0x19cfff, .57
	case "Thinking":
		rx, ry, tone, alpha = 162, 159, 0x7733ec, .56
	case "Replying":
		rx, ry, tone, alpha = 171, 151, 0x9977ef, .5
	case "Speaking":
		rx, ry, tone, alpha = 188, 138, 0xfa79d3, .4
	case "Confirm on a private device":
		rx, ry, tone, alpha = 165, 162, 0xffad25, .79
	case "Success":
		rx, ry, tone, alpha = 158, 144, 0x33e4aa, .74
	case "Please try again":
		rx, ry, tone, alpha = 145, 131, 0xf16f74, .68
	case "Offline", "Voice unavailable":
		rx, ry, tone, alpha = 165, 127, 0xdce3f2, .72
	case "Microphone muted":
		rx, ry, tone, alpha = 139, 141, 0xf2f4ff, .76
	}
	if tone != 0 {
		// The animated rectangle lies entirely outside the fixed chrome.
		layers.Lock()
		defer layers.Unlock()
		src, base := canvas{layers.load(layerKey{layout: homeShell})}, canvas{layers.base}
		for j := -178; j <= 178; j++ {
			row := (y+j)*c.Stride + (x-197)*4
			copy(c.Pix[row:row+396*4], base.Pix[row:row+396*4])
			for i := -197; i <= 197; i++ {
				u, v := float64(i)/rx, float64(j)/ry
				if state == "Speaking" {
					v += .143 * math.Sin(u*4+phase)
				}
				d := u*u + v*v
				if d > 1.1 {
					continue
				}
				if state == "Thinking" {
					u, v = .92*u+.35*v, .92*v-.35*u
				}
				a := src.at(x+int(u*189), y+int(v*171))
				a = a.mix(col(tone), alpha*clip((1.05-d)*4))
				a = a.mix(col(white), .27*glow((u+.32)*3, (v+.6)*8))
				c.blend(x+i, y+j, a, clip((1.10-d)*10)*clip((197-math.Abs(float64(i)))/10))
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
	case "Follow-up listening", "Listening":
		for _, r := range []float64{69, 99 + 6*wave, 133 + 9*wave} {
			path(0, 0, r, r*.89, 0, white, .35)
		}
		for i := range 5 {
			h := []int{26, 53, 89, 53, 26}[i]
			c.box(x+i*20-45, y-h/2, 10, h, 5, white, 1, false)
		}
	case "Thinking":
		for k := range 3 {
			a := phase + float64(k)*math.Pi*2/3
			path(0, 0, 107, 48, a, white, .42)
			c.box(x+int(107*math.Cos(a))-10, y+int(107*math.Sin(a))-10, 20, 20, 10, white, .96, false)
		}
		c.box(x-19, y-19, 38, 38, 19, white, .9, false)
	case "Replying":
		// Preparation has no speech waveform.
		for i := range 3 {
			r := 10 + int(4*math.Sin(phase-float64(i)))
			c.box(x+(i-1)*44-r, y-r, 2*r, 2*r, r, white, .92, false)
		}
	case "Speaking":
		for k := range 3 {
			for i := -144; i <= 144; i++ {
				u := float64(i) / 144
				h := math.Sin(phase*2+u*8+float64(k)*1.44) * 61 * (1 - u*u)
				c.box(x+i-3, y+int(h)-3, 7, 7, 3, white, .85-float64(k)*.31, false)
			}
		}
	case "Confirm on a private device":
		for k := range 4 {
			p := []int{0, -78, 78, 0, 0, 78, -78, 0, 0, -78}
			line(p[k*2], p[k*2+1], p[k*2+2], p[k*2+3], 6, white)
		}
		c.text(x, y, 67, amber, 100, true, "?")
	case "Success":
		f := min(1, float64(frame)/float64(rate)/1.2)
		path(0, 0, 125+65*f, 111+58*f, 0, green, .55*(1-f))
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
		for k, h := range []int{14, 24, 42, 60, 92, 66, 48, 27, 15} {
			c.box(x+(k-4)*19-4, y-h/2, 8, h, 4, white, .82, false)
		}
	}
}
