package main

import "math"

type rgb struct{ r, g, b uint8 }

func hex(v uint32) rgb { return rgb{uint8(v >> 16), uint8(v >> 8), uint8(v)} }

func clamp01(t float64) float64 { return math.Max(0, math.Min(1, t)) }

// mix blends from a toward b by t (0..1).
func mix(a, b rgb, t float64) rgb {
	t = clamp01(t)
	ch := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return rgb{ch(a.r, b.r), ch(a.g, b.g), ch(a.b, b.b)}
}

// add performs additive light blending, saturating at white.
func add(a, b rgb) rgb {
	ch := func(x, y uint8) uint8 { return uint8(min(255, int(x)+int(y))) }
	return rgb{ch(a.r, b.r), ch(a.g, b.g), ch(a.b, b.b)}
}

func (c rgb) scale(t float64) rgb { return mix(rgb{}, c, t) }

// luma returns perceived brightness in 0..1.
func (c rgb) luma() float64 {
	return (0.299*float64(c.r) + 0.587*float64(c.g) + 0.114*float64(c.b)) / 255
}

// canvas is a pixel buffer. Out-of-bounds writes are ignored so callers
// do not have to clip to the edges.
type canvas struct {
	w, h int
	px   []rgb
}

func newCanvas(w, h int) *canvas { return &canvas{w: w, h: h, px: make([]rgb, w*h)} }

func (c *canvas) inside(x, y int) bool { return x >= 0 && x < c.w && y >= 0 && y < c.h }

func (c *canvas) at(x, y int) rgb {
	if !c.inside(x, y) {
		return rgb{}
	}
	return c.px[y*c.w+x]
}

func (c *canvas) set(x, y int, v rgb) {
	if c.inside(x, y) {
		c.px[y*c.w+x] = v
	}
}

func (c *canvas) blend(x, y int, v rgb, t float64) {
	if c.inside(x, y) {
		i := y*c.w + x
		c.px[i] = mix(c.px[i], v, t)
	}
}

// bayer returns an ordered-dither threshold in 0..1, breaking up color
// bands into checkerboard patterns for low-color pixel-art gradients.
func bayer(x, y int) float64 {
	m := [4][4]float64{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	return (m[y&3][x&3] + 0.5) / 16
}

// dither quantizes v (0..1) into steps levels using Bayer dithering.
func dither(v float64, steps, x, y int) float64 {
	return clamp01(math.Floor(v*float64(steps)+bayer(x, y)) / float64(steps))
}
