package main

import "math"

const (
	startingCover = 0.6 // -snow で始めたときに、すでに積もっている量
	maxDrift      = 3   // 屋根に積もる高さの上限
	flakeDrift    = 2.4 // 雪は軽いので、雨よりこれだけ風に流されやすい
)

var (
	// flakesPerKilopixel は雪の強さごとの、1000 ピクセルあたりの粒の数。
	flakesPerKilopixel = [maxLevel + 1]float64{0, 7, 14, 24, 46, 90}
	// flakeHaste は雪の強さごとの、落ちる速さの倍率。0 は、星空になったときに
	// まだ空中に残っている粒に使う。
	flakeHaste = [maxLevel + 1]float64{0.8, 0.8, 1, 1.15, 1.5, 2.4}

	flakeFar  = hex(0x7886ab)
	flakeNear = hex(0xbfcae2)
	snowSky   = hex(0x3d465f)
	snowTop   = hex(0x8896b8)
	snowShade = hex(0x606e94)
	snowField = [2]rgb{hex(0x4c587b), hex(0x424d6e)}
)

// drift は雪の積もる場所。(x, y) は屋根などの面で、雪はその上に載る。
type drift struct {
	x, y, max int
	front     bool // 街灯のように、後ろのビルに重ねて描くもの
}

// farSnow は遠景の雪。amount は積もりきったときの濃さ。
type farSnow struct {
	x, y   int
	amount float64
}

// addDrifts は (x, y) から右へ width ピクセルの面に、雪の積もる場所を作る。
// 広い面ほど高く、端ほど低くして、こんもりした形にする。
func (t *scenery) addDrifts(x, y, width int, front bool) {
	for i := range width {
		edge := min(i, width-1-i)
		height := min(maxDrift, 1+edge, 1+width/7)
		t.drifts = append(t.drifts, drift{x + i, y, height, front})
	}
}

// findDrifts は、手前にあるもののうち空に向いている面を集める。
func (t *scenery) findDrifts() {
	facesUp := func(x, y int) bool {
		return x < t.w && t.solid[y*t.w+x] && !t.solid[(y-1)*t.w+x]
	}
	for y := 1; y < t.ground; y++ {
		if t.viaduct > 0 && y == t.viaduct {
			continue // 列車が通るので、高くは積もらない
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

// snowNoise は場所ごとに決まる 0〜1 のむら。地面がまだらに白くなるのに使う。
func snowNoise(x, y int) float64 {
	fx, fy := float64(x), float64(y)
	wave := math.Sin(fx*0.13+fy*0.55) + math.Sin(fx*0.29-fy*0.9+1.7)
	return clamp01(0.5 + wave*0.19 + (bayer(x, y)-0.5)*0.24)
}

// updateCover は積もった量を変える。雪なら少しずつ積もり、雨なら解け、
// 星空（強さ 0）ならそのまま残る。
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
		return math.Min(target, v+step)
	}
	return math.Max(target, v-step)
}

func (s *scene) drawSnowOnNear() {
	for i, amount := range s.topSnow {
		if amount > 0 {
			s.out.px[i] = mix(s.out.px[i], snowTop, s.cover*amount)
		}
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
		s.out.blend(p.x, p.y, snowShade, s.cover*p.amount)
	}
}

// snowOnGround は (x, y) の地面に積もった雪の色を返す。まだ積もっていなければ false。
func (s *scene) snowOnGround(x, y int) (rgb, bool) {
	if s.openWater || s.swept[y*s.w+x] {
		return rgb{}, false
	}
	noise := snowNoise(x, y)
	needed := 0.08 + noise*0.6
	if s.isPuddle(x, y) {
		needed += 0.22 // 水たまりは最後まで残る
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
		// 吹雪では、流れてきた方に尾を引く
		s.out.blend(x-int(math.Round(s.slant*flakeDrift)), y-1, color, alpha*0.5)
	}
	size := 1
	if d.depth > 1 { // 画面のすぐ手前を落ちる大きな粒
		size, alpha = 2, 0.6
	}
	for dy := range size {
		for dx := range size {
			light := s.glow.at(x+dx, y-dy).luma()
			s.out.blend(x+dx, y-dy, color, math.Min(0.95, alpha+light))
		}
	}
}
