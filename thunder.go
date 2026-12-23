package main

import "math"

var (
	flashSky  = hex(0xb9c6ff)
	boltCore  = hex(0xeef1ff)
	gloomySky = hex(0x1a1430)
)

// boltPixel は稲妻の 1 ピクセル。枝は幹より暗い。
type boltPixel struct {
	x, y   int
	bright float64
}

// lightning は 1 回分の雷。
type lightning struct {
	flash   float64 // 光の残り（1 → 0）
	x       int     // 光の中心
	distant bool    // 雲の中だけが光る遠雷
	pixels  []boltPixel
}

// light は今の光の強さ（0〜1）。
func (l lightning) light() float64 { return l.flash * l.flash }

// updateBolt は、雷を有効にしているときと、雨が一番強いときに雷を落とす。
func (s *scene) updateBolt(dt float64) {
	gloom := 0.0
	if s.stormy() {
		gloom = 1
	}
	s.gloom = approach(s.gloom, gloom, dt/2)
	s.bolt.flash = math.Max(0, s.bolt.flash-dt*1.6)
	storm := s.kind == kindRain && s.level == maxLevel
	if !(s.stormy() || storm) || s.time < s.nextBolt {
		return
	}
	s.strike(s.thunder && s.rng.Float64() < 0.3)
	if s.thunder {
		s.nextBolt = s.time + (3+s.rng.Float64()*5)*(1.2-0.12*float64(s.level))
	} else {
		s.nextBolt = s.time + 6 + s.rng.Float64()*8
	}
}

// stormy は、雷を有効にしているか。星空では雷は鳴らない。
func (s *scene) stormy() bool { return s.thunder && !s.starry() }

// firstBolt は天気を変えてから最初の雷までの秒数。
func (s *scene) firstBolt() float64 {
	if s.thunder {
		return 0.8 + s.rng.Float64()
	}
	return 1.5 + s.rng.Float64()*3
}

// strike は今すぐ雷を落とす。続けて落としてもまぶしくないよう、drawFlash などの
// 光は弱めにし、稲妻そのものの明るさで見せる。
func (s *scene) strike(distant bool) {
	s.bolt = lightning{
		flash:   1,
		x:       int(float64(s.w) * (0.12 + 0.76*s.rng.Float64())),
		distant: distant,
		pixels:  s.bolt.pixels[:0],
	}
	if !distant {
		s.growBolt(float64(s.bolt.x), 0, s.ground, 1)
	}
}

// growBolt は (x, y) から end の行まで、折れ線の稲妻を伸ばす。幹からは枝が出る。
func (s *scene) growBolt(x float64, y, end int, bright float64) {
	lean := s.rng.Float64() - 0.5
	if bright < 1 {
		lean *= 3 // 枝は横に広がる
	}
	for y < end {
		slope := lean + (s.rng.Float64()*2-1)*1.5
		for range 2 + s.rng.IntN(5) {
			if y >= end {
				break
			}
			if margin := float64(s.w) * 0.08; bright == 1 && x < margin {
				slope = math.Abs(slope) // 幹が画面の外へ出ていかないように折り返す
			} else if bright == 1 && x > float64(s.w)-margin {
				slope = -math.Abs(slope)
			}
			next := x + slope
			for px := int(math.Min(x, next)); px <= int(math.Max(x, next)); px++ {
				s.bolt.pixels = append(s.bolt.pixels, boltPixel{px, y, bright})
			}
			x = next
			y++
		}
		if bright == 1 && s.rng.Float64() < 0.45 {
			s.growBolt(x, y, min(end, y+5+s.rng.IntN(s.ground/4+1)), 0.4)
		}
	}
}

// drawFlash は空の稲光と稲妻を描く。光は落ちた場所ほど強い。
func (s *scene) drawFlash() {
	light := s.bolt.light()
	if light == 0 {
		return
	}
	strength := 0.18
	if s.bolt.distant {
		strength = 0.1
	}
	for x := range s.w {
		near := light * strength * (0.35 + 0.65*s.flashFalloff(x))
		for y := range s.ground {
			s.out.blend(x, y, flashSky, dither(near, 24, x, y))
		}
	}
	for _, p := range s.bolt.pixels {
		if p.bright == 1 {
			s.out.blend(p.x-1, p.y, flashSky, light*0.16)
			s.out.blend(p.x+1, p.y, flashSky, light*0.16)
		}
	}
	for _, p := range s.bolt.pixels {
		s.out.blend(p.x, p.y, boltCore, light*0.85*p.bright)
	}
}

// flashFalloff は、列 x が光の中心からどれだけ近いか（1 → 0）。
func (s *scene) flashFalloff(x int) float64 {
	return math.Exp(-math.Abs(float64(x-s.bolt.x)) / (float64(s.w)*0.12 + 8))
}

// cloudFlash は、列 x の雲がどれだけ光って見えるか。
func (s *scene) cloudFlash(x int) float64 {
	return s.bolt.light() * (0.03 + 0.26*s.flashFalloff(x))
}

// drawFlashOnLand は、稲光に照らされた手前の景色と地面をうっすら明るくする。
func (s *scene) drawFlashOnLand() {
	light := s.bolt.light()
	if light == 0 || s.bolt.distant {
		return
	}
	for i := range s.out.px {
		if s.solid[i] || i >= s.w*s.ground {
			s.out.px[i] = mix(s.out.px[i], flashSky, light*0.05)
		}
	}
}
