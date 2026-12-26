package main

import (
	"math"
	"math/rand/v2"
)

var (
	farMountain  = hex(0x1a2140)
	nearMountain = hex(0x0f152b)
	woods        = hex(0x0a0f20)
	cedar        = hex(0x0f1729)
	wire         = hex(0x2e3859)

	paddyWater = hex(0x151c38)
	paddyRidge = hex(0x2c3a48)
	seedling   = hex(0x3a5a50)
)

const poleSpan = 38 // spacing between utility poles

var farmhouse = sprite{
	"........TTTTT........",
	"......TtttttttT......",
	"....TtttttttttttT....",
	"..TtttttttttttttttT..",
	"TtttttttttttttttttttT",
	"..ppppppppppppppppp..",
	"..pLLpLLpppLLpLLpdp..",
	"..pLLpLLpppLLpLLpdp..",
	"..pLLpLLpppLLpLLpdp..",
	"..ppppppppppppppppp..",
}

// buildPaddy builds mountain-ringed rice paddies with farmhouses, cedars, and utility poles.
func (t *scenery) buildPaddy(rng *rand.Rand) {
	t.raiseMountains(rng, 0.66, 1.3, farMountain)
	t.raiseMountains(rng, 0.42, 0.8, nearMountain)
	t.raiseMountains(rng, 0.13, 0.2, woods)
	t.stringPoles(rng)

	count := max(1, t.w/100)
	span := t.w / count
	for i := range count {
		x := i*span + span/8 + rng.IntN(max(1, span/8))
		t.plantCedars(rng, x-9, 2)
		t.plantCedars(rng, x+len(farmhouse[0])+1, 2+rng.IntN(2))
		top := t.ground - len(farmhouse)
		farmhouse.each(func(px, py int, c rgb) { t.paint(x+px, top+py, c) })
		t.shine(x+10, top+7, 13, 0.7, lampLight, 0.13)
	}
	for i := range max(1, t.w/160) {
		x := i*160 + min(160, t.w)*7/10 + rng.IntN(6)
		for v := (x - t.poleAt) % poleSpan; v < 11 || v > poleSpan-6; v = (x - t.poleAt) % poleSpan {
			x++ // nudge clear of the utility pole
		}
		t.placeLamp(x)
		t.placeVendingMachine(x + 6)
	}
	t.floodPaddies(rng)
}

// raiseMountains layers triangle waves into a mountain range. height is the
// fraction of the horizon height; scale stretches the mountain width.
func (t *scenery) raiseMountains(rng *rand.Rand, height, scale float64, c rgb) {
	var phase [3]float64
	for i := range phase {
		phase[i] = rng.Float64() * 2
	}
	fold := func(v float64) float64 { return math.Abs(math.Mod(v, 2) - 1) }
	for x := range t.w {
		u := float64(x) / scale
		peak := 0.55*fold(u/48+phase[0]) + 0.3*fold(u/19+phase[1]) + 0.15*fold(u/7+phase[2])
		rise := float64(t.ground) * height * (0.35 + 0.65*peak)
		top := t.ground - int(rise)
		t.paintFar(x, top, c)
		// Higher peaks accumulate deeper snow.
		for d := range int(rise * 0.35 * peak) {
			fade := 1 - float64(d)/(rise*0.35*peak)
			t.farSnow = append(t.farSnow, farSnow{x, top + d, dither(fade*0.6, 5, x, top+d)})
		}
	}
}

func (t *scenery) plantCedars(rng *rand.Rand, x, count int) {
	for range count {
		t.plantCedar(x+3, 8+rng.IntN(max(1, min(9, t.ground/5+1))), 3)
		x += 4 + rng.IntN(2)
	}
}

// plantCedar plants a cedar centered at x, spreading roughly spread pixels to each side at the base.
func (t *scenery) plantCedar(x, height, spread int) {
	for i := range height {
		half := i * spread / height
		if i%3 == 2 {
			half++ // tiered branches
		}
		t.fill(x-half, t.ground-height+i, half*2+1, 1, mix(cedar, skyBands[5], 0.12*float64(i%3/2)))
	}
}

// stringPoles places utility poles connected by sagging wires.
func (t *scenery) stringPoles(rng *rand.Rand) {
	top := t.ground - max(6, min(26, t.ground*11/20))
	t.poleAt = rng.IntN(poleSpan) - poleSpan
	for x := t.poleAt; x < t.w+poleSpan; x += poleSpan {
		t.fill(x, top, 1, t.ground-top, mix(pole, farWall, 0.4))
		t.fill(x-2, top+1, 5, 1, mix(pole, farWall, 0.3))
		t.fill(x-1, top+4, 3, 1, mix(pole, farWall, 0.4))
		for i := range poleSpan {
			u := float64(i) / poleSpan
			sag := int(math.Round(4 * 3.4 * u * (1 - u)))
			t.sky.set(x+i, top+sag, wire)
			t.sky.set(x+i, top+3+sag, wire)
		}
	}
}

// floodPaddies fills ridged rice paddies with rows of seedlings, using lines
// converging toward a vanishing point for perspective.
func (t *scenery) floodPaddies(rng *rand.Rand) {
	depth := t.h - t.ground
	t.mirror = float64(t.ground) / float64(depth) * 0.95 // reflect the entire sky
	vanish := float64(t.w)*(0.35+0.3*rng.Float64()) + 0.5
	ridges := map[int]bool{}
	for row, gap := 5, 7; row < depth; row, gap = row+gap, gap*3/2+1 {
		ridges[row] = true
	}
	for y := t.ground; y < t.h; y++ {
		down := y - t.ground
		scale := float64(down+8) / 8
		for x := range t.w {
			// Horizontal distance to the nearest perspective line from the vanishing point.
			toLine := func(spacing float64) float64 {
				u := (float64(x) - vanish) / (spacing * scale)
				return math.Abs(u-math.Round(u)) * spacing * scale
			}
			planted := down%2 == 0
			if down > 9 {
				planted = down%3 > 0 // foreground seedlings are 2 pixels tall
			}
			switch {
			case down < 2 || ridges[down] || toLine(19) < 0.7+float64(down)*0.05:
				t.setFloor(x, y, mix(paddyRidge, asphalt, float64(down)/float64(depth)*0.5), 0.06, false)
			case down > 2 && planted && toLine(1.9) < 0.55:
				t.setFloor(x, y, seedling, 0.1, false)
			default:
				t.setFloor(x, y, mix(paddyWater, paddyWater.scale(0.7), float64(down)/float64(depth)), 0.68, true)
			}
		}
	}
}
