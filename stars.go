package main

import (
	"math"
	"math/rand/v2"
)

var (
	starColors = []rgb{hex(0xc8d4ff), hex(0xc8d4ff), hex(0xa4bcf2), hex(0xf0dcc0)}
	milkyWay   = hex(0x5a5f96)
	moonHalo   = hex(0x8c93b8)
	meteorHead = hex(0xdfe6ff)
)

// star represents a single star.
type star struct {
	x, y        int
	bright      float64
	color       rgb
	phase, pace float64 // twinkle phase offset and speed
}

const milkyLevels = 5

type milkyPixel struct {
	index int32
	level uint8
}

// meteor represents a shooting star.
type meteor struct {
	x, y, vx, vy float64
	age, life    float64
}

var moon = sprite{
	"..mmm..",
	".mmn...",
	"mmn....",
	"mmn....",
	"mmmn..m",
	".mmmmm.",
	"..mmm..",
}

// placeStars chooses positions for the stars, moon, and Milky Way.
func (t *scenery) placeStars(rng *rand.Rand) {
	size := len(moon)
	t.moonY = 1 + t.ground/14
	start := max(0, int(float64(t.w)*(0.1+0.75*rng.Float64()))-size/2)
	columns := max(1, t.w-size+1) // left edges that keep the moon on screen
	for i, least := 0, math.MaxInt; i < columns && least > 0; i++ {
		left := (start + i) % columns
		if cover := t.moonCover(left); cover < least {
			t.moonX, least = left, cover
		}
	}
	nearMoon := func(x, y int) bool {
		return math.Hypot(float64(x-t.moonX-size/2), float64(y-t.moonY-size/2)) < float64(size)
	}
	for range t.w * t.ground / 63 {
		x, y := rng.IntN(max(1, t.w)), int(float64(t.ground)*math.Pow(rng.Float64(), 1.3))
		p := star{
			x: x, y: y, bright: 0.34,
			color: starColors[rng.IntN(len(starColors))],
			phase: rng.Float64() * 2 * math.Pi,
			pace:  0.8 + rng.Float64()*1.8,
		}
		if r := rng.Float64(); r > 0.93 {
			p.bright = 0.9
		} else if r > 0.7 {
			p.bright = 0.58
		}
		if t.openSky(x, y) && !nearMoon(x, y) {
			t.stars = append(t.stars, p)
		}
	}

	// The Milky Way is a patchy band slanting across the sky.
	middle, lean := float64(t.w)*(0.25+0.5*rng.Float64()), 0.9+rng.Float64()*0.7
	width := 5 + float64(t.w)*0.07
	for y := range t.ground {
		for x := range t.w {
			if y >= t.skyline[x] {
				continue
			}
			across := (float64(x) - middle + (float64(y)-float64(t.ground)*0.4)*lean) / width
			patchy := 0.65 + 0.35*math.Sin(float64(x)*0.23+float64(y)*0.41)*math.Sin(float64(x)*0.11-float64(y)*0.3)
			v := math.Exp(-across*across) * patchy * (1 - 0.7*float64(y)/float64(t.ground))
			if level := int(math.Floor(v*milkyLevels + bayer(x, y))); level > 0 {
				t.milky = append(t.milky, milkyPixel{index: int32(y*t.w + x), level: uint8(min(milkyLevels, level))})
			}
		}
	}
}

// moonCover scores how much scenery hides or touches the moon with its left edge at column left.
func (t *scenery) moonCover(left int) int {
	const hidden = 100 // outweighs every pixel of the gap around the moon
	blocked := func(x, y int) bool { return !t.openSky(x, y) || t.solid[y*t.w+x] }
	score := 0
	for y := t.moonY; y <= t.moonY+len(moon); y++ {
		for x := max(0, left-1); x < min(t.w, left+len(moon)+1); x++ {
			if blocked(x, y) {
				score++
			}
		}
	}
	moon.each(func(x, y int, _ rgb) {
		if blocked(left+x, t.moonY+y) {
			score += hidden
		}
	})
	return score
}

// openSky reports whether (x, y) is sky not occluded by distant scenery.
func (t *scenery) openSky(x, y int) bool {
	return x >= 0 && x < t.w && y >= 0 && y < t.skyline[x]
}

func (s *scene) updateStars(dt float64) {
	clear := 0.0
	if s.starry() {
		clear = 1
	}
	s.clear = approach(s.clear, clear, dt/4)

	flying := s.meteors[:0]
	for _, m := range s.meteors {
		m.age += dt
		m.x += m.vx * dt
		m.y += m.vy * dt
		if m.age < m.life {
			flying = append(flying, m)
		}
	}
	s.meteors = flying
	if s.starry() && s.time >= s.nextMeteor {
		s.launchMeteor()
		s.nextMeteor = s.time + 4 + s.rng.Float64()*7
	}
}

// launchMeteor immediately launches a shooting star.
func (s *scene) launchMeteor() {
	m := meteor{
		x:    float64(s.w) * (0.1 + 0.8*s.rng.Float64()),
		y:    float64(s.ground) * 0.22 * s.rng.Float64(),
		vx:   (45 + float64(s.w)*0.35) * (0.8 + 0.4*s.rng.Float64()),
		life: 0.6 + 0.5*s.rng.Float64(),
	}
	if m.x > float64(s.w)/2 {
		m.vx = -m.vx // aim toward the wider side of the sky
	}
	m.vy = math.Abs(m.vx) * (0.25 + 0.3*s.rng.Float64())
	s.meteors = append(s.meteors, m)
}

func (s *scene) blendSky(x, y int, c rgb, alpha float64) {
	if s.openSky(x, y) {
		s.out.blend(x, y, c, alpha*s.clear)
	}
}

func (s *scene) drawStars() {
	if s.clear == 0 {
		return
	}
	var milkyAlpha [milkyLevels + 1]float64
	for l := range milkyAlpha {
		milkyAlpha[l] = float64(l) / milkyLevels * 0.28 * s.clear
	}
	for _, p := range s.milky {
		s.out.px[p.index] = mix(s.out.px[p.index], milkyWay, milkyAlpha[p.level])
	}
	for _, p := range s.stars {
		twinkle := 0.5 + 0.5*math.Sin(s.time*p.pace+p.phase)
		alpha := p.bright * (0.65 + 0.35*twinkle)
		s.blendSky(p.x, p.y, p.color, alpha)
		if p.bright > 0.8 && twinkle > 0.6 { // bright stars flare into a cross as they twinkle
			for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				s.blendSky(p.x+d[0], p.y+d[1], p.color, alpha*0.28)
			}
		}
	}
	s.drawMoon()
	for _, m := range s.meteors {
		s.drawMeteor(m)
	}
}

func (s *scene) drawMoon() {
	const radius = 10
	center := len(moon) / 2
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			x, y := s.moonX+center+dx, s.moonY+center+dy
			v := 1 - math.Hypot(float64(dx), float64(dy))/radius
			if v > 0 {
				s.blendSky(x, y, moonHalo, dither(v*v*0.4, 14, x, y))
			}
		}
	}
	moon.each(func(x, y int, c rgb) { s.blendSky(s.moonX+x, s.moonY+y, c, 1) })
}

func (s *scene) drawMeteor(m meteor) {
	const tail = 11
	fade := math.Sin(math.Pi * m.age / m.life)
	speed := math.Abs(m.vx)
	for i := range tail {
		x := int(math.Round(m.x - m.vx/speed*float64(i)))
		y := int(math.Round(m.y - m.vy/speed*float64(i)))
		rest := 1 - float64(i)/tail
		s.blendSky(x, y, meteorHead, 0.85*fade*rest*rest)
	}
}
