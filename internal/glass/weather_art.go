package glass

import (
	"image"
	"math"
)

// The sky is cached by built-in condition palette, never by the reading.
func (c canvas) skyPanel(r image.Rectangle, field fieldID) {
	left, right := 0x3757af, 0x78bdfa
	switch field {
	case clouds:
		left, right = 0x405f98, 0x9bbcec
	case rain:
		left, right = 0x365185, 0x749acd
	case storm:
		left, right = 0x393b84, 0x8e89d8
	case night:
		left, right = 0x323775, 0x666fc4
	case snow:
		left, right = 0x4262a4, 0x90c6ea
	case neutralField:
		left, right = 0x536796, 0x8caad7
	}
	c.cardGlass(r, 42)
	for j := range r.Dy() {
		if pilotBuild && j%16 == 0 && interrupted() {
			return
		}
		t := float64(j) / float64(r.Dy())
		for i := range r.Dx() {
			edgeDist := edge(i, j, r.Dx(), r.Dy(), 42)
			if edgeDist > 0 {
				continue
			}
			u := float64(i) / float64(r.Dx())
			base := col(left).mix(col(right), u*u*.92+.08*t)
			base = base.mix(col(rose), .43*glow((u-.8)*3, (t-1)*3))
			if (field == sky || field == clouds) && u > .33 && t > .65 {
				// Two overlapping banks catch the reflected light near the horizon.
				for k := range 2 {
					a := u*22 + float64(k)*2
					line := 1.03 - .17*u + .05*float64(k) + .038*math.Sin(a) + .019*math.Sin(2.5*a) + .009*math.Sin(5*a)
					depth := t - line
					light := col(0xffebf7).mix(col(0xb6bef6), clip(depth*8))
					base = base.mix(light, clip(depth*65+0.5)*(.68-.2*float64(k))*clip((u-.33)*3))
				}
			}
			base = base.mix(col(white), .12*sq(1-t)+.65*clip(edgeDist+2))
			c.blend(r.Min.X+i, r.Min.Y+j, base, clip(.5-edgeDist))
		}
	}
}

// Draw a soft-lit disc or crescent. A short falloff adds light around the sun.
func (c canvas) weatherDisc(x, y, r int, moon bool) {
	for j := -2 * r; j <= 2*r; j++ {
		for i := -2 * r; i <= 2*r; i++ {
			u, t := float64(i)/float64(r), float64(j)/float64(r)
			d := math.Sqrt(u*u + t*t)
			if d > 2 {
				continue
			}
			light := col(0xffdb8c)
			tone := col(0xfff8a2).mix(col(0xff9a22), .5+.44*t+.1*u)
			if moon {
				light = col(0xd7e6ff)
				tone = col(white).mix(light, .5+.45*t)
			}
			c.blend(x+i, y+j, light, .48*sq(1-d/2))
			if moon {
				d = max(d, 1.91-math.Sqrt(sq(u-.57)+sq(t+.37)))
			}
			c.blend(x+i, y+j, tone.mix(col(white), .8*clip((d-.86)*7)), clip((1-d)*float64(r)+.5))
		}
	}
}

// Blend the crowns into one cloud, lighting the upper contours and shading
// the flat base. All dimensions scale with the daily or hero artwork.
func (c canvas) weatherCloud(x, y, r int, dark bool) {
	bottom := col(0x94adef)
	if dark {
		bottom = col(0x515992)
	}
	for j := -r; j <= r; j++ {
		t := float64(j) / float64(r)
		for i := -r; i <= r; i++ {
			u := float64(i) / float64(r)
			d := max(math.Abs(u)-.57, math.Abs(t-.19)-.25)
			sheen := 0.
			for _, b := range [...][3]float64{{-.38, -.03, .34}, {.03, -.12, .47}, {.54, .08, .36}, {-.61, .18, .26}} {
				dx, dy := u-b[0], t-b[1]
				dist := math.Sqrt(dx*dx+dy*dy) - b[2]
				d = min(d, dist)
				sheen = max(sheen, clip(1-math.Abs(dist)*8)*clip(-dy/b[2]))
			}
			if d > .11 {
				continue
			}
			if d > 0 {
				c.blend(x+i, y+j, col(0x465da6), .21*sq(1-d/.11)*clip(t+.55))
			}
			tone := col(white).mix(bottom, clip(.48+t*.96+.09*u))
			tone = tone.mix(col(white), .44*sheen+.34*clip(1+d*19))
			c.blend(x+i, y+j, tone, clip(.5-d*float64(r)))
		}
	}
}

func (c canvas) weatherArt(x, y, r int, title string) {
	field := weatherField(title)
	line := func(a, b, u, v int, n int) { c.line(x+a*r/100, y+b*r/100, x+u*r/100, y+v*r/100, max(2, r/16), n) }
	switch title {
	case "clear", "sunny":
		for i := range 12 {
			a := float64(i) * math.Pi / 6
			u, v := math.Cos(a), math.Sin(a)
			line(int(u*70), int(v*70), int(u*86), int(v*86), 0xffbe43)
		}
		c.weatherDisc(x, y, r*55/100, false)
		return
	case "clear night":
		c.weatherDisc(x, y, r*68/100, true)
		for _, pt := range [][2]int{{41, -36}, {73, 2}, {6, -12}} {
			i, j := pt[0], pt[1]
			line(i-6, j, i+6, j, white)
			line(i, j-6, i, j+6, white)
		}
		return
	case "partlycloudy", "partly cloudy", "partly cloudy night":
		c.weatherDisc(x+r*41/100, y-r*32/100, r*49/100, title == "partly cloudy night")
		c.weatherCloud(x-r/8, y+r/5, r*9/10, false)
		return
	case "cloudy":
		c.weatherCloud(x+r/4, y-r/5, r*7/10, true)
		c.weatherCloud(x-r/8, y+r/6, r*9/10, false)
		return
	case "windy", "windy variant", "fog":
		c.weatherCloud(x, y-r/5, r*9/10, false)
		for i := range 3 {
			line(-64+13*i, 35+i*16, 67-7*i, 35+i*16, 0xcedeff)
		}
		return
	}
	if field == neutralField {
		c.weatherCloud(x, y, r*8/10, false)
		c.text(x, y, max(17, r/2), secondary, r, true, "?")
		return
	}
	c.weatherCloud(x, y-r/4, r, field == storm || title == "pouring")
	for i := -1; i <= 1; i++ {
		u := i * 40
		if field == storm && i == 0 {
			line(7, 9, -13, 45, 0xffd353)
			line(-13, 45, 10, 45, 0xffd353)
			line(10, 45, -12, 83, 0xffd353)
		} else if field == snow && (title != "snowy rainy" || i != 0) {
			for k := range 3 {
				a := float64(k) * math.Pi / 3
				dx, dy := int(14*math.Cos(a)), int(14*math.Sin(a))
				line(u-dx, 50-dy, u+dx, 50+dy, white)
			}
		} else if field == rain || title == "lightning rainy" || title == "snowy rainy" {
			line(u+5, 32, u-7, 58, 0x4dbaff)
			if title == "pouring" {
				line(u-12, 69, u-19, 83, 0x4dbaff)
			}
		}
	}
}

func (c canvas) metricMark(x, y, i int) {
	switch i {
	case 0:
		c.ring(x, y+10, 9, 3, accent)
		c.line(x-5, y+3, x-5, y-14, 3, accent)
		c.line(x+5, y+3, x+5, y-14, 3, accent)
		c.line(x-5, y-14, x+5, y-14, 3, accent)
		c.line(x, y-4, x, y+10, 3, accent)
	case 1:
		for j := -16; j <= 16; j++ {
			span := min(float64(j+16)*.65, math.Sqrt(max(0, 121-sq(float64(j-5)))))
			if j < 0 {
				span = float64(j+16) * .65
			}
			for i := -11; i <= 11; i++ {
				c.blend(x+i, y+j, col(0x8addff).mix(col(0x326bd4), float64(j+16)/32), clip(span-math.Abs(float64(i))+.5))
			}
		}
	case 2:
		c.ring(x+7, y-10, 6, 3, accent)
		c.line(x-15, y-4, x+7, y-4, 3, accent)
		c.line(x-19, y+3, x+18, y+3, 3, accent)
		c.line(x-11, y+10, x+6, y+10, 3, accent)
	}
}
