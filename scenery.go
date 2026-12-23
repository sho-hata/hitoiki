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

// placeKind は背景の場所。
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

// groundShare は、画面の下からどれだけを地面や水面にするか。
var groundShare = [placeCount]float64{
	placeCity: 0.25, placePaddy: 0.36, placeSea: 0.38, placeFactory: 0.25, placeTemple: 0.3, placeStation: 0.55,
}

// scenery は背景。画面サイズか場所が変わったときに組み立て直す。
type scenery struct {
	place  placeKind
	w, h   int
	ground int // 地面の一番上の行

	sky     *canvas // 空と遠景
	near    *canvas // 手前の建物など
	solid   []bool  // near のうち塗ってあるピクセル
	glow    *canvas // 光源が周りに足す光
	windows []window
	beacons [][2]int // 点滅する赤い灯

	floor     *canvas   // 雪のない地面の色
	gloss     []float64 // 地面が、その上の景色をどれだけ映すか
	puddle    []bool    // 水面。雨の波紋が広がり、雪が積もりにくい
	mirror    float64   // 地面を 1 行下がるごとに、映す景色を何行上へずらすか
	openWater bool      // 地面が海。いつも波があり、雪は積もらない
	swept     []bool    // 雪が積もらない所。列車の通るレール

	drifts  []drift // 手前で雪が積もる場所
	farSnow []farSnow
	topSnow []float64 // near のうち、上から見えている屋根などに積もる雪の濃さ

	skyline      []int // 列ごとの、遠景の一番上の行
	stars        []star
	milky        []float64 // 天の川の濃さ
	moonX, moonY int

	chimneys   [][2]int // 煙の出る煙突の先
	flares     [][2]int // 炎の出る塔の先
	boats      [][2]int
	lighthouse *[2]int // 灯台の灯
	poleAt     int     // 左端の電柱の位置
	viaduct    int     // 列車の走る高架の、線路の行。0 ならない
}

func newScenery(place placeKind, w, h int, rng *rand.Rand) *scenery {
	t := &scenery{
		place: place, w: w, h: h,
		ground:  h - max(1, int(float64(h)*groundShare[place])),
		sky:     newCanvas(w, h),
		near:    newCanvas(w, h),
		solid:   make([]bool, w*h),
		glow:    newCanvas(w, h),
		floor:   newCanvas(w, h),
		gloss:   make([]float64, w*h),
		puddle:  make([]bool, w*h),
		swept:   make([]bool, w*h),
		topSnow: make([]float64, w*h),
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
	t.findDrifts()
	t.placeStars(rng)
	return t
}

// paintFar は遠景の 1 列を、top から地面まで塗る。下に行くほど雨でかすむ。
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

func (t *scenery) paintSky() {
	last := len(skyBands) - 1
	for y := range t.h {
		v := math.Min(1, float64(y)/float64(max(1, t.ground))) * float64(last)
		for x := range t.w {
			t.sky.set(x, y, skyBands[min(last, int(v+bayer(x, y)))])
		}
	}
}

func (t *scenery) paint(x, y int, c rgb) {
	if t.near.inside(x, y) {
		t.near.set(x, y, c)
		t.solid[y*t.w+x] = true
		t.topSnow[y*t.w+x] = 0
	}
}

// paintTop は、雪の積もる面を塗る。amount は積もりきったときの雪の濃さ。
func (t *scenery) paintTop(x, y int, c rgb, amount float64) {
	if t.near.inside(x, y) {
		t.paint(x, y, c)
		t.topSnow[y*t.w+x] = amount
	}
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
	// 街灯の下に広がる光の円錐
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

// shine は (x, y) を中心に光をにじませる。flat は縦のつぶれ具合（1 で円）。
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

// layAsphalt は水たまりのある濡れた舗装の地面を作る。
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
	if t.floor.inside(x, y) {
		i := y*t.w + x
		t.floor.px[i], t.gloss[i], t.puddle[i] = c, gloss, water
	}
}

func (t *scenery) placePuddles(rng *rand.Rand) {
	depth := t.h - t.ground
	for range max(2, t.w*depth/170) {
		cx, cy := rng.IntN(max(1, t.w)), t.ground+2+rng.IntN(max(1, depth-2))
		rx, ry := 5+rng.Float64()*11, 1+rng.Float64()*float64(depth)*0.13
		for y := max(t.ground+2, cy-int(ry)-1); y < min(t.h, cy+int(ry)+2); y++ {
			for x := max(0, cx-int(rx)-1); x < min(t.w, cx+int(rx)+2); x++ {
				if math.Hypot(float64(x-cx)/rx, float64(y-cy)/ry) <= 1 {
					t.puddle[y*t.w+x], t.gloss[y*t.w+x] = true, 0.62
				}
			}
		}
	}
}

func (t *scenery) isPuddle(x, y int) bool {
	return x >= 0 && x < t.w && y >= 0 && y < t.h && t.puddle[y*t.w+x]
}
