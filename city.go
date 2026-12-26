package main

import "math/rand/v2"

// buildCity builds a night cityscape with distant and foreground buildings, streetlights, and vending machines.
func (t *scenery) buildCity(rng *rand.Rand) {
	t.buildFar(rng)
	t.buildNear(rng)
	t.placeLights(rng)
	t.layAsphalt(rng)
}

func (t *scenery) buildFar(rng *rand.Rand) {
	for x := -rng.IntN(6); x < t.w; {
		width := 6 + rng.IntN(12)
		height := int(float64(t.ground) * (0.4 + 0.35*rng.Float64()))
		top := t.ground - height
		for px := x; px < x+width; px++ {
			t.farSnow = append(t.farSnow, farSnow{px, top, 0.25})
			t.paintFar(px, top, farWall)
		}
		for y := top + 2; y < t.ground-2; y += 3 {
			for px := x + 1; px < x+width-1; px += 2 {
				if rng.Float64() < 0.13 {
					t.sky.set(px, y, farWindow)
				}
			}
		}
		x += width + rng.IntN(3)
	}
}

func (t *scenery) buildNear(rng *rand.Rand) {
	neonAt := 14 + rng.IntN(20)
	for x := -rng.IntN(8); x < t.w; {
		width := 10 + rng.IntN(11)
		height := int(float64(t.ground) * (0.22 + 0.4*rng.Float64()))
		top := t.ground - height
		wall := nearWalls[rng.IntN(len(nearWalls))]
		t.fill(x, top, width, height, wall)
		t.fill(x, top, width, 1, mix(wall, skyBands[5], 0.45))
		t.fill(x, top, 1, height, mix(wall, skyBands[5], 0.2))
		t.buildRoof(rng, x, top, width, wall)

		windowWidth := 1 + rng.IntN(2)
		for wy := top + 3; wy+2 < t.ground-2; wy += 4 {
			for wx := x + 2; wx+windowWidth < x+width; wx += windowWidth + 2 {
				t.windows = append(t.windows, window{
					x: wx, y: wy, w: windowWidth, h: 2,
					lit:   rng.Float64() < 0.24,
					color: windowsLit[rng.IntN(len(windowsLit))],
				})
				t.paintWindow(t.windows[len(t.windows)-1])
			}
		}
		if x >= neonAt && height > 14 {
			t.hangNeon(x, top+3, neonColors[rng.IntN(len(neonColors))])
			neonAt = x + 50 + rng.IntN(40)
		}
		x += width + rng.IntN(4)
	}
}

func (t *scenery) buildRoof(rng *rand.Rand, x, top, width int, wall rgb) {
	switch rng.IntN(4) {
	case 0: // antenna
		ax := x + 2 + rng.IntN(width-4)
		t.fill(ax, top-5, 1, 5, wall)
		t.fill(ax-1, top-3, 3, 1, wall)
		t.beacons = append(t.beacons, [2]int{ax, top - 6})
	case 1: // water tower
		tx := x + 1 + rng.IntN(width-6)
		t.fill(tx, top-4, 5, 3, wall)
		t.fill(tx, top-4, 5, 1, mix(wall, skyBands[5], 0.35))
		t.fill(tx+1, top-1, 1, 1, wall)
		t.fill(tx+3, top-1, 1, 1, wall)
	case 2: // penthouse
		t.fill(x+width/2-2, top-2, 5, 2, wall)
	}
}

func (t *scenery) paintWindow(w window) {
	c := windowOff
	if w.lit {
		c = w.color
	}
	t.fill(w.x, w.y, w.w, w.h, c)
}

// hangNeon hangs a vertical neon sign on the left edge of a wall.
func (t *scenery) hangNeon(x, y int, c rgb) {
	const width, height = 5, 11
	t.fill(x-1, y, width, height, hex(0x0a0d1e))
	for i := range height {
		if i == 0 || i == height-1 {
			t.fill(x-1, y+i, width, 1, c)
			continue
		}
		t.paint(x-1, y+i, c)
		t.paint(x-1+width-1, y+i, c)
	}
	// illegible glyph-like marks
	for _, d := range [][2]int{{1, 2}, {2, 2}, {3, 2}, {2, 3}, {1, 5}, {3, 5}, {2, 6}, {1, 8}, {2, 8}, {3, 8}} {
		t.paint(x-1+d[0], y+d[1], mix(c, hex(0xffffff), 0.3))
	}
	t.shine(x+1, y+height/2, 13, 1, c, 0.2)
}

func (t *scenery) placeLights(rng *rand.Rand) {
	count := max(1, t.w/80)
	span := t.w / count
	for i := range count {
		x := i*span + span*3/5 + rng.IntN(5) - 2
		t.placeLamp(x)
		if i%2 == 0 {
			t.placeVendingMachine(x + 9)
		}
	}
}

// toggleWindow flips the light of one random window.
func (t *scenery) toggleWindow(rng *rand.Rand) {
	if len(t.windows) == 0 {
		return
	}
	w := &t.windows[rng.IntN(len(t.windows))]
	// Skip windows covered by signs, lamps, or vending machines so we do not paint over them.
	expected := windowOff
	if w.lit {
		expected = w.color
	}
	for y := w.y; y < w.y+w.h; y++ {
		for x := w.x; x < w.x+w.w; x++ {
			if t.near.inside(x, y) && t.near.at(x, y) != expected {
				return
			}
		}
	}
	w.lit = !w.lit
	t.paintWindow(*w)
}
