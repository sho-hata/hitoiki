package main

import "math"

var (
	flashSky  = hex(0xb9c6ff)
	boltCore  = hex(0xeef1ff)
	gloomySky = hex(0x1a1430)
)

// boltPixel is one pixel of a lightning bolt; branches are dimmer than the trunk.
type boltPixel struct {
	x, y   int
	bright float64
}

// lightning holds the state of a single lightning strike.
type lightning struct {
	flash   float64 // remaining flash intensity (1 -> 0)
	x       int     // horizontal center of the flash
	distant bool    // sheet lightning that only illuminates the clouds
	pixels  []boltPixel
}

// light returns the current flash brightness (0..1).
func (l lightning) light() float64 { return l.flash * l.flash }

// updateBolt triggers lightning when thunder is enabled or rain is at maximum intensity.
func (s *scene) updateBolt(dt float64) {
	gloom := 0.0
	if s.stormy() {
		gloom = 1
	}
	s.gloom = approach(s.gloom, gloom, dt/2)
	s.bolt.flash = math.Max(0, s.bolt.flash-dt*1.6)
	storm := s.kind == kindRain && s.level == maxLevel
	if !(s.stormy() || storm) || s.time < s.nextBolt {
		return
	}
	s.strike(s.thunder && s.rng.Float64() < 0.3)
	if s.thunder {
		s.nextBolt = s.time + (3+s.rng.Float64()*5)*(1.2-0.12*float64(s.level))
	} else {
		s.nextBolt = s.time + 6 + s.rng.Float64()*8
	}
}

// stormy reports whether thunder is active; lightning does not occur under a starry sky.
func (s *scene) stormy() bool { return s.thunder && !s.starry() }

// firstBolt returns the delay in seconds before the first strike after a weather change.
func (s *scene) firstBolt() float64 {
	if s.thunder {
		return 0.8 + s.rng.Float64()
	}
	return 1.5 + s.rng.Float64()*3
}

// strike triggers a lightning strike immediately. Keep the ambient flash mild so
// repeated strikes are not dazzling, letting the bolt itself carry the brightness.
func (s *scene) strike(distant bool) {
	s.bolt = lightning{
		flash:   1,
		x:       int(float64(s.w) * (0.12 + 0.76*s.rng.Float64())),
		distant: distant,
		pixels:  s.bolt.pixels[:0],
	}
	if !distant {
		s.growBolt(float64(s.bolt.x), 0, s.ground, 1)
	}
}

// growBolt extends a jagged bolt from (x, y) down to row end, spawning branches off the trunk.
func (s *scene) growBolt(x float64, y, end int, bright float64) {
	lean := s.rng.Float64() - 0.5
	if bright < 1 {
		lean *= 3 // branches spread wider horizontally
	}
	for y < end {
		slope := lean + (s.rng.Float64()*2-1)*1.5
		for range 2 + s.rng.IntN(5) {
			if y >= end {
				break
			}
			if margin := float64(s.w) * 0.08; bright == 1 && x < margin {
				slope = math.Abs(slope) // steer the trunk back inside the screen
			} else if bright == 1 && x > float64(s.w)-margin {
				slope = -math.Abs(slope)
			}
			next := x + slope
			for px := int(math.Min(x, next)); px <= int(math.Max(x, next)); px++ {
				s.bolt.pixels = append(s.bolt.pixels, boltPixel{px, y, bright})
			}
			x = next
			y++
		}
		if bright == 1 && s.rng.Float64() < 0.45 {
			s.growBolt(x, y, min(end, y+5+s.rng.IntN(s.ground/4+1)), 0.4)
		}
	}
}

// drawFlash draws the sky flash and lightning bolt, brightest near the strike point.
func (s *scene) drawFlash() {
	light := s.bolt.light()
	if light == 0 {
		return
	}
	strength := 0.18
	if s.bolt.distant {
		strength = 0.1
	}
	for x := range s.w {
		near := light * strength * (0.35 + 0.65*s.flashFalloff(x))
		for y := range s.ground {
			s.out.blend(x, y, flashSky, dither(near, 24, x, y))
		}
	}
	for _, p := range s.bolt.pixels {
		if p.bright == 1 {
			s.out.blend(p.x-1, p.y, flashSky, light*0.16)
			s.out.blend(p.x+1, p.y, flashSky, light*0.16)
		}
	}
	for _, p := range s.bolt.pixels {
		s.out.blend(p.x, p.y, boltCore, light*0.85*p.bright)
	}
}

// flashFalloff returns how close column x is to the flash center (1 -> 0).
func (s *scene) flashFalloff(x int) float64 {
	return math.Exp(-math.Abs(float64(x-s.bolt.x)) / (float64(s.w)*0.12 + 8))
}

// cloudFlash returns how brightly the clouds at column x are illuminated.
func (s *scene) cloudFlash(x int) float64 {
	light := s.bolt.light()
	if light == 0 {
		return 0
	}
	return light * (0.03 + 0.26*s.flashFalloff(x))
}

// drawFlashOnLand subtly illuminates the foreground scenery and ground during a strike.
func (s *scene) drawFlashOnLand() {
	light := s.bolt.light()
	if light == 0 || s.bolt.distant {
		return
	}
	for i := range s.out.px {
		if s.solid[i] || i >= s.w*s.ground {
			s.out.px[i] = mix(s.out.px[i], flashSky, light*0.05)
		}
	}
}
