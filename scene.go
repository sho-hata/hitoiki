package main

import (
	"math"
	"math/rand/v2"
)

const (
	minLevel, maxLevel = 0, 5 // 0 は何も降らない星空
	maxWind            = 3
)

// dropsPerKilopixel は雨の強さごとの、1000 ピクセルあたりの雨粒の数。
var dropsPerKilopixel = [maxLevel + 1]float64{0, 6, 14, 26, 40, 56}

var (
	rainFar  = hex(0x5a6d9c)
	rainNear = hex(0x9fb4da)
)

// weatherKind は空から何が降るか。
type weatherKind int

const (
	kindRain weatherKind = iota
	kindSnow
)

// weather は操作で変えられる天気。
type weather struct {
	kind    weatherKind
	level   int
	wind    int
	thunder bool
}

// starry は、雨も雪もやんで星が見えているか。
func (w weather) starry() bool { return w.level == minLevel }

// drop は雨粒か雪の粒。depth が大きいほど手前にあり、速く・大きく・明るい。
// 負の depth は、手前のビルより奥に降るもの。
type drop struct {
	x, y  float64
	depth float64
	floor int // この行に着いたら消える

	snow  bool
	phase float64 // 雪の粒の揺れをずらす
}

// length は雨粒の筋の長さ。
func (d drop) length() int { return 3 + int(3*math.Max(0, d.depth)) }

type splash struct {
	x, y   int
	age    float64
	puddle bool // 水たまりなら波紋、それ以外は跳ね返り
}

func (s splash) lifetime() float64 {
	if s.puddle {
		return 0.5
	}
	return 0.2
}

type scene struct {
	*scenery
	rng *rand.Rand
	out *canvas

	weather
	slant float64 // 1 ピクセル落ちる間に横へ流れる量。wind に少しずつ近づく
	cover float64 // 雪の積もり具合（0〜1）
	chill float64 // 空の色の雪らしさ（0〜1）
	gloom float64 // 空の色の雷雲らしさ（0〜1）
	clear float64 // 空の晴れ具合（0〜1）
	stir  float64 // 雨が水面を乱している度合い（0〜1）
	swell float64 // 映り込みの揺れの位相。水面が乱れている間だけ進む

	time     float64
	drops    []drop
	splashes []splash
	meteors  []meteor

	nextWindow float64 // 次に窓の明かりが変わる時刻
	nextBolt   float64 // 次に雷が落ちる時刻
	nextMeteor float64 // 次に星が流れる時刻
	bolt       lightning
}

func newScene(w, h int, place placeKind, now weather, seed uint64) *scene {
	rng := rand.New(rand.NewPCG(seed, 0))
	s := &scene{
		scenery: newScenery(place, w, h, rng),
		rng:     rng,
		out:     newCanvas(w, h),
		slant:   windSlant(now.wind),
	}
	s.setWeather(now)
	if s.kind == kindSnow {
		s.cover = startingCover
	}
	switch {
	case s.starry():
		s.clear = 1
	case s.kind == kindRain:
		s.stir = 1
	case s.kind == kindSnow:
		s.chill = 1
	}
	if s.stormy() {
		s.gloom = 1
	}
	for range s.targetDrops() {
		d := s.newDrop()
		d.y = s.rng.Float64() * float64(d.floor)
		s.drops = append(s.drops, d)
	}
	return s
}

func windSlant(wind int) float64 { return float64(wind) * 0.16 }

func (s *scene) setWeather(now weather) {
	before := s.weather
	s.weather = now
	before.wind = now.wind // 風が変わっても雷の間隔はそのまま
	if before != now {
		s.nextBolt = s.time + s.firstBolt()
	}
	if before.starry() != now.starry() {
		s.nextMeteor = s.time + 3 + s.rng.Float64()*3
	}
}

// summon は今の空に合わせて、雷を落とすか星を流す。
func (s *scene) summon() {
	if s.starry() {
		s.launchMeteor()
	} else {
		s.strike(false)
	}
}

// inherit は画面サイズが変わる前の、空模様と雪の積もり具合を引き継ぐ。
func (s *scene) inherit(old *scene) {
	s.cover, s.chill, s.gloom, s.clear, s.stir = old.cover, old.chill, old.gloom, old.clear, old.stir
}

func (s *scene) targetDrops() int {
	density := dropsPerKilopixel[s.level]
	if s.kind == kindSnow {
		density = flakesPerKilopixel[s.level]
	}
	return int(math.Ceil(density * float64(s.w*s.h) / 1000))
}

// velocity は 1 秒あたりに横と縦へ進むピクセル数。
func (s *scene) velocity(d drop) (vx, vy float64) {
	if !d.snow {
		vy = 62 + 48*d.depth
		return s.slant * vy, vy
	}
	vy = (10 + 9*d.depth) * flakeHaste[s.level]
	if s.kind == kindRain {
		vy *= 4 // 雨に変わったら、残った雪は早めに落としきる
	}
	return s.slant * flakeDrift * vy, vy
}

func (s *scene) newDrop() drop {
	d := drop{x: s.rng.Float64() * float64(s.w), snow: s.kind == kindSnow, phase: s.rng.Float64() * 2 * math.Pi}
	if s.rng.Float64() < 0.35 {
		d.depth = -0.4
		d.floor = s.ground
	} else {
		// 1 を超えた分は画面より手前に落ちるので、着地せずに画面の下へ抜ける
		d.depth = s.rng.Float64() * 1.35
		d.floor = s.ground + 1 + int(d.depth*float64(s.h-s.ground-1))
	}
	d.y = -s.rng.Float64() * 16
	return d
}

func (s *scene) update(dt float64) {
	s.time += dt
	s.slant += (windSlant(s.wind) - s.slant) * math.Min(1, dt*2.5)

	if s.time >= s.nextWindow {
		s.toggleWindow(s.rng)
		s.nextWindow = s.time + 0.8 + s.rng.Float64()*2.5
	}
	s.updateBolt(dt)
	s.updateCover(dt)
	s.updateStars(dt)

	stir := 0.0
	if s.kind == kindRain && !s.starry() {
		stir = 1
	}
	s.stir = approach(s.stir, stir, dt/2)
	s.swell += s.stir * dt
	if s.openWater {
		s.swell += dt * 0.5 // 海には雨がなくても波がある
	}

	alive := s.splashes[:0]
	for _, p := range s.splashes {
		if p.age += dt; p.age < p.lifetime() {
			alive = append(alive, p)
		}
	}
	s.splashes = alive
	s.updateDrops(dt)
}

func (s *scene) updateDrops(dt float64) {
	target := s.targetDrops()
	for len(s.drops) < target {
		d := s.newDrop()
		d.y -= s.rng.Float64() * float64(s.h) // 増やした分が一列になって降ってこないように散らす
		s.drops = append(s.drops, d)
	}
	kept := s.drops[:0]
	for _, d := range s.drops {
		vx, vy := s.velocity(d)
		d.x = wrap(d.x+vx*dt, float64(s.w))
		d.y += vy * dt
		if s.land(d) {
			if target < len(s.drops) && len(kept) >= target {
				continue
			}
			was := d.snow
			d = s.newDrop()
			if d.snow != was {
				d.y -= s.rng.Float64() * float64(s.h) // 天気の変わり目も、一斉に降ってこないようにする
			}
		}
		kept = append(kept, d)
	}
	s.drops = kept
	if extra := len(s.drops) - target; extra > 0 {
		// 雨を弱めたときは、1 フレームに少しずつ減らす
		s.drops = s.drops[:len(s.drops)-min(extra, 1+extra/12)]
	}
}

// land は着地したかを返し、雨粒ならしぶきを上げる。雪は音もなく消える。
func (s *scene) land(d drop) bool {
	if int(d.y) < d.floor {
		return false
	}
	if !d.snow && d.depth >= 0 && d.floor < s.h {
		x := int(d.x)
		s.splashes = append(s.splashes, splash{x: x, y: d.floor, puddle: s.isPuddle(x, d.floor)})
	}
	return true
}

func wrap(v, size float64) float64 {
	if v = math.Mod(v, size); v < 0 {
		v += size
	}
	return v
}

// nightTone は、できあがった絵をどれだけ暗くするかの対応表。
var nightTone = func() (tone [256]uint8) {
	const exposure = 0.88
	for v := range tone {
		tone[v] = uint8(math.Round(float64(v) * exposure))
	}
	return tone
}()

// draw は奥から順に重ねて 1 フレームを作る。
func (s *scene) draw() *canvas {
	copy(s.out.px, s.sky.px)
	if s.chill > 0 || s.gloom > 0 {
		for i := range s.w * s.ground {
			s.out.px[i] = mix(mix(s.out.px[i], snowSky, s.chill*0.3), gloomySky, s.gloom*0.4)
		}
	}
	if s.cover > 0 {
		s.drawFarSnow()
	}
	s.drawStars()
	s.drawFlash()
	s.drawClouds()
	for _, d := range s.drops {
		if d.depth < 0 {
			s.drawDrop(d)
		}
	}
	s.drawSmoke()
	s.drawNear()
	s.drawPassingTrain()
	s.drawBeam()
	s.drawFlames()
	s.drawGround()
	s.drawBoats()
	s.drawFlashOnLand()
	s.drawSplashes()
	for _, d := range s.drops {
		if d.depth >= 0 {
			s.drawDrop(d)
		}
	}
	for i, c := range s.out.px {
		s.out.px[i] = rgb{nightTone[c.r], nightTone[c.g], nightTone[c.b]}
	}
	return s.out
}

func (s *scene) drawClouds() {
	for x := range s.w {
		u := float64(x) + s.time*2.2
		// 周期の違う波を重ねて、もこもこした下端を作る
		edge := float64(s.h)*0.11 + 2.6*math.Sin(u*0.07) + 1.9*math.Abs(math.Sin(u*0.19+1)) + 1.1*math.Sin(u*0.43)
		edge += s.gloom * float64(s.h) * 0.05     // 雷雲は低く垂れ込める
		edge -= s.clear * (float64(s.h)*0.2 + 10) // 晴れると上へ引いていく
		lit := s.cloudFlash(x)
		for y := range min(s.ground, max(0, int(edge)+3)) {
			c := cloudDark
			if float64(y) > edge-2 {
				c = cloudLight
			}
			if float64(y) > edge && bayer(x, y) > 0.5 {
				continue
			}
			c = mix(c, snowSky, s.chill*0.35)
			s.out.set(x, y, mix(c, flashSky, dither(lit, 16, x, y)))
		}
	}
}

func (s *scene) drawNear() {
	for i, solid := range s.solid {
		if solid {
			s.out.px[i] = s.near.px[i]
		}
	}
	if s.cover > 0 {
		s.drawSnowOnNear()
	}
	if math.Mod(s.time, 2.4) < 1.2 {
		for _, b := range s.beacons {
			s.out.set(b[0], b[1], hex(0xa84848))
		}
	}
	for i := range s.w * s.ground {
		s.out.px[i] = add(s.out.px[i], s.glow.px[i])
	}
}

// drawGround は地面を描く。雪のない所は濡れた路面や水面で、地面より上に描いたものを
// 上下反転して映し込む。
func (s *scene) drawGround() {
	ripple := math.Floor(s.swell*7) / 7 // コマ送りにして、ドット絵らしく揺らす
	for y := s.ground; y < s.h; y++ {
		down := y - s.ground
		source := s.ground - 1 - int(float64(down)*s.mirror)
		sway := int(math.Round(math.Sin(float64(y)*1.9+ripple*3.1) * (0.6 + float64(down)*0.09)))
		for x := range s.w {
			i := y*s.w + x
			if s.solid[i] { // 街灯の土台など、地面に乗っているもの。drawNear で描いてある
				continue
			}
			if c, ok := s.snowOnGround(x, y); ok {
				s.out.px[i] = add(c, s.glow.px[i].scale(0.8))
				continue
			}
			mirrored := s.out.at(max(0, min(s.w-1, x+sway)), max(0, source))
			s.out.px[i] = add(mix(s.floor.px[i], mirrored, s.gloss[i]), s.glow.px[i].scale(0.6))
			if s.openWater {
				s.drawWave(x, y, ripple)
			}
		}
	}
}

func (s *scene) drawDrop(d drop) {
	if d.snow {
		s.drawFlake(d)
		return
	}
	near := clamp01(d.depth)
	color := mix(rainFar, rainNear, near)
	alpha := 0.3 + 0.26*near
	length := d.length()
	for i := range length {
		x := int(wrap(d.x-s.slant*float64(i), float64(s.w)))
		y := int(math.Floor(d.y)) - i
		if y >= s.h || y < 0 {
			continue
		}
		a := alpha
		if i >= (length+1)/2 {
			a *= 0.5 // 尾は薄く
		}
		// 光の中を通る雨粒は明るく見える
		s.out.blend(x, y, color, math.Min(0.95, a+s.glow.at(x, y).luma()*1.3))
	}
}

func (s *scene) drawSplashes() {
	for _, p := range s.splashes {
		life := p.age / p.lifetime()
		alpha := 0.55 * (1 - life*life)
		if p.puddle {
			// 平たい輪が広がる波紋
			radius := 1 + int(life*4)
			s.out.blend(p.x-radius, p.y, rainNear, alpha)
			s.out.blend(p.x+radius, p.y, rainNear, alpha)
			if radius >= 3 {
				for dx := -radius + 2; dx <= radius-2; dx++ {
					s.out.blend(p.x+dx, p.y-1, rainNear, alpha*0.55)
					s.out.blend(p.x+dx, p.y+1, rainNear, alpha*0.55)
				}
			}
			continue
		}
		// 左右に跳ねる王冠
		switch {
		case life < 0.33:
			s.out.blend(p.x, p.y, rainNear, alpha)
		case life < 0.7:
			s.out.blend(p.x-1, p.y-1, rainNear, alpha)
			s.out.blend(p.x+1, p.y-1, rainNear, alpha)
		default:
			s.out.blend(p.x-2, p.y-1, rainNear, alpha)
			s.out.blend(p.x+2, p.y-1, rainNear, alpha)
		}
	}
}
