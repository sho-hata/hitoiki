package main

import (
	"math"
	"math/rand/v2"
)

var (
	skyBands = []rgb{hex(0x0b0f20), hex(0x10162e), hex(0x161e3c), hex(0x1e2849), hex(0x2a3458), hex(0x3b4166)}

	cloudDark  = hex(0x0a0d20)
	cloudLight = hex(0x161d3d)

	farWall   = hex(0x1a2240)
	farWindow = hex(0x3f4b73)

	nearWalls  = []rgb{hex(0x0d1228), hex(0x11172f), hex(0x141a36)}
	windowOff  = hex(0x1b2344)
	windowsLit = []rgb{hex(0x947b55), hex(0x947b55), hex(0x856244), hex(0x968a72), hex(0x6796a6)}
	neonColors = []rgb{hex(0x9c5077), hex(0x468f92), hex(0x735ea6)}

	curb    = hex(0x333b5c)
	asphalt = hex(0x161c38)
	pole    = hex(0x4a547c)

	lampLight = hex(0xd9a667)
	vendLight = hex(0x7f9fd0)
)

type window struct {
	x, y, w, h int
	lit        bool
	color      rgb
}

// placeKind identifies the background scene.
type placeKind int

const (
	placeCity placeKind = iota
	placePaddy
	placeSea
	placeFactory
	placeTemple
	placeStation
	placeCount
)

// groundShare is the fraction of screen height occupied by ground or water.
var groundShare = [placeCount]float64{
	placeCity: 0.25, placePaddy: 0.36, placeSea: 0.38, placeFactory: 0.25, placeTemple: 0.3, placeStation: 0.55,
}

// scenery holds the static background layers, rebuilt on resize or scene change.
type scenery struct {
	place  placeKind
	w, h   int
	ground int // top row of the ground

	sky     *canvas
	near    *canvas // foreground buildings and structures
	solid   []bool  // opaque pixels in near
	glow    *canvas // additive light cast around light sources
	windows []window
	beacons [][2]int // blinking red warning lights

	floor     groundGrid
	mirror    float64 // sky rows stepped upward per ground row in reflections
	openWater bool    // open sea: always wavy, never accumulates snow

	drifts          []drift
	farSnow         []farSnow
	topSnow         []topSnow
	unpackedTopSnow []float32

	skyline      []int // highest distant-scenery row per column
	stars        []star
	milky        []milkyPixel
	moonX, moonY int

	chimneys   [][2]int // smoking chimney tips
	flares     [][2]int // flare-stack tips
	boats      [][2]int
	lighthouse *[2]int // lighthouse lantern
	poleAt     int     // x position of the leftmost utility pole
	viaduct    int     // rail row of the viaduct, or 0 if none
}

func newScenery(place placeKind, w, h int, rng *rand.Rand) *scenery {
	ground := h - max(1, int(float64(h)*groundShare[place]))
	t := &scenery{
		place:   place,
		w:       w,
		h:       h,
		ground:  ground,
		sky:     newCanvas(w, ground),
		near:    newCanvas(w, h),
		solid:   make([]bool, w*h),
		glow:    newCanvas(w, h),
		floor:   newGroundGrid(w, ground, h),
		mirror:  1.7,
		skyline: make([]int, w),
	}
	for x := range t.skyline {
		t.skyline[x] = t.ground
	}
	t.paintSky()
	switch place {
	case placeCity:
		t.buildCity(rng)
	case placePaddy:
		t.buildPaddy(rng)
	case placeSea:
		t.buildSea(rng)
	case placeFactory:
		t.buildFactory(rng)
	case placeTemple:
		t.buildTemple(rng)
	case placeStation:
		t.buildStation(rng)
	}
	t.packTopSnow()
	t.findDrifts()
	t.placeStars(rng)
	return t
}

// paintFar paints one column of distant scenery from top to ground, fading into haze near the bottom.
func (t *scenery) paintFar(x, top int, c rgb) {
	if x < 0 || x >= t.w {
		return
	}
	t.skyline[x] = min(t.skyline[x], max(0, top))
	for y := max(0, top); y < t.ground; y++ {
		haze := dither(float64(y-top)/float64(max(1, t.ground-top))*0.5, 4, x, y)
		t.sky.set(x, y, mix(c, skyBands[4], haze))
	}
}

func (t *scenery) addFarSnow(x, y int, amount float64) {
	if amount > 0 && t.sky.inside(x, y) {
		t.farSnow = append(t.farSnow, farSnow{x: int32(x), y: int32(y), amount: float32(amount)})
	}
}

func (t *scenery) paintSky() {
	last := len(skyBands) - 1
	for y := range t.ground {
		v := min(1.0, float64(y)/float64(max(1, t.ground))) * float64(last)
		for x := range t.w {
			t.sky.set(x, y, skyBands[min(last, int(v+bayer(x, y)))])
		}
	}
}

func (t *scenery) paint(x, y int, c rgb) {
	if t.near.inside(x, y) {
		i := y*t.w + x
		t.near.px[i] = c
		t.solid[i] = true
		if t.unpackedTopSnow != nil {
			t.unpackedTopSnow[i] = 0
		}
	}
}

// paintTop paints a snow-collecting surface; amount is the snow opacity at full cover.
func (t *scenery) paintTop(x, y int, c rgb, amount float64) {
	if t.near.inside(x, y) {
		t.paint(x, y, c)
		if t.unpackedTopSnow == nil {
			t.unpackedTopSnow = make([]float32, t.w*t.h)
		}
		t.unpackedTopSnow[y*t.w+x] = float32(amount)
	}
}

func (t *scenery) packTopSnow() {
	for i, amount := range t.unpackedTopSnow {
		if amount > 0 {
			t.topSnow = append(t.topSnow, topSnow{index: int32(i), amount: amount})
		}
	}
	t.unpackedTopSnow = nil
}

func (t *scenery) fill(x, y, w, h int, c rgb) {
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			t.paint(px, py, c)
		}
	}
}

func (t *scenery) placeLamp(x int) {
	height := max(8, min(30, t.ground*13/20))
	foot := t.ground + 1
	top := foot - height
	t.fill(x, top, 1, height+1, pole)
	t.fill(x-1, foot-2, 3, 3, pole)
	t.fill(x-5, top, 6, 1, pole)
	t.fill(x-7, top, 3, 1, mix(pole, lampLight, 0.3))
	t.fill(x-7, top+1, 3, 1, hex(0xecd5a6))

	t.addDrifts(x-7, top, 8, true)

	headX, headY := x-6, top+1
	t.shine(headX, headY, 11, 1, lampLight, 0.36)
	t.shine(headX, foot+(t.h-foot)/3, 19, 0.28, lampLight, 0.3)
	// cone of light spreading below the streetlight
	reach := foot - headY
	for y := headY + 1; y < foot; y++ {
		down := float64(y-headY) / float64(reach)
		half := 1.5 + down*float64(reach)*0.42
		for px := headX - int(half); px <= headX+int(half); px++ {
			edge := 1 - math.Abs(float64(px-headX))/(half+1)
			t.addGlow(px, y, lampLight, 0.24*(1-0.72*down)*math.Sqrt(edge))
		}
	}
}

func (t *scenery) placeVendingMachine(x int) {
	top := t.ground + 1 - len(vendingMachine)
	vendingMachine.each(func(px, py int, c rgb) { t.paint(x+px, top+py, c) })
	t.addDrifts(x, top, len(vendingMachine[0]), true)
	t.shine(x+4, top+4, 13, 1, vendLight, 0.15)
	t.shine(x+4, t.ground+2, 11, 0.35, vendLight, 0.25)
}

// shine casts a radial glow around (x, y); flat squashes vertically (1 is circular).
func (t *scenery) shine(x, y, radius int, flat float64, c rgb, strength float64) {
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			d := math.Hypot(float64(dx), float64(dy)/flat) / float64(radius)
			if d < 1 {
				t.addGlow(x+dx, y+dy, c, strength*(1-d)*(1-d))
			}
		}
	}
}

func (t *scenery) addGlow(x, y int, c rgb, v float64) {
	t.glow.set(x, y, add(t.glow.at(x, y), c.scale(dither(v, 14, x, y))))
}

// layAsphalt builds wet asphalt pavement with puddles.
func (t *scenery) layAsphalt(rng *rand.Rand) {
	for y := t.ground; y < t.h; y++ {
		down := float64(y-t.ground) / float64(t.h-t.ground)
		for x := range t.w {
			t.setFloor(x, y, mix(asphalt, asphalt.scale(0.6), down), 0.26, false)
		}
	}
	t.placePuddles(rng)
	for x := range t.w {
		t.setFloor(x, t.ground, curb, 0.15, false)
	}
}

func (t *scenery) setFloor(x, y int, c rgb, gloss float64, water bool) {
	surface := drySurface
	if water {
		surface = waterSurface
	}
	t.floor.set(x, y, groundTile{color: c, gloss: float32(gloss), surface: surface})
}

func (t *scenery) placePuddles(rng *rand.Rand) {
	depth := t.h - t.ground
	for range max(2, t.w*depth/170) {
		cx, cy := rng.IntN(max(1, t.w)), t.ground+2+rng.IntN(max(1, depth-2))
		rx, ry := 5+rng.Float64()*11, 1+rng.Float64()*float64(depth)*0.13
		for y := max(t.ground+2, cy-int(ry)-1); y < min(t.h, cy+int(ry)+2); y++ {
			for x := max(0, cx-int(rx)-1); x < min(t.w, cx+int(rx)+2); x++ {
				if math.Hypot(float64(x-cx)/rx, float64(y-cy)/ry) <= 1 {
					t.floor.floodAt(x, y, 0.62)
				}
			}
		}
	}
}

func (t *scenery) isPuddle(x, y int) bool {
	return t.floor.surfaceAt(x, y) == waterSurface
}
