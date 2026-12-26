package main

import "sync"

type groundSurface uint8

const (
	drySurface groundSurface = iota
	waterSurface
	railSurface
)

type groundTile struct {
	gloss   float32
	color   rgb
	surface groundSurface
}

type groundGrid struct {
	w, top    int
	tiles     []groundTile
	snowNoise func() []float32
}

func newGroundGrid(w, top, bottom int) groundGrid {
	return groundGrid{
		w:     w,
		top:   top,
		tiles: make([]groundTile, w*(bottom-top)),
		snowNoise: sync.OnceValue(func() []float32 {
			noise := make([]float32, w*(bottom-top))
			for i := range noise {
				noise[i] = float32(snowNoise(i%w, top+i/w))
			}
			return noise
		}),
	}
}

func (g *groundGrid) index(x, y int) (int, bool) {
	i := (y-g.top)*g.w + x
	return i, x >= 0 && x < g.w && y >= g.top && i < len(g.tiles)
}

func (g *groundGrid) set(x, y int, tile groundTile) {
	if i, ok := g.index(x, y); ok {
		g.tiles[i] = tile
	}
}

func (g *groundGrid) floodAt(x, y int, gloss float32) {
	if i, ok := g.index(x, y); ok {
		g.tiles[i].surface, g.tiles[i].gloss = waterSurface, gloss
	}
}

func (g *groundGrid) surfaceAt(x, y int) groundSurface {
	if i, ok := g.index(x, y); ok {
		return g.tiles[i].surface
	}
	return drySurface
}

func (g *groundGrid) row(y int) []groundTile {
	start := (y - g.top) * g.w
	return g.tiles[start : start+g.w]
}
