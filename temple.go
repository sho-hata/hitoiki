package main

import (
	"math"
	"math/rand/v2"
)

var (
	roofTile   = hex(0x182039)
	roofGroove = hex(0x12182e)
	roofRidge  = hex(0x343e63)
	eaveShade  = hex(0x3a2c38)
	timber     = hex(0x3c2830)
	timberDark = hex(0x281d2b)
	plaster    = hex(0x3c4462)
	shoji      = hex(0x735c40)
	shojiDim   = hex(0x57463b)
	altarGlow  = hex(0xa07f50)
	paperRed   = hex(0x80403f)
	stone      = hex(0x2c3451)
	stoneDark  = hex(0x1f2640)
	gravel     = hex(0x20273f)
	moss       = hex(0x1b2a34)
)

var lanternSmall = sprite{
	"..h..",
	".hhh.",
	"hhhhh",
	".HiH.",
	".hhh.",
	"..H..",
	"..H..",
	".hhh.",
}

var lanternLarge = sprite{
	"....h....",
	"...hhh...",
	"..hhhhh..",
	".hhhhhhh.",
	"hHHHHHHHh",
	"..HiiiH..",
	"..HiiiH..",
	"..HiiiH..",
	".hhhhhhh.",
	"...HHH...",
	"...hHH...",
	"...hHH...",
	"..hhHHH..",
	".hhhhhhh.",
}

// buildTemple builds a temple at night with a lantern-lined approach to the main hall and a five-story pagoda.
func (t *scenery) buildTemple(rng *rand.Rand) {
	t.raiseMountains(rng, 0.6, 1.2, farMountain)
	t.raiseMountains(rng, 0.34, 0.6, nearMountain)

	hall := max(9, min(t.w*46/100, t.ground*23/20)) | 1 // eave-to-eave width
	pagoda := max(7, t.ground*3/10) | 1
	center, side := t.w/2, 0
	if t.w >= 70 {
		center, side = t.w*61/100, t.w*19/100
		if rng.IntN(2) == 0 {
			center, side = t.w-1-center, t.w-1-side
		}
	}

	for x := -rng.IntN(5); x < t.w; x += 4 + rng.IntN(5) { // cedar grove surrounding the grounds
		height := t.tall(rng, 0.2, 0.42)
		t.plantCedar(x, height, 2+height/9)
	}
	t.buildWall()
	if side > 0 {
		t.buildPagoda(side, pagoda)
	}
	t.buildHall(center, hall)
	for x := center % 26; x < t.w; x += 26 {
		clearOf := func(at, width int) bool { return abs(x-at) > width/2+3 }
		if clearOf(center, hall*3/4) && (side == 0 || clearOf(side, pagoda*3/4)) {
			t.placeLantern(lanternSmall, x, t.ground+1)
		}
	}
	t.layApproach(rng, center, max(3, hall/11))
}

// buildWall runs a white plaster wall topped with roof tiles along the back of the grounds.
func (t *scenery) buildWall() {
	height := max(3, min(8, t.ground/9))
	top := t.ground - height
	t.fill(0, top, t.w, height, plaster.scale(0.62))
	t.fill(0, top, t.w, 1, roofRidge.scale(0.8))
	t.fill(0, top+1, t.w, 1, roofGroove)
	t.fill(0, t.ground-1, t.w, 1, stoneDark)
	for x := 5; x < t.w; x += 13 {
		t.fill(x, top+2, 1, height-3, timberDark)
	}
}

// layRoof draws a curved tiled roof from ridge row top to eave row eave.
// halfAt returns half the roof width at normalized height v (0..1).
func (t *scenery) layRoof(center, top, eave int, halfAt func(v float64) float64) {
	height := max(1, eave-top)
	widest := halfAt(1)
	for y := top; y <= eave; y++ {
		half := int(math.Round(halfAt(float64(y-top) / float64(height))))
		for dx := -half; dx <= half; dx++ {
			c := roofTile
			if (dx+1000)%3 == 0 {
				c = roofGroove
			}
			c = mix(c, skyBands[5], 0.3*(1-float64(y-top)/float64(height)))
			if y == top || abs(dx) == half {
				c = roofRidge
			}
			t.paintTop(center+dx, y, c, 0.5+0.16*float64((dx+1000)%3/2))
		}
	}
	// The eaves sweep upward toward the corners.
	lift := func(dx int) int {
		u := math.Abs(float64(dx)) / math.Max(1, widest)
		return int(math.Round(math.Pow(u, 5) * (1 + widest/18)))
	}
	reach := int(math.Round(widest)) + 1
	for dx := -reach; dx <= reach; dx++ {
		t.paint(center+dx, eave-lift(dx), roofRidge)
		if abs(dx) < reach-1 {
			t.paint(center+dx, eave+1-lift(dx), eaveShade)
		}
	}
}

// buildHall builds a hip-and-gable main hall with light glowing through its shoji screens.
func (t *scenery) buildHall(center, width int) {
	base := max(1, t.ground/18)
	wall := max(3, t.ground/6)
	floor := t.ground - base
	eave := floor - wall
	top := eave - max(3, t.ground*27/100)
	half := float64(width) / 2

	body := width * 34 / 100 // half the wall width
	t.fill(center-body-3, floor, body*2+7, base, stone)
	t.fill(center-body-3, floor, body*2+7, 1, roofRidge)
	t.fill(center-body, eave, body*2+1, wall, timberDark)
	bay := max(3, body*2/7) // pillar spacing
	for dx := -body; dx <= body; dx++ {
		for y := eave + 2; y < floor; y++ {
			column := (dx+bay/2+bay*100)%bay == 0
			c := shoji
			switch {
			case column || abs(dx) == body:
				c = timber
			case abs(dx) < bay/2+1: // open central sanctuary
				c = altarGlow
			case y == floor-1:
				c = timber
			case (dx+bay*100)%2 == 0 && (y-eave)%3 == 0:
				c = shojiDim
			}
			t.paint(center+dx, y, c)
		}
	}
	t.fill(center-body-2, floor-1, body*2+5, 1, timber)

	t.layRoof(center, top, eave, func(v float64) float64 {
		if v < 0.42 {
			return half * (0.5 + 0.1*v)
		}
		return half * (0.55 + 0.45*math.Pow((v-0.42)/0.58, 1.35))
	})
	for _, side := range []int{-1, 1} { // ridge-end tiles (onigawara)
		t.fill(center+side*int(half*0.5), top-1, 1, 2, roofRidge)
	}
	if wall > 7 { // hanging paper lantern at the entrance
		t.fill(center-1, eave+2, 3, 5, paperRed)
		t.fill(center-1, eave+2, 3, 1, timberDark)
		t.fill(center-1, eave+6, 3, 1, timberDark)
	}

	steps := max(2, width/11)
	for i := range base + 1 { // front stone steps
		t.fill(center-steps-i, floor+i, steps*2+1+i*2, 1, mix(stone, roofRidge, 0.7*float64((i+1)%2)))
	}
	t.shine(center, floor-wall/2, wall*2+4, 0.8, lampLight, 0.13)
	t.shine(center, floor, body+8, 0.42, lampLight, 0.11)
	t.shine(center, t.ground+2, body, 0.3, lampLight, 0.15)
}

// buildPagoda builds a five-story pagoda tapering toward the top.
func (t *scenery) buildPagoda(center, width int) {
	const floors = 5
	total := t.ground * 88 / 100
	spire := total / 5
	each := max(2, (total-spire)/floors)
	base := t.ground - 1
	t.fill(center-width/2+1, base, width-1, 1, stone)
	for i := range floors {
		foot := base - i*each
		half := float64(width) / 2 * (1 - 0.085*float64(i))
		body := int(half * 0.52)
		roof := max(1, each*45/100)
		eave := foot - (each - roof)
		t.fill(center-body, eave, body*2+1, foot-eave, timber)
		for dx := -body + 1; dx < body; dx++ {
			for y := eave + 2; y < foot-1; y++ {
				c := timberDark
				if abs(dx) <= body/3 {
					c = shoji.scale(0.85)
				}
				t.paint(center+dx, y, c)
			}
		}
		t.fill(center-body-1, foot-1, body*2+3, 1, timber.scale(0.8)) // veranda
		t.layRoof(center, eave-roof, eave, func(v float64) float64 {
			return half * (0.42 + 0.58*math.Pow(v, 1.5))
		})
		t.shine(center, eave+2, 7, 0.8, lampLight, 0.08)
	}
	tip := base - floors*each - spire
	t.fill(center, tip, 1, spire+1, roofRidge)
	for y := tip + 3; y < tip+spire-2; y += 2 { // spire rings (sorin)
		t.fill(center-1, y, 3, 1, roofRidge)
	}
}

// placeLantern places a lit stone lantern with its base at (x, foot).
func (t *scenery) placeLantern(shape sprite, x, foot int) {
	size := len(shape)
	left, top := x-len(shape[0])/2, foot-size
	shape.each(func(px, py int, c rgb) {
		if py <= size*2/7 { // cap
			t.paintTop(left+px, top+py, c, 0.5)
		} else {
			t.paint(left+px, top+py, c)
		}
	})
	t.shine(x, top+size*2/5, size+2, 1, lampLight, 0.17)
	t.shine(x, foot, size+4, 0.35, lampLight, 0.22)
}

// layApproach lays a flagstone path widening toward the foreground across a gravel-and-moss garden.
func (t *scenery) layApproach(rng *rand.Rand, center, top int) {
	depth := t.h - t.ground
	halfAt := func(down float64) float64 { return float64(top) + down*0.62 }
	for y := t.ground; y < t.h; y++ {
		down := float64(y - t.ground)
		for x := range t.w {
			c := gravel
			if math.Sin(float64(x)*0.09+down*0.4)+math.Sin(float64(x)*0.21-down*0.7) > 0.7+bayer(x, y)*0.6 {
				c = moss
			}
			t.setFloor(x, y, mix(c, c.scale(0.6), down/float64(depth)), 0.12, false)
		}
	}
	t.placePuddles(rng)

	joint, slab := 0, 2
	for y := t.ground; y < t.h; y++ {
		down := y - t.ground
		half := halfAt(float64(down))
		seam := down == joint
		if seam {
			joint, slab = joint+slab, slab+1
		}
		for dx := -int(half); dx <= int(half); dx++ {
			c, gloss := mix(stone, stoneDark, 0.3+0.5*float64(down)/float64(depth)), 0.42
			u := float64(dx) / half * 2.5 // five flagstones across
			if seam || math.Abs(u-math.Round(u-0.5)-0.5) < 1.25/half {
				c, gloss = gravel.scale(0.8), 0.15
			}
			if abs(dx) == int(half) {
				c, gloss = roofRidge.scale(0.7), 0.2 // curbstone
			}
			t.setFloor(center+dx, y, c, gloss, false)
		}
	}
	for down, gap := 4, 6; down < depth+4; down, gap = down+gap, gap*8/5 {
		shape := lanternSmall
		if down > 11 {
			shape = lanternLarge
		}
		out := int(halfAt(float64(down))) + 3 + len(shape[0])/2
		t.placeLantern(shape, center-out, t.ground+down)
		t.placeLantern(shape, center+out, t.ground+down)
	}
}
