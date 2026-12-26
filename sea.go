package main

import (
	"math"
	"math/rand/v2"
)

var (
	seaFar    = hex(0x1d2747)
	seaNear   = hex(0x0d1327)
	seaCrest  = hex(0x5d6b98)
	rock      = hex(0x10162c)
	concrete  = hex(0x333c5e)
	towerWall = hex(0x7480a3)
	towerBand = hex(0x7d4a56)
	fishLight = hex(0xc4c3a6)
)

var boat = sprite{
	"......A........",
	"......A........",
	"......AL.......",
	"...ccccccc.....",
	"...cLLcLLc.....",
	"A..ccccccc....A",
	"aAAAAAAAAAAAAAa",
	".aaaaaaaaaaaaa.",
	"..bbbbbbbbbbb..",
}

// buildSea builds the sea viewed from a lighthouse headland, with offshore islands and fishing lights.
func (t *scenery) buildSea(rng *rand.Rand) {
	t.openWater = true
	for range 1 + t.w/70 {
		t.raiseIsland(rng)
	}
	left := rng.IntN(2) == 0 // side where the headland sits
	for range 2 + t.w/80 {
		x := int(float64(t.w) * (0.46 + 0.52*rng.Float64()))
		if !left {
			x = t.w - 1 - x
		}
		t.sky.set(x, t.ground-1, fishLight)
		t.sky.set(x+1, t.ground-1, fishLight)
		t.shine(x, t.ground-1, 6, 1, fishLight, 0.22)
	}
	t.buildHeadland(rng, left)

	depth := t.h - t.ground
	at := 0.5 + 0.25*rng.Float64()
	if !left {
		at = 1 - at
	}
	b := [2]int{int(float64(t.w)*at) - len(boat[0])/2, t.ground + depth*2/5 - len(boat)/2}
	t.boats = append(t.boats, b)
	t.shine(b[0]+7, b[1]+3, 10, 0.8, lampLight, 0.24)

	for y := t.ground; y < t.h; y++ {
		down := float64(y-t.ground) / float64(depth)
		for x := range t.w {
			t.setFloor(x, y, mix(seaFar, seaNear, down), 0.5-0.22*down, true)
		}
	}
}

func (t *scenery) raiseIsland(rng *rand.Rand) {
	center, half := rng.IntN(max(1, t.w)), 10+rng.IntN(20)
	height := float64(t.ground) * (0.05 + 0.09*rng.Float64())
	for dx := -half; dx <= half; dx++ {
		u := float64(dx) / float64(half)
		rise := height*(1-u*u) + math.Sin(float64(dx)*0.9)*0.7
		if rise < 1 {
			continue
		}
		x, top := center+dx, t.ground-int(rise)
		t.paintFar(x, top, farWall)
		t.addFarSnow(x, top, 0.4)
		if rng.Float64() < 0.1 {
			t.sky.set(x, t.ground-1-rng.IntN(2), windowsLit[0])
		}
	}
}

// buildHeadland builds a headland with a lighthouse at one edge and a breakwater extending from it.
func (t *scenery) buildHeadland(rng *rand.Rand, left bool) {
	width := max(12, min(52, t.w/4))
	height := float64(max(3, t.ground/7))
	place := func(i int) int { // x coordinate i pixels inward from the edge
		if left {
			return i
		}
		return t.w - 1 - i
	}
	topAt := func(i int) int {
		u := float64(i) / float64(width)
		return t.ground - int(height*(1-u*math.Sqrt(u))+1.2*math.Abs(math.Sin(float64(i)*0.7)))
	}
	for i := range width {
		top := topAt(i)
		below := 1 + rng.IntN(3)
		t.fill(place(i), top, 1, t.ground-top+below, mix(rock, skyBands[5], 0.1*rng.Float64()))
		t.paint(place(i), top, mix(rock, skyBands[5], 0.3))
	}

	// breakwater and the red beacon at its tip
	length := max(6, min(34, t.w/6))
	for i := width - 2; i < width+length; i++ {
		t.fill(place(i), t.ground-2, 1, 3, concrete)
		t.paint(place(i), t.ground-2, mix(concrete, skyBands[5], 0.6))
	}
	end := place(width + length - 2)
	t.fill(end, t.ground-6, 1, 4, towerWall)
	t.beacons = append(t.beacons, [2]int{end, t.ground - 7})

	at := width * 2 / 5
	t.buildLighthouse(place(at), topAt(at)+1)
}

func (t *scenery) buildLighthouse(x, foot int) {
	height := max(7, min(25, t.ground*2/5))
	top := foot - height
	for y := top; y < foot; y++ {
		half := 1
		if (y-top)*2 > height {
			half = 2 // wider lower half
		}
		c := towerWall
		if v := (y - top) * 5 / height; v == 1 || v == 3 {
			c = towerBand
		}
		t.fill(x-half, y, half*2+1, 1, c)
		t.paint(x+half, y, c.scale(0.7))
	}
	t.fill(x-2, top-1, 5, 1, concrete)
	t.fill(x-1, top-3, 3, 2, hex(0xecd5a6))
	t.fill(x-1, top-4, 3, 1, concrete)
	t.fill(x, top-5, 1, 1, concrete)
	t.shine(x, top-2, 9, 1, lampLight, 0.32)
	t.lighthouse = &[2]int{x, top - 2}
}

// drawBeam draws the slowly rotating lighthouse beam, appearing longest when aimed sideways.
func (s *scene) drawBeam() {
	if s.lighthouse == nil {
		return
	}
	facing := math.Cos(s.time * 2 * math.Pi / 9)
	reach := math.Abs(facing) * (float64(s.w)*0.35 + 14)
	step := 1
	if facing < 0 {
		step = -1
	}
	for i := 2; i < int(reach); i++ {
		half := 0.4 + float64(i)*0.07
		for dy := -int(half); dy <= int(half); dy++ {
			x, y := s.lighthouse[0]+step*i, s.lighthouse[1]+dy
			if y < s.ground {
				v := 0.24 * (1 - float64(i)/reach) * math.Abs(facing)
				s.out.blend(x, y, lampLight, dither(v, 24, x, y))
			}
		}
	}
}

func (s *scene) drawBoats() {
	bob := int(math.Round(math.Sin(s.swell*2.2) * 0.7))
	for _, b := range s.boats {
		boat.each(func(x, y int, c rgb) {
			px, py := b[0]+x, b[1]+y+bob
			s.out.set(px, py, add(c, s.glow.at(px, py).scale(0.3)))
		})
	}
}

type waveRow struct {
	invScale    float64
	phaseA      float64
	phaseB      float64
	crestAlpha  float64
	moonGlint   bool
	glintCenter float64
	glintHalf   float64
	glintAlpha  float64
}

func (s *scene) newWaveRow(y int, ripple float64) waveRow {
	down := float64(y - s.ground)
	w := waveRow{
		invScale:   1 / (1 + down*0.12),
		phaseA:     ripple*1.6 + down*2.1,
		phaseB:     -ripple*1.1 + down*4.7,
		crestAlpha: 0.14 + 0.16*clamp01(down/12),
	}
	if s.clear > 0 && math.Sin(down*3.7+ripple*1.4) <= 0.45 {
		w.moonGlint = true
		w.glintCenter = float64(s.moonX+len(moon)/2) + math.Sin(down*2.4+ripple*2)*(0.8+down*0.12)
		w.glintHalf = 1 + down*0.2*(0.3+0.7*math.Abs(math.Sin(down*1.7+ripple*1.3)))
		w.glintAlpha = (0.36 - 0.14*clamp01(down/25)) * s.clear
	}
	return w
}

func (s *scene) drawWave(x, y int, w waveRow) {
	u := float64(x) * w.invScale
	if math.Sin(u*0.9+w.phaseA)+math.Sin(u*0.48+w.phaseB) > 1.4 {
		s.out.blend(x, y, seaCrest, w.crestAlpha)
	}
	if w.moonGlint && math.Abs(float64(x)-w.glintCenter) < w.glintHalf {
		s.out.blend(x, y, spritePalette['m'], w.glintAlpha)
	}
}
