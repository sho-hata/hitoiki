package main

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
)

var (
	ballast      = hex(0x1b2036)
	trackBed     = hex(0x212438)
	sleeper      = hex(0x14182b)
	rail         = hex(0x465074)
	weeds        = hex(0x15232f)
	carSteel     = hex(0x626c88)
	carRoof      = hex(0x2d3554)
	carRoofRib   = hex(0x2a3152)
	carWindow    = hex(0x141a30)
	carLight     = hex(0xb7945f)
	headlight    = hex(0xe8d6ab)
	taillight    = hex(0xb04a48)
	platformTop  = hex(0x474e69)
	canopy       = hex(0x242c49)
	canopyEdge   = hex(0x434d72)
	mast         = hex(0x3d4a66)
	yardLight    = hex(0xb7b48c)
	passingBody  = hex(0x515c7c)
	passingBand  = hex(0x2c4683)
	passingSkirt = hex(0x343d5c)
	passingLight = hex(0x77654f)
	viaductWall  = hex(0x1b2341)
	viaductTop   = hex(0x3a456c)
	signalColors = []rgb{hex(0x4fa083), hex(0x4fa083), hex(0xa84848), hex(0xb08a4a)}
)

// livery は通勤電車の配色。上から順に並べる。
type livery struct {
	trim  rgb // 屋根のすぐ下
	upper rgb // 窓まわり
	band  rgb // 窓の下の帯
	line  rgb // 帯の下側の線
	lower rgb // 裾
}

// steelCar は、銀色のステンレスの車体に帯を巻いた配色。
func steelCar(band, line rgb) livery {
	return livery{band, carSteel, band, line, carSteel}
}

// liveries は、実際に走っている電車の色を夜らしく沈めたもの。同じ駅に並ぶように、
// 地域ごとに分けてある。
var liveries = [][]livery{
	{ // 首都圏
		steelCar(hex(0x7d9c45), hex(0x7d9c45)), // 山手線
		steelCar(hex(0xb8662f), hex(0xb8662f)), // 中央線快速
		steelCar(hex(0x3f8fb0), hex(0x3f8fb0)), // 京浜東北線
		steelCar(hex(0xb39a3c), hex(0xb39a3c)), // 中央・総武線各駅停車
		steelCar(hex(0xb0653a), hex(0x3f7a55)), // 東海道線の湘南色
	},
	{ // 関西
		{hex(0x99917f), hex(0x5e2a34), hex(0x5e2a34), hex(0x5e2a34), hex(0x5e2a34)}, // 阪急のマルーン
		{hex(0x265243), hex(0x265243), hex(0x7d9c45), hex(0x848da4), hex(0x848da4)}, // 京阪
		steelCar(hex(0xb8662f), hex(0x5d4038)),                                      // 大阪環状線
		steelCar(hex(0x2b4585), hex(0xb8662f)),                                      // JR 京都線・神戸線
		steelCar(hex(0x3468ac), hex(0xb8662f)),                                      // 南海
	},
}

// at は、高さ v（0〜1）の所の色。
func (l livery) at(v float64) rgb {
	switch {
	case v > 0.86:
		return l.trim
	case v > 0.48:
		return l.upper
	case v > 0.37:
		return l.band
	case v > 0.27:
		return l.line
	}
	return l.lower
}

// 駅は、線路をまたぐ橋の上から見下ろした構図。奥行きのある物は、列車の幅の半分を 1 と
// する単位で (横, 高さ, 奥行き) を決め、画面へ投影する。奥行きは画面の下端が nearest で、
// 画面の大きさによらない。
const (
	nearest   = 36.0
	gauge     = 0.5 // レールの間隔の半分
	carHeight = 2.7
	carLength = 13.0
)

// track は、奥行き z での横の位置を返す線路。
type track func(z float64) float64

// straight は消失点へ向かうまっすぐな線路。
func straight(across float64) track { return func(float64) float64 { return across } }

// veer は、奥行き from から左へ分かれて、別の方角へ向かう線路。
func veer(across, from, slope float64) track {
	return func(z float64) float64 {
		const ease = 14 // 分かれぎわの曲線の長さ
		past := math.Max(0, z-from)
		if past < ease {
			return across - slope*past*past/(2*ease)
		}
		return across - slope*(past-ease/2)
	}
}

// crossover は、奥行き from から to の間で a から b へ移る渡り線。
func crossover(a, b track, from, to float64) track {
	return func(z float64) float64 {
		u := clamp01((z - from) / (to - from))
		return a(z) + (b(z)-a(z))*u*u*(3-2*u)
	}
}

// yard は、駅を見下ろす視点。
type yard struct {
	*scenery
	vanish float64 // 消失点の列
	flip   bool    // 左右を裏返す
	eye    float64 // 目の高さ
}

// scaleAt は、奥行き z での 1 単位のピクセル数。
func (g yard) scaleAt(z float64) float64 {
	return float64(g.h-g.ground) / g.eye * nearest / z
}

// project は、奥行き z、横 across、高さ up の点を画面に写す。
func (g yard) project(across, up, z float64) (x, y float64) {
	scale := g.scaleAt(z)
	x = g.vanish + across*scale
	if g.flip {
		x = float64(g.w-1) - x
	}
	return x, float64(g.ground) + (g.eye-up)*scale
}

// depthAt は、地面の行 y の奥行き。
func (g yard) depthAt(y int) float64 {
	return nearest * float64(g.h-g.ground) / (float64(y-g.ground) + 0.5)
}

// span は、across から前後 half の幅を行 y の列の範囲にする。
func (g yard) span(across, half, z float64) (from, to int) {
	a, _ := g.project(across-half, 0, z)
	b, _ := g.project(across+half, 0, z)
	return int(math.Round(math.Min(a, b))), int(math.Round(math.Max(a, b)))
}

// buildStation は、線路の分かれていく夜の駅。ホームに屋根が掛かり、列車が休んでいる。
func (t *scenery) buildStation(rng *rand.Rand) {
	t.buildTown(rng, 0.22, 0.42, 0.06, []rgb{farWall})
	t.buildTown(rng, 0.17, 0.35, 0.22, nearWalls)
	g := yard{
		scenery: t,
		vanish:  float64(t.w) * 0.6,
		flip:    rng.IntN(2) == 0,
		eye:     math.Max(8, math.Min(12, float64(t.h-t.ground)/5.5)), // 狭い画面では寄って見る
	}
	t.mirror = float64(t.ground) / float64(t.h-t.ground) * 0.95

	// 右の束はまっすぐホームへ、左の束は途中から左へ分かれていく
	tracks := []track{
		veer(-19.5, 38, 0.42), veer(-15, 45, 0.36), veer(-10.5, 54, 0.28),
		straight(-4.5), straight(0), straight(4.7), straight(11.9), straight(16.4),
	}
	switches := []track{
		crossover(tracks[1], tracks[0], 37, 52),
		crossover(tracks[3], tracks[2], 39, 56),
		crossover(tracks[2], tracks[1], 44, 68),
		crossover(tracks[4], tracks[3], 50, 74),
		crossover(tracks[4], tracks[5], 40, 62),
	}
	g.layBallast(rng)
	for _, line := range slices.Concat(switches, tracks) {
		g.layBed(line)
	}
	for _, line := range slices.Concat(switches, tracks) {
		g.layRails(line)
	}
	g.placeProps(rng, tracks)
	t.buildViaduct(rng)
}

// layBallast は、砂利に水たまりと雑草の混じった地面を敷く。
func (g yard) layBallast(rng *rand.Rand) {
	phase := rng.Float64() * 7
	for y := g.ground; y < g.h; y++ {
		z := g.depthAt(y)
		scale := g.scaleAt(z)
		down := float64(y-g.ground) / float64(g.h-g.ground)
		for x := range g.w {
			across := (float64(x) - g.vanish) / scale
			if g.flip {
				across = (float64(g.w-1-x) - g.vanish) / scale
			}
			patch := math.Sin(across*0.5+z*0.06+phase) + math.Sin(across*0.23-z*0.11+phase*2)
			c := mix(ballast, ballast.scale(0.7), down)
			gloss, water := 0.12, false
			switch {
			case across > 12 && patch+bayer(x, y)*0.7 > -0.4, patch > 1+bayer(x, y)*0.5:
				c, gloss = weeds, 0.04
			case patch < -1.2:
				gloss, water = 0.55, true
			case snowNoise(x*5, y*7) > 0.62: // 砂利のざらつき
				c = mix(c, trackBed, 0.5)
			}
			g.setFloor(x, y, c, gloss, water)
		}
	}
}

// layBed は道床と枕木を敷く。
func (g yard) layBed(line track) {
	for y := g.ground; y < g.h; y++ {
		z := g.depthAt(y)
		from, to := g.span(line(z), 0.95, z)
		// 枕木は 1.6 単位ごと。遠くて 1 本ずつ描けない所では、道床の色だけにする
		c := trackBed
		if pitch := 1.6 * float64(y-g.ground) / z; pitch >= 2 && math.Mod(z, 1.6)/1.6 < 0.5 {
			c = sleeper
		}
		for x := from; x <= to; x++ {
			g.setFloor(x, y, c, 0.08, false)
		}
	}
}

// layRails は 2 本のレールを敷く。遠くでは 1 本に見える。
func (g yard) layRails(line track) {
	for _, side := range []float64{-gauge, gauge} {
		last := 0
		for y := g.ground + 1; y < g.h; y++ {
			z := g.depthAt(y)
			x, _ := g.span(line(z)+side, 0, z)
			if y == g.ground+1 {
				last = x
			}
			// 行の間で横にずれた分も塗って、途切れないようにする
			step := 1
			if last > x {
				step = -1
			}
			for px := last; px != x; px += step {
				g.layRail(px, y, z)
			}
			g.layRail(x, y, z)
			last = x
		}
	}
}

func (g yard) layRail(x, y int, z float64) {
	if g.floor.inside(x, y) {
		g.setFloor(x, y, mix(rail, trackBed, clamp01(z/260-0.1)), 0.2, false)
		g.swept[y*g.w+x] = true
	}
}

// prop は、駅に立つ物。near から far までの奥行きを持ち、奥から順に薄く切って描く。
type prop struct {
	near, far float64
	across    float64 // near での横の位置。中心に近い物ほど手前に重なる
	draw      func(z float64, face bool)
}

// render は、props を奥から順に重ねて描く。
func (g yard) render(props []prop) {
	slices.SortStableFunc(props, func(a, b prop) int {
		return cmp.Compare(math.Abs(b.across), math.Abs(a.across))
	})
	const slice = 1.0 / 48
	for scale := 0.0; scale < g.scaleAt(nearest*0.7); scale += slice {
		z := g.scaleAt(1) / (scale + slice) // scaleAt の逆
		for _, p := range props {
			if last := g.scaleAt(p.near); g.scaleAt(p.far) <= scale+slice && scale < last {
				face := scale+slice >= last
				if face {
					p.draw(p.near, true)
				} else {
					p.draw(z, false)
				}
			}
		}
	}
}

// box は、線路に沿って奥へ延びる四角い物の、断面の大きさと塗り方。v は高さ（0〜1）、
// u は横の位置（-1〜1）、along は手前の端からの長さ。
type box struct {
	half, height float64
	roof         func(along, u float64) rgb
	side         func(along, v float64) rgb
	front        func(u, v float64) rgb
}

func (g yard) boxProp(line track, near, far float64, b box) prop {
	return prop{near, far, line(near), func(z float64, face bool) {
		center := line(z)
		_, foot := g.project(center, 0, z)
		_, top := g.project(center, b.height, z)
		head, base := int(math.Round(top)), int(math.Round(foot))
		from, to := g.span(center, b.half, z)
		width := float64(max(1, to-from))
		tall := float64(max(1, base-head))
		if face {
			for y := head; y <= base; y++ {
				for x := from; x <= to; x++ {
					g.paint(x, y, b.front(float64(x-from)/width*2-1, float64(base-y)/tall))
				}
			}
			return
		}
		// 線路を手前へ延ばした先が目の左右どちらを通るかで、見える側面が決まる
		slope := line(z+0.5) - line(z-0.5)
		edge, inward := from, 1
		if leftOfEye := center-slope*z < 0; leftOfEye != g.flip {
			edge, inward = to, -1
		}
		for y := head; y <= base; y++ {
			c := b.side(z-near, float64(base-y)/tall)
			g.paint(edge, y, c)
			g.paint(edge+inward, y, c)
		}
		for x := from; x <= to; x++ {
			g.paintTop(x, head, b.roof(z-near, float64(x-from)/width*2-1), 0.52)
		}
	}}
}

// train は、cars 両の列車。lit なら車内と前照灯がともっている。
func (g yard) train(on track, near float64, cars int, paint livery, lit bool) prop {
	glass := carWindow
	if lit {
		glass = carLight
	}
	far := near + float64(cars)*carLength
	return g.boxProp(on, near, far, box{
		half: 1, height: carHeight,
		roof: func(along, u float64) rgb {
			at := math.Mod(along, carLength)
			switch {
			case at > carLength-0.7:
				return steelDark
			case math.Abs(u) < 0.5 && math.Mod(at, 4.5) > 2:
				return carRoofRib
			case math.Abs(u) > 0.8:
				return mix(carRoof, paint.trim, 0.4)
			}
			return carRoof
		},
		side: func(along, v float64) rgb {
			at := math.Mod(along, carLength)
			switch {
			case at > carLength-0.7, v < 0.13:
				return steelDark
			case v > 0.48 && v < 0.8 && math.Mod(at, 2.1) > 0.6:
				return glass
			}
			return paint.at(v).scale(0.88)
		},
		front: func(u, v float64) rgb {
			side := math.Abs(u)
			switch {
			case v < 0.1:
				return steelDark
			case v > 0.14 && v < 0.28 && side > 0.55 && side < 0.9:
				if lit {
					return headlight
				}
				return taillight.scale(0.8)
			case v > 0.48 && v < 0.88 && side < 0.85:
				if paint.upper != carSteel && side > 0.2 && side < 0.42 {
					return paint.upper // 塗装した車両の前面は、窓が 3 枚に分かれている
				}
				return mix(carWindow, glass, 0.35)
			case v > 0.86:
				return paint.upper
			}
			return paint.at(v)
		},
	})
}

// platform は、屋根の下に明かりの並ぶホーム。
func (g yard) platform(line track, near, far float64) []prop {
	const deck, eaves = 0.9, 4.0
	open := g.boxProp(line, near, far, box{
		half: 2.3, height: deck,
		roof: func(_, u float64) rgb {
			if math.Abs(u) > 0.7 && math.Abs(u) < 0.85 {
				return hex(0x8a7b55) // 点字ブロック
			}
			return platformTop
		},
		side:  func(_, _ float64) rgb { return concrete },
		front: func(_, v float64) rgb { return mix(concrete, platformTop, v*0.5) },
	})
	inside := func(at, v float64) rgb {
		switch {
		case v > 0.88:
			return canopyEdge
		case v > 0.8:
			return headlight
		case v < deck/eaves:
			return concrete
		case math.Mod(at, 6) < 0.8:
			return canopy
		}
		return mix(shoji.scale(0.5), carLight.scale(0.9), v)
	}
	covered := g.boxProp(line, near+9, far, box{
		half: 2.1, height: eaves,
		roof: func(along, u float64) rgb {
			if math.Abs(u) < 0.12 || math.Mod(along, 6) < 0.6 {
				return canopyEdge.scale(0.8)
			}
			return canopy
		},
		side: inside,
		front: func(u, v float64) rgb {
			c := inside(2, v)
			switch aside := math.Abs(u); {
			case v > 0.8 || v < deck/eaves:
			case aside < 0.1: // 柱
				return canopy
			case v < 0.6 && (math.Abs(u+0.55) < 0.12 || math.Abs(u-0.3) < 0.12): // 列車を待つ人
				return carWindow
			default:
				c = mix(c, canopy, 0.25+0.4*aside)
			}
			return c
		},
	})
	return []prop{open, covered}
}

// shed は、窓の並ぶ車庫。
func (g yard) shed(line track, near, far float64) prop {
	wall := func(at, v float64) rgb {
		if v > 0.35 && v < 0.65 && math.Mod(at+100, 3) > 1.4 {
			return carLight.scale(0.8)
		}
		return mix(viaductWall, viaductTop, v*0.5)
	}
	return g.boxProp(line, near, far, box{
		half: 5, height: 5,
		roof: func(along, _ float64) rgb {
			if math.Mod(along, 5) < 1 {
				return carRoofRib
			}
			return canopy
		},
		side:  wall,
		front: func(u, v float64) rgb { return wall(u*5, v) },
	})
}

// gantry は、左右の柱のあいだに梁を渡した架線柱。
func (g yard) gantry(z, left, right float64, tracks []track) prop {
	const height = 6.2
	return prop{z, z, 1000, func(float64, bool) {
		thick := 1 + int(g.scaleAt(z)/5)
		bar := func(across, low, high float64) {
			x, top := g.project(across, high, z)
			_, foot := g.project(across, low, z)
			g.fill(int(x), int(top), thick, max(1, int(foot)-int(top)+1), mix(mast, farWall, clamp01(z/330)))
		}
		bar(left, 0, height)
		bar(right, 0, height)
		a, y := g.project(left, height-0.5, z)
		b, _ := g.project(right, height-0.5, z)
		from, to := int(math.Min(a, b)), int(math.Max(a, b))
		c := mix(mast, farWall, clamp01(z/330))
		g.fill(from, int(y), to-from+1, 1, c)
		if g.scaleAt(z) > 2.5 { // 近くの梁はトラスに見える
			g.fill(from, int(y)+3, to-from+1, 1, c)
			for x := from; x <= to; x += 4 {
				g.paint(x+1, int(y)+1, c)
				g.paint(x+2, int(y)+2, c)
			}
		}
		for _, line := range tracks {
			if at := line(z); at > left && at < right {
				bar(at, height-1.3, height-0.5)
			}
		}
	}}
}

// floodlight は、構内を照らす背の高い照明塔。
func (g yard) floodlight(z, across float64) prop {
	return prop{z, z, across, func(float64, bool) {
		x, top := g.project(across, g.eye+3.5, z)
		_, foot := g.project(across, 0, z)
		scale := g.scaleAt(z)
		px, head := int(x), max(3, int(top))
		g.fill(px, head, 1, max(1, int(foot)-head+1), mast)
		arm := 1 + int(scale/2)
		g.fill(px-arm, head, arm*2+1, 1, mast)
		g.fill(px-arm, head+1, arm, 1, headlight)
		g.fill(px+1, head+1, arm, 1, headlight)
		g.shine(px, head+1, 5+int(scale*2.2), 1, yardLight, 0.26)
		g.shine(px, int(foot), 9+int(scale*7), 0.34, yardLight, 0.3)
	}}
}

// signal は、線路脇の信号機。
func (g yard) signal(rng *rand.Rand, z, across float64) prop {
	c := signalColors[rng.IntN(len(signalColors))]
	return prop{z, z, across, func(float64, bool) {
		x, top := g.project(across, 2.4, z)
		_, foot := g.project(across, 0, z)
		g.fill(int(x), int(top), 1, max(1, int(foot)-int(top)+1), mast)
		g.paint(int(x), int(top), c)
		g.shine(int(x), int(top), 3+int(g.scaleAt(z)), 1, c, 0.3)
	}}
}

func (g yard) placeProps(rng *rand.Rand, tracks []track) {
	jitter := func(z, by float64) float64 { return z + by*rng.Float64() }
	region := liveries[rng.IntN(len(liveries))]
	order := rng.Perm(len(region))
	paint := func(i int) livery { return region[order[i%len(order)]] }
	props := g.platform(straight(8.3), 54, 260)
	props = append(props,
		g.train(tracks[0], jitter(46, 8), 4, paint(0), false),
		g.train(tracks[1], jitter(72, 16), 5, paint(1), rng.IntN(2) == 0),
		g.train(tracks[2], jitter(92, 24), 4, paint(2), false),
		g.train(tracks[3], jitter(120, 40), 3, paint(5), false),
		g.train(tracks[5], jitter(80, 14), 6, paint(3), true),
		g.train(tracks[7], jitter(56, 40), 4, paint(4), rng.IntN(2) == 0),

		g.shed(straight(29), 96, 150),
		g.shed(veer(-33, 38, 0.42), 66, 104),

		g.gantry(50, tracks[0](50)-2.5, 14.2, tracks),
		g.gantry(88, tracks[0](88)-2.5, 18.8, tracks),
		g.gantry(150, tracks[0](150)-2.5, 18.8, tracks),

		g.floodlight(72, -12.5),
		g.floodlight(120, 21),
		g.floodlight(180, -30),
		g.signal(rng, 43, 2.4),
		g.signal(rng, 60, -2.2),
		g.signal(rng, 56, -17.5),
		g.signal(rng, 100, 2.4),
	)
	g.render(props)
}

// buildTown は、高架の向こうに街並みを作る。low と high はビルの高さの幅、lit は
// 明かりの残る窓の割合。
func (t *scenery) buildTown(rng *rand.Rand, low, high, lit float64, walls []rgb) {
	for x := -rng.IntN(8); x < t.w; {
		width := 7 + rng.IntN(12)
		top := t.ground - t.tall(rng, low, high)
		wall := walls[rng.IntN(len(walls))]
		for px := x; px < x+width; px++ {
			t.paintFar(px, top, wall)
			t.farSnow = append(t.farSnow, farSnow{px, top, 0.7})
			for y := top + 2; y < t.ground-1 && px > x && px < x+width-1; y += 3 {
				if (px-x)%2 == 1 && rng.Float64() < lit {
					t.sky.set(px, y, windowsLit[rng.IntN(len(windowsLit))].scale(0.85))
				}
			}
		}
		x += width + rng.IntN(5)
	}
}

// buildViaduct は、線路の向こうを横切る高架。ときどき列車が通る。
func (t *scenery) buildViaduct(rng *rand.Rand) {
	deck := t.ground - max(3, t.ground/8)
	t.viaduct = deck
	put := func(x, y int, c rgb) { // 手前にある照明塔などは塗りつぶさない
		if t.near.inside(x, y) && !t.solid[y*t.w+x] {
			t.paint(x, y, c)
		}
	}
	start := rng.IntN(15)
	for x := range t.w {
		put(x, deck, viaductTop)
		if t.near.at(x, deck) == viaductTop {
			t.paintTop(x, deck, viaductTop, 0.6)
		}
		put(x, deck+1, viaductWall)
		put(x, deck+2, viaductWall.scale(0.8))
		if (x+start)%15 < 2 {
			for y := deck + 3; y <= t.ground; y++ {
				put(x, y, viaductWall)
			}
		}
	}
}

// drawPassingTrain は、高架の上を右へ左へ通り過ぎる新幹線を描く。白い車体に青い帯の
// 東海道新幹線の色。動く物の細かい明暗はちらついて見えるので、窓は 1 両にひと続きの
// 帯にし、遠くの物らしく夜の色に沈める。
func (s *scene) drawPassingTrain() {
	if s.viaduct == 0 {
		return
	}
	const speed, rest, car, cars, nose = 15, 14, 24, 4, 9
	const length = car * cars
	height := max(3, min(6, s.ground/8))
	period := float64(s.w+length)/speed + rest
	trip, u := math.Modf(s.time/period + 0.1)
	head := int(u * period * speed)
	for i := range length {
		x := head - i
		if int(trip)%2 == 1 {
			x = s.w - 1 - x
		}
		end := min(i, length-1-i) // 前後の端からの長さ
		top := min(height, 1+(end+1)*height/nose)
		for up := 1; up <= top; up++ {
			y := s.viaduct - up
			if !s.out.inside(x, y) || s.solid[y*s.w+x] {
				continue
			}
			c := passingBody
			switch at := i % car; {
			case up == top && top == height:
				c = mix(c, snowTop, s.cover*0.6)
			case up == height-1 && end > nose && at > 1 && at < car-2:
				c = passingLight
			case up == height-2 && end > 1:
				c = passingBand
			case up == 1:
				c = passingSkirt
			}
			s.out.set(x, y, c)
		}
	}
}
