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
			t.Errorf("place %d: same seed produced different frames", place)
		}
		if slices.Equal(render(place, 1), render(place, 2)) {
			t.Errorf("place %d: different seeds produced the same frame", place)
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
			t.Errorf("level %d: got %d drops, want %d", level, got, want)
		}
	}
}

func TestLightning(t *testing.T) {
	for _, c := range []struct {
		name         string
		now          weather
		fewest, most int // flashes per minute
	}{
		{"heavy rain", weather{level: maxLevel - 1}, 0, 0},
		{"blizzard", weather{level: maxLevel, kind: kindSnow}, 0, 0},
		{"storm", weather{level: maxLevel}, 3, 10},
		{"drizzle with thunder", weather{level: 1, thunder: true}, 6, 19},
		{"storm with thunder", weather{level: maxLevel, thunder: true}, 12, 34},
		{"starry", weather{level: minLevel, thunder: true}, 0, 0},
		{"thundersnow", weather{level: 3, kind: kindSnow, thunder: true}, 8, 25},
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
			t.Errorf("%s: flashed %d times in 1 minute, want %d..%d", c.name, count, c.fewest, c.most)
		}
	}
}

// Lightning can be triggered repeatedly, so a single flash must not brighten
// much of the screen. Uses the WCAG 2.3.1 threshold of a >= 0.1 relative
// luminance change for a flash.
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
				t.Fatal("no lightning bolt generated")
			}
			flashing := 0
			for i, c := range s.draw().px {
				if luminance(c)-luminance(dark[i]) >= 0.1 {
					flashing++
				}
			}
			if ratio := float64(flashing) / float64(len(dark)); ratio > 0.05 {
				t.Errorf("%+v: %.1f%% of the screen flashed brightly", now, ratio*100)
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
				t.Fatalf("width %d: %d of %d trunk pixels fell outside the screen", w, outside, trunk)
			}
		}
	}
}

func TestSprites(t *testing.T) {
	for name, s := range map[string]sprite{"vendingMachine": vendingMachine, "moon": moon, "farmhouse": farmhouse, "boat": boat} {
		for y, line := range s {
			if len(line) != len(s[0]) {
				t.Errorf("%s row %d has width %d, want %d", name, y, len(line), len(s[0]))
			}
			for x := range len(line) {
				if _, ok := spritePalette[line[x]]; !ok && line[x] != '.' {
					t.Errorf("%s (%d, %d): no palette color for %q", name, x, y, line[x])
				}
			}
		}
	}
}

// A spire or chimney in front of the moon looks as if it were stuck on top, and
// distant scenery cuts the moon off. Only a skyline with no gap may cover it.
func TestMoonIsNeverHiddenWhenTheSkyHasRoom(t *testing.T) {
	for _, size := range [][2]int{{40, 24}, {80, 24}, {60, 30}, {120, 40}, {80, 48}, {120, 70}, {200, 110}} {
		for place := range placeCount {
			for seed := range uint64(40) {
				land := newScenery(place, size[0], size[1], rand.New(rand.NewPCG(seed, 0)))
				if showsMoon(land, land.moonX) {
					continue
				}
				for left := range land.w - len(moon) + 1 {
					if showsMoon(land, left) {
						t.Errorf("size %v, place %d, seed %d: moon hidden at column %d, but column %d is clear", size, place, seed, land.moonX, left)
						break
					}
				}
			}
		}
	}
}

func TestMoonMovesAsFarAsTheRightEdge(t *testing.T) {
	land := newScenery(placeSea, 80, 48, rand.New(rand.NewPCG(1, 0)))
	land.fill(0, 0, 73, land.ground, steel) // only column 73 shows the whole moon
	land.placeStars(rand.New(rand.NewPCG(1, 0)))
	if !showsMoon(land, land.moonX) {
		t.Errorf("moon hidden at column %d, but column 73 is clear", land.moonX)
	}
}

// showsMoon reports whether the whole moon would be visible with its left edge at column left.
func showsMoon(land *scenery, left int) bool {
	whole := true
	moon.each(func(x, y int, _ rgb) {
		x, y = left+x, land.moonY+y
		whole = whole && land.openSky(x, y) && !land.solid[y*land.w+x]
	})
	return whole
}

func TestTempleHallIsLitAtAnySize(t *testing.T) {
	for _, w := range []int{9, 20, 30, 45, 80, 200} {
		for _, rows := range []int{8, 12, 24, 50} {
			land := newScenery(placeTemple, w, rows*2, rand.New(rand.NewPCG(1, 0)))
			if !slices.Contains(land.near.px, altarGlow) {
				t.Errorf("%dx%d: no light in the main hall", w, rows)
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
		t.Fatal("snow present during rain")
	}
	s.setWeather(weather{level: 3, kind: kindSnow})
	run(30)
	early := whiteGround()
	run(90)
	if late, all := whiteGround(), s.w*(s.h-s.ground); early == 0 || early >= late || late != all {
		t.Errorf("ground snow after 30s = %d, after 120s = %d (total %d)", early, late, all)
	}
	if got := flakes(); got != len(s.drops) || got != s.targetDrops() {
		t.Errorf("got %d snowflakes out of %d drops, want %d", got, len(s.drops), s.targetDrops())
	}
	s.setWeather(weather{level: 3})
	run(40)
	if whiteGround() != 0 || flakes() != 0 {
		t.Error("snow remained after switching back to rain")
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
		t.Errorf("starry sky still has %d drops", len(s.drops))
	}
	if s.clear != 1 || s.chill != 0 || cover == 0 || s.cover != cover {
		t.Errorf("clear=%v chill=%v cover=%v, want 1, 0, %v", s.clear, s.chill, s.cover, cover)
	}
	s.meteors = nil
	s.summon()
	if len(s.meteors) != 1 || s.bolt.flash != 0 {
		t.Error("summon under starry sky did not launch a meteor or triggered lightning")
	}
	s.setWeather(weather{level: 3})
	run(10)
	if s.clear != 0 || len(s.drops) != s.targetDrops() {
		t.Error("did not return to rain")
	}
}

func TestStarsStayInTheSky(t *testing.T) {
	for place := range placeCount {
		for seed := range uint64(20) {
			land := newScenery(place, 120, 70, rand.New(rand.NewPCG(seed, 0)))
			if len(land.stars) < 30 {
				t.Errorf("place %d, seed %d: only %d stars", place, seed, len(land.stars))
			}
			for _, p := range land.stars {
				if p.y >= land.skyline[p.x] {
					t.Errorf("place %d, seed %d: star (%d, %d) overlaps distant scenery", place, seed, p.x, p.y)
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
		{placeSea, rain, true}, {placeSea, snow, true}, {placeSea, stars, true}, // the sea always has waves
		{placeTemple, rain, true}, {placeTemple, snow, false}, {placeTemple, stars, false},
		{placeStation, rain, true}, {placeStation, snow, false}, {placeStation, stars, false},
	} {
		s := newScene(120, 70, c.place, rain, 1)
		// Disable other animations so we isolate reflection ripples.
		s.windows, s.beacons, s.stars, s.viaduct = nil, nil, nil, 0
		s.setWeather(c.now)
		ground := func() []rgb {
			s.drops, s.splashes, s.meteors, s.cover, s.bolt = nil, nil, nil, 0, lightning{}
			s.clear = 1 // move clouds out of the way so their reflection does not drift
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
			t.Errorf("place %d, weather %+v: ground moved = %v, want %v", c.place, c.now, moved, c.moves)
		}
	}
}

func TestFlaresBurnOnlyUnderStars(t *testing.T) {
	s := newScene(120, 70, placeFactory, rain, 1)
	if len(s.flares) == 0 {
		t.Fatal("no flare stacks generated")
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
			t.Errorf("weather %+v: flames burning = %v, want %v", c.now, burns, c.burns)
		}
	}
}

func TestRailsStayClearOfSnow(t *testing.T) {
	s := newScene(120, 70, placeStation, snow, 1)
	s.cover = 1
	rails := 0
	for y := s.ground; y < s.h; y++ {
		for x := range s.w {
			swept := s.floor.surfaceAt(x, y) == railSurface
			if swept {
				rails++
			}
			if _, white := s.snowOnGround(x, y); white == swept {
				t.Fatalf("(%d, %d): swept = %v, snowed = %v", x, y, swept, white)
			}
		}
	}
	if rails == 0 {
		t.Error("no rails found")
	}
}

// The viaduct train passes end-to-end in both directions with quiet gaps in between.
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
		t.Errorf("left = %v, right = %v, empty = %v", left, right, empty)
	}
}

// Tokyo and Osaka trains never appear together in the same station.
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
					continue // color shared by both regions
				}
				// Sides are painted slightly darker than the front.
				found[region] = found[region] || slices.Contains(land.near.px, c) || slices.Contains(land.near.px, c.scale(0.88))
			}
		}
		if found[0] == found[1] {
			t.Errorf("seed %d: tokyo = %v, kansai = %v", seed, found[0], found[1])
		}
		for region, ok := range found {
			if ok {
				seen[region]++
			}
		}
	}
	if seen[0] == 0 || seen[1] == 0 {
		t.Errorf("only one region appeared: %v", seen)
	}
}
