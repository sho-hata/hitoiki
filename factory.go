package main

import (
	"math"
	"math/rand/v2"
)

var (
	steel      = hex(0x141a33)
	steelLight = hex(0x323d64)
	steelDark  = hex(0x0b1022)
	pipe       = hex(0x252e50)
	bulbs      = []rgb{hex(0xb99a6c), hex(0xb99a6c), hex(0xb99a6c), hex(0xa7b3c9), hex(0x5f9180)}
	smokeGray  = hex(0x4a5372)
	flameCore  = hex(0xe0b56f)
	flameEdge  = hex(0xb06a3c)
	flareLight = hex(0xc98546)
)

// buildFactory builds a night industrial district with distillation columns,
// tanks, chimneys, and flare stacks.
func (t *scenery) buildFactory(rng *rand.Rand) {
	t.buildFarPlants(rng)
	units := []func(*rand.Rand, int) int{
		t.buildColumns, t.buildSphere, t.buildChimney, t.buildFrame, t.buildTank, t.buildFlare,
	}
	order := rng.Perm(len(units))
	for i, x := 0, -rng.IntN(5); x < t.w; i++ {
		x += units[order[i%len(order)]](rng, x) + 2 + rng.IntN(3)
	}
	t.layPipes()
	t.layAsphalt(rng)
	for y := range t.ground { // factory glow faintly lights the lower sky
		low := clamp01(float64(y)/float64(t.ground)*1.5 - 0.5)
		for x := range t.w {
			t.sky.blend(x, y, flareLight, 0.17*low*low)
		}
	}
}

func (t *scenery) buildFarPlants(rng *rand.Rand) {
	for x := -rng.IntN(6); x < t.w; {
		width := 5 + rng.IntN(11)
		top := t.ground - int(float64(t.ground)*(0.16+0.24*rng.Float64()))
		for px := x; px < x+width; px++ {
			t.paintFar(px, top, farWall)
			t.farSnow = append(t.farSnow, farSnow{px, top, 0.25})
			if rng.Float64() < 0.25 {
				t.sky.set(px, top+1+rng.IntN(max(1, t.ground-top-1)), farWindow)
			}
		}
		if rng.Float64() < 0.4 {
			stack := t.ground - int(float64(t.ground)*(0.5+0.22*rng.Float64()))
			t.paintFar(x+width/2, stack, farWall)
			t.paintFar(x+width/2+1, stack, farWall)
		}
		x += width + rng.IntN(5)
	}
}

// addBulb lights a small lamp attached to equipment.
func (t *scenery) addBulb(rng *rand.Rand, x, y int) {
	c := bulbs[rng.IntN(len(bulbs))]
	t.paint(x, y, c)
	t.shine(x, y, 5, 1, c, 0.2)
}

// tall converts a fraction of the sky height into pixels.
func (t *scenery) tall(rng *rand.Rand, low, high float64) int {
	return max(4, int(float64(t.ground)*(low+(high-low)*rng.Float64())))
}

// buildColumns builds distillation columns with lit landings.
func (t *scenery) buildColumns(rng *rand.Rand, x int) int {
	start := x
	for range 2 + rng.IntN(2) {
		width, height := 4+rng.IntN(2), t.tall(rng, 0.34, 0.64)
		top := t.ground - height
		t.fill(x, top, width, height, steel)
		t.fill(x, top, 1, height, steelLight)
		t.fill(x+width-1, top, 1, height, steelDark)
		t.fill(x+1, top-1, width-2, 1, steelLight)
		for y := top + 3; y < t.ground-7; y += 5 {
			t.fill(x-1, y, width+2, 1, pipe)
			t.addBulb(rng, x-1+rng.IntN(2)*(width+1), y-1)
			if rng.Float64() < 0.4 {
				t.addBulb(rng, x+width/2, y-1)
			}
		}
		x += width + 2
	}
	return x - start
}

// buildSphere builds a spherical gas tank.
func (t *scenery) buildSphere(rng *rand.Rand, x int) int {
	radius := max(3, min(8, t.ground/6))
	cx, cy := x+radius, t.ground-radius-4
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			if d := math.Hypot(float64(dx), float64(dy)); d <= float64(radius)+0.3 {
				lit := dither(0.45-float64(dx+dy)/float64(radius)*0.5, 4, cx+dx, cy+dy)
				t.paint(cx+dx, cy+dy, mix(steelDark, steelLight, lit))
			}
		}
	}
	for dx := -radius + 1; dx < radius; dx += 3 {
		t.fill(cx+dx, cy+radius-1, 1, 5, pipe)
	}
	t.fill(cx-radius, cy, radius*2+1, 1, pipe)
	t.addBulb(rng, cx, cy-radius-1)
	t.addBulb(rng, cx-radius, cy-1)
	t.addBulb(rng, cx+radius, cy-1)
	return radius*2 + 1
}

// buildChimney builds a red-and-white striped chimney.
func (t *scenery) buildChimney(rng *rand.Rand, x int) int {
	const width = 4
	height := t.tall(rng, 0.6, 0.78)
	top := t.ground - height
	t.fill(x, top, width, height, steel)
	for i := range min(4, height/4) {
		c := towerBand
		if i%2 == 1 {
			c = towerWall.scale(0.8)
		}
		t.fill(x, top+i*3, width, 3, c)
	}
	for y := top; y < t.ground; y++ {
		t.paint(x+width-1, y, t.near.at(x+width-1, y).scale(0.7))
	}
	for y := top + 14; y < t.ground-7; y += 8 {
		t.addBulb(rng, x, y)
	}
	t.beacons = append(t.beacons, [2]int{x, top - 1})
	t.chimneys = append(t.chimneys, [2]int{x + width/2, top - 1})
	return width
}

// buildFrame builds an open steel-frame plant lined with lights.
func (t *scenery) buildFrame(rng *rand.Rand, x int) int {
	width, height := 19+6*rng.IntN(2), t.tall(rng, 0.28, 0.44)
	top := t.ground - height
	t.fill(x, top, width, height, steelDark)
	for px := x; px < x+width; px += 6 {
		t.fill(px, top-1, 1, height+1, pipe)
	}
	for y := top; y < t.ground-6; y += 5 {
		t.fill(x, y, width, 1, pipe)
		for px := x + 2; px < x+width-1; px += 3 {
			if rng.Float64() < 0.5 {
				t.addBulb(rng, px, y+1)
			}
		}
	}
	return width
}

// buildTank builds a cylindrical storage tank with lights along its stairs.
func (t *scenery) buildTank(rng *rand.Rand, x int) int {
	width, height := 16+rng.IntN(7), max(4, min(14, t.ground/5))
	top := t.ground - height
	for i := range width {
		lit := dither(0.85-1.1*float64(i)/float64(width), 4, x+i, 0)
		t.fill(x+i, top, 1, height, mix(steelDark, steelLight, lit*0.8))
	}
	t.fill(x, top, width, 1, steelLight)
	for i := 1; i < width-2 && i/2 < height-2; i += 3 {
		t.addBulb(rng, x+i, top+1+i/2)
	}
	return width
}

// buildFlare builds a flare stack that burns excess gas.
func (t *scenery) buildFlare(rng *rand.Rand, x int) int {
	const width = 5
	height := t.tall(rng, 0.52, 0.68)
	top := t.ground - height
	t.fill(x+2, top, 1, height, steelLight)
	for y := top + 4; y < t.ground; y++ { // steel lattice bracing
		t.paint(x, y, pipe)
		t.paint(x+4, y, pipe)
		if v := (y - top) % 4; v < 2 {
			t.paint(x+1+v*2, y, pipe)
		}
	}
	t.flares = append(t.flares, [2]int{x + 2, top - 1})
	return width
}

// layPipes runs piping through the gaps between structures.
func (t *scenery) layPipes() {
	for x := range t.w {
		for _, up := range []int{7, 5} {
			if y := t.ground - up; y >= 0 && !t.solid[y*t.w+x] {
				t.paint(x, y, pipe)
			}
		}
		if x%7 == 3 {
			for y := max(0, t.ground-7); y < t.ground; y++ {
				if !t.solid[y*t.w+x] {
					t.paint(x, y, steel)
				}
			}
		}
	}
}

// drawSmoke draws chimney smoke drifting, spreading, and fading in the wind.
func (s *scene) drawSmoke() {
	const puffs = 12
	for n, c := range s.chimneys {
		for i := range puffs {
			_, age := math.Modf(s.time*0.09 + float64(i)/puffs + float64(n)*0.37)
			x := float64(c[0]) + s.slant*age*age*90 + math.Sin(age*7+float64(i))*1.2
			y := float64(c[1]) - age*float64(s.ground)*0.3
			radius := 0.8 + age*4.5
			for dy := -int(radius); dy <= int(radius); dy++ {
				for dx := -int(radius); dx <= int(radius); dx++ {
					d := math.Hypot(float64(dx), float64(dy)) / radius
					px, py := int(x)+dx, int(y)+dy
					if d < 1 && py < s.ground {
						s.out.blend(px, py, smokeGray, dither(0.45*(1-age)*(1-d*0.6), 12, px, py))
					}
				}
			}
		}
	}
}

// drawFlames draws the flare-stack flames. They stay out during rain or snow
// and rise as the sky clears.
func (s *scene) drawFlames() {
	if s.clear == 0 {
		return
	}
	tick := math.Floor(s.time * 8)
	for n, f := range s.flares {
		const radius = 15
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				x, y := f[0]+dx, f[1]-2+dy
				d := math.Hypot(float64(dx), float64(dy)) / radius
				if d < 1 && y < s.ground {
					light := flareLight.scale(dither(0.26*(1-d)*(1-d)*s.clear, 14, x, y))
					s.out.set(x, y, add(s.out.at(x, y), light))
				}
			}
		}
		height := int(s.clear * (4.5 + 1.6*math.Sin(tick*1.7+float64(n)) + 0.9*math.Sin(tick*2.9)))
		for i := range height {
			bend := int(math.Round(s.slant*float64(i)*2 + 0.5*math.Sin(tick*2.3+float64(i))))
			x, y := f[0]+bend, f[1]-i
			c := mix(flameCore, flameEdge, float64(i)/float64(height))
			s.out.set(x, y, c)
			if i < height/2 {
				s.out.blend(x-1, y, flameEdge, 0.7)
				s.out.blend(x+1, y, flameEdge, 0.7)
			}
		}
	}
}
