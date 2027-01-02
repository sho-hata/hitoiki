package main

import (
	"math"
	"math/rand/v2"
)

const (
	minLevel, maxLevel = 0, 5 // 0 is a clear starry sky with no precipitation
	maxWind            = 3
)

// dropsPerKilopixel is the number of raindrops per 1,000 pixels for each intensity level.
var dropsPerKilopixel = [maxLevel + 1]float64{0, 1.5, 3, 6, 14, 26}

var (
	rainFar  = hex(0x5a6d9c)
	rainNear = hex(0x9fb4da)
)

// weatherKind is the type of precipitation falling from the sky.
type weatherKind int

const (
	kindRain weatherKind = iota
	kindSnow
)

// weather holds the interactive weather settings.
type weather struct {
	kind    weatherKind
	level   int
	wind    int
	thunder bool
}

// starry reports whether precipitation has stopped and the stars are out.
func (w weather) starry() bool { return w.level == minLevel }

// drop is a raindrop or snowflake. Larger depth means closer, faster, bigger,
// and brighter; negative depth falls behind foreground buildings.
type drop struct {
	x, y  float64
	depth float64
	floor int // row where the drop disappears

	snow  bool
	phase float64 // phase offset for snowflake sway
}

// length returns the streak length of a raindrop.
func (d drop) length() int { return 3 + int(3*max(0, d.depth)) }

type splash struct {
	x, y   int
	age    float64
	puddle bool // ripple on a puddle, crown splash elsewhere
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
	slant float64 // horizontal drift per vertical pixel; eases toward wind
	cover float64 // snow accumulation (0..1)
	chill float64 // snowy sky tint (0..1)
	gloom float64 // thundercloud tint (0..1)
	clear float64 // starry-sky clarity (0..1)
	stir  float64 // how much rain disturbs water surfaces (0..1)
	swell float64 // reflection ripple phase; advances while water is disturbed

	time     float64
	drops    []drop
	splashes []splash
	meteors  []meteor

	// tinted caches the sky under the current chill and gloom, which hold still
	// except while the weather is changing.
	tinted     []rgb
	tintedFor  [2]float64 // chill and gloom the cache was built for; never both 0
	nextWindow float64    // time of the next window-light toggle
	nextBolt   float64    // time of the next lightning strike
	nextMeteor float64    // time of the next shooting star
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
	target := s.targetDrops()
	s.drops = make([]drop, 0, target)
	for range target {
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
	before.wind = now.wind // wind changes do not reset the lightning timer
	if before != now {
		s.nextBolt = s.time + s.firstBolt()
	}
	if before.starry() != now.starry() {
		s.nextMeteor = s.time + 3 + s.rng.Float64()*3
	}
}

// summon triggers a lightning bolt or a shooting star depending on the sky.
func (s *scene) summon() {
	if s.starry() {
		s.launchMeteor()
	} else {
		s.strike(false)
	}
}

// inherit carries over sky transitions and snow cover across resizes.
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

// velocity returns horizontal and vertical speed in pixels per second.
func (s *scene) velocity(d drop) (vx, vy float64) {
	if !d.snow {
		vy = 62 + 48*d.depth
		return s.slant * vy, vy
	}
	vy = (10 + 9*d.depth) * flakeHaste[s.level]
	if s.kind == kindRain {
		vy *= 4 // clear out leftover flakes quickly after switching to rain
	}
	return s.slant * flakeDrift * vy, vy
}

func (s *scene) newDrop() drop {
	d := drop{x: s.rng.Float64() * float64(s.w), snow: s.kind == kindSnow, phase: s.rng.Float64() * 2 * math.Pi}
	if s.rng.Float64() < 0.35 {
		d.depth = -0.4
		d.floor = s.ground
	} else {
		// Depth above 1 falls closer than the screen, so it exits off the bottom without landing.
		d.depth = s.rng.Float64() * 1.35
		d.floor = s.ground + 1 + int(d.depth*float64(s.h-s.ground-1))
	}
	d.y = -s.rng.Float64() * 16
	return d
}

func (s *scene) update(dt float64) {
	s.time += dt
	s.slant += (windSlant(s.wind) - s.slant) * min(1, dt*2.5)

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
		s.swell += dt * 0.5 // the sea always has waves even without rain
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
		d.y -= s.rng.Float64() * float64(s.h) // stagger newly added drops so they do not fall in a band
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
				d.y -= s.rng.Float64() * float64(s.h) // stagger transitions between rain and snow too
			}
		}
		kept = append(kept, d)
	}
	s.drops = kept
	if extra := len(s.drops) - target; extra > 0 {
		// When easing off the weather, shed excess drops gradually each frame.
		s.drops = s.drops[:len(s.drops)-min(extra, 1+extra/12)]
	}
}

// land reports whether d reached its floor, spawning a splash for rain. Snow vanishes silently.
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
	if v >= 0 && v < size {
		return v
	}
	if v = math.Mod(v, size); v < 0 {
		v += size
	}
	return v
}

// nightTone is the lookup table that dims the finished frame for night exposure.
var nightTone = func() (tone [256]uint8) {
	const exposure = 0.88
	for v := range tone {
		tone[v] = uint8(math.Round(float64(v) * exposure))
	}
	return tone
}()

// draw composites one frame from back to front.
func (s *scene) draw() *canvas {
	copy(s.out.px, s.skyTinted())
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

// skyTinted returns the sky tinted by snow chill and thundercloud gloom.
func (s *scene) skyTinted() []rgb {
	if s.chill == 0 && s.gloom == 0 {
		return s.sky.px
	}
	if key := [2]float64{s.chill, s.gloom}; s.tintedFor != key {
		if s.tinted == nil {
			s.tinted = make([]rgb, len(s.sky.px))
		}
		chill, gloom := s.chill*0.3, s.gloom*0.4
		for i, c := range s.sky.px {
			s.tinted[i] = mix(mix(c, snowSky, chill), gloomySky, gloom)
		}
		s.tintedFor = key
	}
	return s.tinted
}

func (s *scene) drawClouds() {
	baseEdge := float64(s.h)*0.11 + s.gloom*float64(s.h)*0.05 - s.clear*(float64(s.h)*0.2+10)
	if baseEdge+5.6+3 <= 0 {
		return
	}
	dark := mix(cloudDark, snowSky, s.chill*0.35)
	light := mix(cloudLight, snowSky, s.chill*0.35)
	flashing := s.bolt.light() > 0
	for x := range s.w {
		u := float64(x) + s.time*2.2
		// Sum waves of different periods for a billowing cloud bottom.
		edge := baseEdge + 2.6*math.Sin(u*0.07) + 1.9*math.Abs(math.Sin(u*0.19+1)) + 1.1*math.Sin(u*0.43)
		top := min(s.ground, max(0, int(edge)+3))
		if top == 0 {
			continue
		}
		lit := 0.0
		if flashing {
			lit = s.cloudFlash(x)
		}
		for y := range top {
			c := dark
			if float64(y) > edge-2 {
				c = light
			}
			if float64(y) > edge && bayer(x, y) > 0.5 {
				continue
			}
			if flashing {
				c = mix(c, flashSky, dither(lit, 16, x, y))
			}
			s.out.px[y*s.w+x] = c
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
	for i, g := range s.glow.px[:s.w*s.ground] {
		if g != (rgb{}) {
			s.out.px[i] = add(s.out.px[i], g)
		}
	}
}

// drawGround draws the ground. Uncovered areas are wet pavement or water that
// mirror the scene above them vertically.
func (s *scene) drawGround() {
	ripple := math.Floor(s.swell*7) / 7 // step animation for a pixel-art wobble
	for y := s.ground; y < s.h; y++ {
		down := y - s.ground
		source := max(0, s.ground-1-int(float64(down)*s.mirror))
		sway := int(math.Round(math.Sin(float64(y)*1.9+ripple*3.1) * (0.6 + float64(down)*0.09)))
		var wave waveRow
		if s.openWater {
			wave = s.newWaveRow(y, ripple)
		}
		srcRow := s.out.px[source*s.w : (source+1)*s.w]
		floorRow := s.floor.row(y)
		for x := range s.w {
			i := y*s.w + x
			if s.solid[i] { // objects standing on the ground (e.g. lamp bases) are already drawn by drawNear
				continue
			}
			if c, ok := s.snowOnGround(x, y); ok {
				if g := s.glow.px[i]; g != (rgb{}) {
					c = add(c, g.scale(0.8))
				}
				s.out.px[i] = c
				continue
			}
			tile := floorRow[x]
			mirrored := srcRow[max(0, min(s.w-1, x+sway))]
			c := mix(tile.color, mirrored, float64(tile.gloss))
			if g := s.glow.px[i]; g != (rgb{}) {
				c = add(c, g.scale(0.6))
			}
			s.out.px[i] = c
			if s.openWater {
				s.drawWave(x, y, wave)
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
			a *= 0.5 // fade the tail
		}
		// Drops passing through light glow brighter.
		if g := s.glow.at(x, y); g != (rgb{}) {
			a = min(0.95, a+g.luma()*1.3)
		}
		s.out.blend(x, y, color, a)
	}
}

func (s *scene) drawSplashes() {
	for _, p := range s.splashes {
		life := p.age / p.lifetime()
		alpha := 0.55 * (1 - life*life)
		if p.puddle {
			// expanding flat ripple ring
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
		// splash crown kicking out to the sides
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
