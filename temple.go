package main

import (
	"math"
	"math/rand/v2"
)

var (
	roofTile     = hex(0x182039)
	roofGroove   = hex(0x12182e)
	roofRidge    = hex(0x343e63)
	eaveShade    = hex(0x3a2c38)
	timber       = hex(0x3c2830)
	timberDark   = hex(0x281d2b)
	plaster      = hex(0x3c4462)
	shoji        = hex(0x735c40)
	shojiDim     = hex(0x57463b)
	altarGlow    = hex(0xa07f50)
	stone        = hex(0x2c3451)
	stoneDark    = hex(0x1f2640)
	gravel       = hex(0x20273f)
	moss         = hex(0x1b2a34)
	pineNeedles  = hex(0x1a2b35)
	pineTop      = hex(0x2c4048)
	pineTrunk    = hex(0x231f30)
	lanternStone = hex(0x3f496c)
	lanternShade = hex(0x283150)
	lanternFire  = hex(0xc79d63)
)

// buildTemple builds a temple at night with a lantern-lined approach to the main hall and a five-story pagoda.
func (t *scenery) buildTemple(rng *rand.Rand) {
	t.raiseMountains(rng, 0.6, 1.2, farMountain)
	t.raiseMountains(rng, 0.34, 0.6, nearMountain)

	hall := max(9, min(t.w*7/10, t.ground*23/20)) | 1 // eave-to-eave width
	pagoda := max(7, t.ground*34/100) | 1
	center, side := t.w/2, 0
	if t.w >= 70 {
		hall = min(hall, t.w*56/100|1)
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
		edge := (center + hall/2 + t.w) / 2 // the side of the hall away from the pagoda
		if center < side {
			edge = (center - hall/2) / 2
		}
		t.plantPine(edge, t.ground+1, t.ground*2/5)
	}
	t.buildHall(center, hall)
	t.layApproach(rng, center, hall)
}

// buildWall runs a white plaster wall topped with roof tiles along the back of the grounds.
func (t *scenery) buildWall() {
	height := max(3, min(8, t.ground/9))
	top := t.ground - height
	t.fill(0, top, t.w, height, plaster.scale(0.62))
	t.fill(0, top, t.w, 1, roofRidge.scale(0.8))
	t.fill(0, top+1, t.w, 1, roofGroove)
	t.fill(0, t.ground-1, t.w, 1, stoneDark)
}

// roof is the front view of a tiled roof. Depth runs from 0 at the ridge to 1 at the eave.
type roof struct {
	center, eave int     // middle column and eave row
	half         int     // half the eave width
	height       float64 // rows from ridge to eave
	lift         float64 // rows the eave corners sweep upward
	outline      func(u float64) float64
}

// span returns the top and bottom rows of the roof at dx columns from its center.
func (r roof) span(dx int) (top, bottom int) {
	u := math.Abs(float64(dx)) / float64(max(1, r.half))
	rise := r.lift * math.Pow(u, 4)
	depth := r.outline(u)
	bottom = r.eave - int(math.Round(rise))
	return min(bottom, r.eave-int(math.Round(r.height*(1-depth)+rise*depth))), bottom
}

// sweep is the concave slope of a tiled roof from u = 0 at the top to 1 at the eave.
func sweep(u float64) float64 { return 1 - math.Pow(1-clamp01(u), 1.75) }

// layRoof covers the roof with tiles, edged by a light ridge and eave over a shaded underside.
func (t *scenery) layRoof(r roof) {
	for dx := -r.half; dx <= r.half; dx++ {
		top, bottom := r.span(dx)
		for y := top; y <= bottom; y++ {
			line := (dx + 3*r.half) % 3
			c := roofTile
			if line == 0 && r.height >= 4 {
				c = roofGroove
			}
			c = mix(c, skyBands[5], 0.3*float64(r.eave-y)/math.Max(1, r.height))
			if y == top || y == bottom {
				c = roofRidge
			}
			t.paintTop(r.center+dx, y, c, 0.5+0.16*float64(line/2))
		}
		if abs(dx) < r.half {
			t.paint(r.center+dx, bottom+1, eaveShade)
		}
	}
}

// buildHall builds a hip-and-gable main hall with light glowing through its shoji screens.
func (t *scenery) buildHall(center, width int) {
	scale := min(t.ground, width*20/23) // keeps the proportions on narrow screens
	base := max(1, scale/18)
	wall := max(4, scale/6, min(7, scale/4)) // tall enough on small screens to show the screens' light
	floor := t.ground - base
	eave := floor - wall
	body := width * 34 / 100 // half the wall width

	t.fill(center-body-3, floor, body*2+7, base, stone)
	t.fill(center-body-3, floor, body*2+7, 1, roofRidge)
	t.raiseScreens(center, eave, floor, body)

	const ridgeEnd, gableFoot, gableDepth = 0.47, 0.57, 0.46
	r := roof{
		center: center, eave: eave, half: width / 2,
		height: float64(max(3, scale*27/100)), lift: float64(width) / 30,
		outline: func(u float64) float64 {
			switch {
			case u < ridgeEnd:
				return 0
			case u < gableFoot:
				return gableDepth * math.Pow((u-ridgeEnd)/(gableFoot-ridgeEnd), 0.6)
			}
			return gableDepth + (1-gableDepth)*sweep((u-gableFoot)/(1-gableFoot))
		},
	}
	t.layRoof(r)
	top, _ := r.span(0)
	end := int(ridgeEnd * float64(r.half))
	t.fill(center-end, top-1, end*2+1, 1, roofRidge)
	for _, side := range []int{-1, 1} { // ridge-end tiles (onigawara)
		t.fill(center+side*end, top-2, 1, 2, roofRidge)
	}

	if r.height >= 16 { // ridges running down beside the gables
		for down := 1; down < int(gableDepth*r.height)+2; down++ {
			v := float64(down) / (gableDepth * r.height)
			dx := int(math.Round(float64(r.half)*(ridgeEnd+(gableFoot-ridgeEnd)*math.Pow(v, 1.67)))) - 4
			t.paintTop(center-dx, top+down, roofRidge, 0.66)
			t.paintTop(center+dx, top+down, roofRidge, 0.66)
		}
	}

	steps := max(2, width/11)
	for i := range base + 1 { // front stone steps
		t.fill(center-steps-i, floor+i, steps*2+1+i*2, 1, mix(stone, roofRidge, 0.7*float64((i+1)%2)))
	}
	t.shine(center, floor, body+6, float64(wall)/float64(body+6), lampLight, 0.14)
	t.shine(center, t.ground+2, body, 0.3, lampLight, 0.15)
}

// raiseScreens raises the hall front: an open sanctuary flanked by paper screens between pillars.
func (t *scenery) raiseScreens(center, eave, floor, body int) {
	t.fill(center-body, eave, body*2+1, floor-eave, timberDark)
	bay := max(3, body*2/7) // pillar spacing
	for dx := -body; dx <= body; dx++ {
		in := (dx + bay/2 + bay*100) % bay // columns from the pillar on the left
		for y := eave + 3; y < floor-1; y++ {
			c := shoji
			switch {
			case in == 0 || abs(dx) == body:
				c = timber
			case abs(dx) < bay/2+1:
				c = altarGlow
			case bay >= 5 && in == (bay+1)/2, (y-eave)%4 == 2: // screen frames
				c = shojiDim
			}
			t.paint(center+dx, y, c)
		}
	}
	t.fill(center-body-2, floor-1, body*2+5, 1, timber)
}

// buildPagoda builds a five-story pagoda tapering toward the top.
func (t *scenery) buildPagoda(center, width int) {
	const floors = 5
	total := t.ground * 88 / 100
	spire := total / 4
	each := max(2, (total-spire)/floors)
	base := t.ground - 1
	t.fill(center-width/3, base, width/3*2+1, 1, stone)
	for i := range floors {
		foot := base - i*each
		half := int(math.Round(float64(width) / 2 * (1 - 0.075*float64(i))))
		body := max(1, half*9/20)
		height := max(1, each*2/5)
		eave := foot - (each - height)
		reach := (float64(body) + 1) / float64(half) // the next story covers the middle of the roof
		if i == floors-1 {
			height, reach = height+max(1, each/5), 0.1
		}
		t.fill(center-body, eave, body*2+1, foot-eave, timber)
		t.fill(center-body+1, eave+2, body*2-1, foot-eave-3, timberDark)
		t.fill(center-body/3, eave+2, body/3*2+1, foot-eave-3, shojiDim)
		t.fill(center-body-1, foot-1, body*2+3, 1, timber.scale(0.8)) // veranda
		t.layRoof(roof{
			center: center, eave: eave, half: half,
			height: float64(height), lift: float64(half) / 9,
			outline: func(u float64) float64 { return sweep((u - reach) / (1 - reach)) },
		})
	}
	tip := base - floors*each - spire
	t.fill(center, tip, 1, spire+1, roofRidge)
	for y := tip + 3; y < tip+spire-2; y += 2 { // spire rings (sorin)
		t.fill(center-1, y, 3, 1, roofRidge)
	}
	t.shine(center, base-each/2, width/2+3, 0.6, lampLight, 0.1)
}

// plantPine plants a trained pine: a leaning trunk carrying flat clouds of needles.
func (t *scenery) plantPine(x, foot, height int) {
	trunk := func(up int) int { // column of the trunk at up rows above the foot
		return x + int(math.Round(float64(height)*0.08*math.Sin(float64(up)/float64(height)*5)))
	}
	for up := range height * 9 / 10 {
		t.fill(trunk(up), foot-up, 1+height/24, 1, pineTrunk)
	}
	for _, cloud := range []struct{ up, half, side float64 }{
		{0.38, 0.27, 1}, {0.52, 0.25, -1}, {0.66, 0.2, 1}, {0.79, 0.16, -1}, {0.9, 0.14, 0},
	} {
		foot, half := foot-int(cloud.up*float64(height)), max(2, int(cloud.half*float64(height)))
		thick := max(2, half/2)
		middle := trunk(int(cloud.up*float64(height))) + int(cloud.side*float64(half)*0.6)
		for dx := -half; dx <= half; dx++ {
			u := float64(dx) / (float64(half) + 0.5)
			rows := int(math.Ceil(float64(thick) * math.Sqrt(1-u*u)))
			t.fill(middle+dx, foot-rows+1, 1, rows, pineNeedles)
			t.paintTop(middle+dx, foot-rows+1, pineTop, 0.5)
		}
	}
}

// lanternParts stacks a stone lantern from top to bottom. Each part ends at a
// fraction of the height, with half-widths as fractions of the height.
var lanternParts = []struct {
	end, top, bottom float64
	color            rgb
}{
	{0.10, 0.03, 0.06, lanternStone},   // jewel
	{0.34, 0.08, 0.30, lanternStone},   // roof
	{0.52, 0.13, 0.13, lanternShade},   // fire box
	{0.60, 0.20, 0.20, lanternStone},   // platform
	{0.88, 0.075, 0.075, lanternShade}, // shaft
	{1.01, 0.18, 0.18, lanternStone},   // pedestal
}

// placeLantern places a lit stone lantern of the given height with its base at (x, foot).
func (t *scenery) placeLantern(x, foot, size int) {
	tall := float64(size)
	part, start := 0, 0.0
	for i := range size {
		v := (float64(i) + 0.5) / tall
		for v > lanternParts[part].end {
			start = lanternParts[part].end
			part++
		}
		p := lanternParts[part]
		half := int(math.Round(tall * (p.top + (p.bottom-p.top)*(v-start)/(p.end-start))))
		y := foot - size + i
		for dx := -half; dx <= half; dx++ {
			switch {
			case part < 2:
				t.paintTop(x+dx, y, p.color, 0.5)
			case part == 2 && abs(dx) <= max(0, half-1):
				t.paint(x+dx, y, lanternFire)
			default:
				t.paint(x+dx, y, p.color)
			}
		}
	}
	t.shine(x, foot-size*3/5, size+2, 1, lampLight, 0.17)
	t.shine(x, foot, size+4, 0.35, lampLight, 0.22)
}

// layApproach lays a flagstone path widening toward the foreground across a
// gravel-and-moss garden, with pairs of lanterns spaced evenly along it.
func (t *scenery) layApproach(rng *rand.Rand, center, hall int) {
	top := max(3, hall/11) // half the width of the path at the hall
	depth := t.h - t.ground
	horizon := math.Max(4, float64(t.ground)/6)                                 // rows from the hall's foot up to eye level
	scaleAt := func(down float64) float64 { return (down + horizon) / horizon } // size relative to the hall's distance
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

	joint, slab, row := 0, 2, 0
	for y := t.ground; y < t.h; y++ {
		down := y - t.ground
		half := float64(top) * scaleAt(float64(down))
		seam := down == joint
		if seam {
			joint, slab, row = joint+slab, slab+1, row+1
		}
		for dx := -int(half); dx <= int(half); dx++ {
			c, gloss := mix(stone, stoneDark, 0.3+0.5*float64(down)/float64(depth)), 0.3
			across := (float64(dx)/half+1)*2 + 0.5*float64(row%2) // four slabs, staggered by row
			if seam || (across-math.Floor(across))*half/2 < 1 {
				c, gloss = gravel.scale(0.8), 0.15
			}
			if abs(dx) == int(half) {
				c, gloss = roofRidge, 0.2 // curbstone
			}
			t.setFloor(center+dx, y, c, gloss, false)
		}
	}
	last := -3
	for near := 0.76; near > 0.15; near -= 0.17 { // distance from the viewer, 1 at the hall
		down := int(horizon/near - horizon)
		size := max(5, int(float64(hall)/15/near))
		if t.ground+down-size >= t.h {
			break
		}
		if down < last+3 {
			continue // would merge with the pair behind it
		}
		last = down
		out := int(float64(top)/near) + 2 + size*3/10
		t.placeLantern(center-out, t.ground+down, size)
		t.placeLantern(center+out, t.ground+down, size)
	}
}
