package main

import "math"

const (
	startingCover = 0.6 // initial snow accumulation of a scene built while it snows
	maxDrift      = 3   // maximum snow drift height on roofs
	flakeDrift    = 2.4 // snow is lighter than rain, so wind pushes it this much harder
)

var (
	// flakesPerKilopixel is the number of snowflakes per 1,000 pixels for each intensity level.
	flakesPerKilopixel = [maxLevel + 1]float64{0, 1.5, 3, 7, 14, 24}
	// flakeHaste is the fall-speed multiplier for each snow level; index 0 is used
	// for flakes still in the air after switching to a starry sky.
	flakeHaste = [maxLevel + 1]float64{0.8, 0.8, 1, 1.15, 1.5, 2.4}

	flakeFar  = hex(0x7886ab)
	flakeNear = hex(0xbfcae2)
	snowSky   = hex(0x3d465f)
	snowTop   = hex(0x8896b8)
	snowShade = hex(0x606e94)
	snowField = [2]rgb{hex(0x4c587b), hex(0x424d6e)}
)

// drift is a surface where snow piles up; (x, y) is the roof or ledge and snow sits above it.
type drift struct {
	x, y, max int
	front     bool // drawn over background buildings, like streetlights
}

// farSnow is snow on distant scenery; amount is its opacity at full cover.
type farSnow struct {
	x, y   int32
	amount float32
}

type topSnow struct {
	index  int32
	amount float32
}

// addDrifts creates snow-drift sites along width pixels starting at (x, y),
// taller on wider surfaces and tapering at the edges for a rounded mound.
func (t *scenery) addDrifts(x, y, width int, front bool) {
	for i := range width {
		edge := min(i, width-1-i)
		height := min(maxDrift, 1+edge, 1+width/7)
		t.drifts = append(t.drifts, drift{x + i, y, height, front})
	}
}

// findDrifts collects upward-facing surfaces on foreground objects.
func (t *scenery) findDrifts() {
	facesUp := func(x, y int) bool {
		return x < t.w && t.solid[y*t.w+x] && !t.solid[(y-1)*t.w+x]
	}
	for y := 1; y < t.ground; y++ {
		if t.viaduct > 0 && y == t.viaduct {
			continue // trains keep snow from piling high here
		}
		for x := 0; x < t.w; x++ {
			start := x
			for facesUp(x, y) {
				x++
			}
			t.addDrifts(start, y, x-start, false)
		}
	}
}

// snowNoise returns deterministic 0..1 variation so ground snow settles unevenly.
func snowNoise(x, y int) float64 {
	fx, fy := float64(x), float64(y)
	wave := math.Sin(fx*0.13+fy*0.55) + math.Sin(fx*0.29-fy*0.9+1.7)
	return clamp01(0.5 + wave*0.19 + (bayer(x, y)-0.5)*0.24)
}

// updateCover updates snow accumulation: snow builds it up, rain melts it,
// and a starry sky (level 0) leaves it unchanged.
func (s *scene) updateCover(dt float64) {
	chill := 0.0
	switch s.kind {
	case kindRain:
		s.cover = approach(s.cover, 0, float64(s.level)/60*dt)
	case kindSnow:
		s.cover = approach(s.cover, 1, float64(s.level)/300*dt)
		if !s.starry() {
			chill = 1
		}
	}
	s.chill = approach(s.chill, chill, dt/3)
}

func approach(v, target, step float64) float64 {
	if v < target {
		return min(target, v+step)
	}
	return max(target, v-step)
}

func (s *scene) drawSnowOnNear() {
	for _, p := range s.topSnow {
		s.out.px[p.index] = mix(s.out.px[p.index], snowTop, s.cover*float64(p.amount))
	}
	for _, d := range s.drifts {
		height := int(s.cover*float64(d.max) + 0.3 + 0.4*snowNoise(d.x*3, d.y))
		for i := 1; i <= height; i++ {
			y := d.y - i
			if !s.out.inside(d.x, y) || (!d.front && s.solid[y*s.w+d.x]) {
				break
			}
			c := snowShade
			if i == height {
				c = snowTop
			}
			s.out.set(d.x, y, c)
		}
	}
}

func (s *scene) drawFarSnow() {
	for _, p := range s.farSnow {
		s.out.blend(int(p.x), int(p.y), snowShade, s.cover*float64(p.amount))
	}
}

// snowOnGround returns the color of snow settled at (x, y), or false if uncovered.
func (s *scene) snowOnGround(x, y int) (rgb, bool) {
	if s.cover < 0.08 || s.openWater {
		return rgb{}, false
	}
	i, ok := s.floor.index(x, y)
	if !ok || s.floor.tiles[i].surface == railSurface {
		return rgb{}, false
	}
	noise := float64(s.floor.snowNoise()[i])
	needed := 0.08 + noise*0.6
	if s.floor.tiles[i].surface == waterSurface {
		needed += 0.22 // puddles stay uncovered longest
	}
	if s.cover < needed {
		return rgb{}, false
	}
	if y == s.ground {
		return snowShade, true
	}
	c := snowField[0]
	if noise > 0.55 {
		c = snowField[1]
	}
	return mix(c, asphalt, 0.35*float64(y-s.ground)/float64(s.h-s.ground)), true
}

func (s *scene) drawFlake(d drop) {
	near := clamp01(d.depth)
	color := mix(flakeFar, flakeNear, near)
	alpha := 0.45 + 0.35*near
	x := int(wrap(d.x+math.Sin(d.phase+s.time*1.2)*(0.9+near), float64(s.w)))
	y := int(math.Floor(d.y))
	if s.level == maxLevel {
		// In a blizzard, leave a faint trail behind the flake's drift direction.
		s.out.blend(x-int(math.Round(s.slant*flakeDrift)), y-1, color, alpha*0.5)
	}
	size := 1
	if d.depth > 1 { // larger flakes passing close to the viewer
		size, alpha = 2, 0.6
	}
	for dy := range size {
		for dx := range size {
			a := alpha
			if g := s.glow.at(x+dx, y-dy); g != (rgb{}) {
				a = min(0.95, a+g.luma())
			}
			s.out.blend(x+dx, y-dy, color, a)
		}
	}
}
