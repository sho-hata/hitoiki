package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

const testStep = 1.0 / 24

func TestSceneSurvivesAnySize(t *testing.T) {
	for _, w := range []int{1, 2, 5, 14, 40, 81, 300} {
		for _, rows := range []int{1, 2, 3, 7, 24, 90} {
			for place := range placeCount {
				t.Run(fmt.Sprintf("%dx%d/%d", w, rows, place), func(t *testing.T) {
					t.Parallel()
					for _, wind := range []int{-maxWind, maxWind} {
						for _, now := range []weather{{level: maxLevel}, {kind: kindSnow, level: maxLevel, thunder: true}, {kind: kindSnow, level: minLevel}} {
							now.wind = wind
							s := newScene(w, rows*2, place, now, uint64(w*rows))
							s.summon()
							for range 25 {
								s.update(testStep)
								s.draw()
							}
						}
					}
				})
			}
		}
	}
}

func TestSameSeedDrawsSameScene(t *testing.T) {
	render := func(place placeKind, seed uint64) []rgb {
		s := newScene(80, 48, place, weather{level: 3, wind: 1}, seed)
		for range 50 {
			s.update(testStep)
		}
		return s.draw().px
	}
	for place := range placeCount {
		if !slices.Equal(render(place, 1), render(place, 1)) {
			t.Errorf("背景 %d: 同じ seed なのに違う絵になった", place)
		}
		if slices.Equal(render(place, 1), render(place, 2)) {
			t.Errorf("背景 %d: seed を変えても同じ絵になった", place)
		}
	}
}

func TestDropCountFollowsLevel(t *testing.T) {
	s := newScene(80, 48, placeCity, weather{level: 1}, 1)
	for _, level := range []int{maxLevel, 1, minLevel, 3} {
		s.setWeather(weather{level: level})
		for range 24 * 8 {
			s.update(testStep)
		}
		if got, want := len(s.drops), s.targetDrops(); got != want {
			t.Errorf("level %d: 雨粒が %d 個、期待は %d 個", level, got, want)
		}
	}
}

func TestLightning(t *testing.T) {
	for _, c := range []struct {
		name         string
		now          weather
		fewest, most int // 1 分間に光る回数
	}{
		{"大雨", weather{level: maxLevel - 1}, 0, 0},
		{"吹雪", weather{level: maxLevel, kind: kindSnow}, 0, 0},
		{"嵐", weather{level: maxLevel}, 3, 10},
		{"小雨の雷", weather{level: 1, thunder: true}, 6, 19},
		{"嵐の雷", weather{level: maxLevel, thunder: true}, 12, 34},
		{"星空", weather{level: minLevel, thunder: true}, 0, 0},
		{"雪の雷", weather{level: 3, kind: kindSnow, thunder: true}, 8, 25},
	} {
		s := newScene(80, 48, placeCity, c.now, 1)
		count := 0
		for range 24 * 60 {
			before := s.bolt.flash
			s.update(testStep)
			if s.bolt.flash > before {
				count++
			}
		}
		if count < c.fewest || count > c.most {
			t.Errorf("%s: 1 分間に %d 回光った（期待は %d〜%d 回）", c.name, count, c.fewest, c.most)
		}
	}
}

// 雷は続けて何度でも落とせるので、1 回の光で画面が大きく明るくならないこと。
// 相対輝度が 0.1 以上変わると「閃光」とみなす WCAG 2.3.1 の基準を使う。
func TestLightningStaysDim(t *testing.T) {
	luminance := func(c rgb) float64 {
		linear := func(v uint8) float64 {
			f := float64(v) / 255
			if f <= 0.04045 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.r) + 0.7152*linear(c.g) + 0.0722*linear(c.b)
	}
	for _, now := range []weather{{level: 1}, {level: 3, thunder: true}, {level: 3, kind: kindSnow}, {level: 5, kind: kindSnow, thunder: true}} {
		var s *scene
		for i := range 10 * int(placeCount) {
			if i%10 == 0 {
				s = newScene(120, 70, placeKind(i/10), now, 1)
			}
			s.bolt = lightning{}
			dark := slices.Clone(s.draw().px)
			s.strike(false)
			if len(s.bolt.pixels) == 0 {
				t.Fatal("稲妻がない")
			}
			flashing := 0
			for i, c := range s.draw().px {
				if luminance(c)-luminance(dark[i]) >= 0.1 {
					flashing++
				}
			}
			if ratio := float64(flashing) / float64(len(dark)); ratio > 0.05 {
				t.Errorf("%+v: 画面の %.1f%% が強く光った", now, ratio*100)
			}
		}
	}
}

func TestBoltStaysOnScreen(t *testing.T) {
	for _, w := range []int{40, 80, 200} {
		s := newScene(w, 70, placeCity, weather{level: 3}, 1)
		for range 300 {
			s.strike(false)
			outside, trunk := 0, 0
			for _, p := range s.bolt.pixels {
				if p.bright == 1 {
					trunk++
					if p.x < 0 || p.x >= w {
						outside++
					}
				}
			}
			if outside*5 > trunk {
				t.Fatalf("幅 %d: 幹の %d ピクセルのうち %d が画面の外", w, trunk, outside)
			}
		}
	}
}

func TestSprites(t *testing.T) {
	for name, s := range map[string]sprite{"vendingMachine": vendingMachine, "moon": moon, "farmhouse": farmhouse, "boat": boat, "lanternSmall": lanternSmall, "lanternLarge": lanternLarge} {
		for y, line := range s {
			if len(line) != len(s[0]) {
				t.Errorf("%s の %d 行目の幅が %d", name, y, len(line))
			}
			for x := range len(line) {
				if _, ok := spritePalette[line[x]]; !ok && line[x] != '.' {
					t.Errorf("%s (%d, %d) の %q に色がない", name, x, y, line[x])
				}
			}
		}
	}
}

func TestSnowPilesUpAndMelts(t *testing.T) {
	s := newScene(80, 48, placeCity, weather{level: 3}, 1)
	run := func(seconds int) {
		for range 24 * seconds {
			s.update(testStep)
		}
	}
	whiteGround := func() (n int) {
		for y := s.ground; y < s.h; y++ {
			for x := range s.w {
				if _, ok := s.snowOnGround(x, y); ok {
					n++
				}
			}
		}
		return n
	}
	flakes := func() (n int) {
		for _, d := range s.drops {
			if d.snow {
				n++
			}
		}
		return n
	}
	if whiteGround() != 0 || flakes() != 0 {
		t.Fatal("雨なのに雪がある")
	}
	s.setWeather(weather{level: 3, kind: kindSnow})
	run(30)
	early := whiteGround()
	run(90)
	if late, all := whiteGround(), s.w*(s.h-s.ground); early == 0 || early >= late || late != all {
		t.Errorf("地面の雪が 30 秒後に %d、120 秒後に %d（全体は %d）", early, late, all)
	}
	if got := flakes(); got != len(s.drops) || got != s.targetDrops() {
		t.Errorf("%d 粒のうち雪は %d 粒、期待は %d 粒", len(s.drops), got, s.targetDrops())
	}
	s.setWeather(weather{level: 3})
	run(40)
	if whiteGround() != 0 || flakes() != 0 {
		t.Error("雨に戻しても雪が残っている")
	}
}

func TestStarrySky(t *testing.T) {
	s := newScene(120, 70, placeCity, weather{level: 3}, 1)
	run := func(seconds int) {
		for range 24 * seconds {
			s.update(testStep)
		}
	}
	s.setWeather(weather{kind: kindSnow, level: 3})
	run(60)
	cover := s.cover
	s.setWeather(weather{kind: kindSnow, level: minLevel})
	run(20)
	if len(s.drops) != 0 || len(s.splashes) != 0 {
		t.Errorf("星空なのに %d 粒降っている", len(s.drops))
	}
	if s.clear != 1 || s.chill != 0 || cover == 0 || s.cover != cover {
		t.Errorf("晴れ具合 %v、雪空 %v、積雪 %v（期待は 1 と 0 と %v）", s.clear, s.chill, s.cover, cover)
	}
	s.meteors = nil
	s.summon()
	if len(s.meteors) != 1 || s.bolt.flash != 0 {
		t.Error("星空で呼んだのに、星が流れないか雷が落ちた")
	}
	s.setWeather(weather{level: 3})
	run(10)
	if s.clear != 0 || len(s.drops) != s.targetDrops() {
		t.Error("雨に戻らない")
	}
}

func TestStarsStayInTheSky(t *testing.T) {
	for place := range placeCount {
		for seed := range uint64(20) {
			land := newScenery(place, 120, 70, rand.New(rand.NewPCG(seed, 0)))
			if len(land.stars) < 30 {
				t.Errorf("背景 %d, seed %d: 星が %d 個しかない", place, seed, len(land.stars))
			}
			for _, p := range land.stars {
				if p.y >= land.skyline[p.x] {
					t.Errorf("背景 %d, seed %d: 星 (%d, %d) が遠景に重なっている", place, seed, p.x, p.y)
				}
			}
		}
	}
}

var (
	rain  = weather{level: 3}
	snow  = weather{kind: kindSnow, level: 3}
	stars = weather{level: minLevel}
)

func TestGroundMovesOnlyInRainOrSea(t *testing.T) {
	for _, c := range []struct {
		place placeKind
		now   weather
		moves bool
	}{
		{placeCity, rain, true}, {placeCity, snow, false}, {placeCity, stars, false},
		{placePaddy, rain, true}, {placePaddy, snow, false}, {placePaddy, stars, false},
		{placeSea, rain, true}, {placeSea, snow, true}, {placeSea, stars, true}, // 海にはいつも波がある
		{placeTemple, rain, true}, {placeTemple, snow, false}, {placeTemple, stars, false},
		{placeStation, rain, true}, {placeStation, snow, false}, {placeStation, stars, false},
	} {
		s := newScene(120, 70, c.place, rain, 1)
		// 映り込みの揺れだけを見たいので、ほかに動くものを止める
		s.windows, s.beacons, s.stars, s.viaduct = nil, nil, nil, 0
		s.setWeather(c.now)
		ground := func() []rgb {
			s.drops, s.splashes, s.meteors, s.cover, s.bolt = nil, nil, nil, 0, lightning{}
			s.clear = 1 // 水面に映る雲も流れるので、どける
			return slices.Clone(s.draw().px[s.w*s.ground:])
		}
		for range 24 * 6 {
			s.update(testStep)
		}
		before, moved := ground(), false
		for range 24 {
			s.update(testStep)
			moved = moved || !slices.Equal(before, ground())
		}
		if moved != c.moves {
			t.Errorf("背景 %d, 天気 %+v: 地面が動いたか = %v、期待は %v", c.place, c.now, moved, c.moves)
		}
	}
}

func TestFlaresBurnOnlyUnderStars(t *testing.T) {
	s := newScene(120, 70, placeFactory, rain, 1)
	if len(s.flares) == 0 {
		t.Fatal("炎の出る塔がない")
	}
	for _, c := range []struct {
		now   weather
		burns bool
	}{{rain, false}, {stars, true}, {snow, false}, {stars, true}, {rain, false}} {
		s.setWeather(c.now)
		for range 24 * 6 {
			s.update(testStep)
		}
		before := slices.Clone(s.draw().px)
		s.drawFlames()
		if burns := !slices.Equal(before, s.out.px); burns != c.burns {
			t.Errorf("天気 %+v: 炎が出ているか = %v、期待は %v", c.now, burns, c.burns)
		}
	}
}

func TestRailsStayClearOfSnow(t *testing.T) {
	s := newScene(120, 70, placeStation, snow, 1)
	s.cover = 1
	rails := 0
	for y := s.ground; y < s.h; y++ {
		for x := range s.w {
			swept := s.swept[y*s.w+x]
			if swept {
				rails++
			}
			if _, white := s.snowOnGround(x, y); white == swept {
				t.Fatalf("(%d, %d): レールか = %v なのに、雪が積もったか = %v", x, y, swept, white)
			}
		}
	}
	if rails == 0 {
		t.Error("レールがない")
	}
}

// 高架の列車は、左右どちらからも端から端まで通り過ぎて、しばらく来ない時間がある。
func TestTrainPassesBothWays(t *testing.T) {
	s := newScene(120, 70, placeStation, stars, 1)
	bare := slices.Clone(s.out.px)
	var last float64
	left, right, empty := false, false, false
	for range 24 * 90 {
		s.time += testStep
		copy(s.out.px, bare)
		s.drawPassingTrain()
		sum, n := 0, 0
		for i, c := range s.out.px {
			if c != bare[i] {
				sum += i % s.w
				n++
			}
		}
		if n == 0 {
			empty, last = true, 0
			continue
		}
		center := float64(sum) / float64(n)
		if last != 0 {
			left = left || center < last-0.2
			right = right || center > last+0.2
		}
		last = center
	}
	if !left || !right || !empty {
		t.Errorf("左へ = %v、右へ = %v、いない時間 = %v", left, right, empty)
	}
}

// 首都圏と関西の電車は、同じ駅には並ばない。
func TestStationKeepsToOneRegion(t *testing.T) {
	colors := func(region int) (all []rgb) {
		for _, l := range liveries[region] {
			all = append(all, l.trim, l.upper, l.band, l.line, l.lower)
		}
		return all
	}
	seen := map[int]int{}
	for seed := range uint64(200) {
		land := newScenery(placeStation, 200, 110, rand.New(rand.NewPCG(seed, 0)))
		found := map[int]bool{}
		for region := range liveries {
			for _, c := range colors(region) {
				if slices.Contains(colors(1-region), c) {
					continue // 両方の地域で使う色
				}
				// 側面は、前面より少し暗く塗ってある
				found[region] = found[region] || slices.Contains(land.near.px, c) || slices.Contains(land.near.px, c.scale(0.88))
			}
		}
		if found[0] == found[1] {
			t.Errorf("seed %d: 首都圏 = %v、関西 = %v", seed, found[0], found[1])
		}
		for region, ok := range found {
			if ok {
				seen[region]++
			}
		}
	}
	if seen[0] == 0 || seen[1] == 0 {
		t.Errorf("片方の地域しか出てこない: %v", seen)
	}
}
