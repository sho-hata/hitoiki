package main

import (
	"fmt"
	"testing"
)

// countingWriter discards output and records how many bytes frames wrote.
type countingWriter struct{ total, peak int }

func (w *countingWriter) write(p []byte) []byte {
	w.total += len(p)
	w.peak = max(w.peak, len(p))
	return p[:0]
}

var benchPlaces = [placeCount]string{"city", "paddy", "sea", "factory", "temple", "station"}

var benchSizes = []struct {
	name       string
	cols, rows int
}{
	{"120x40", 120, 40},
	{"320x90", 320, 90},
}

var benchWeathers = []struct {
	name string
	now  weather
}{
	{"rain5", weather{kind: kindRain, level: 5, wind: 1}},
	{"snow5", weather{kind: kindSnow, level: 5, wind: 1}},
	{"stars", weather{level: 0, wind: 1}},
	{"storm", weather{kind: kindRain, level: 3, wind: 1, thunder: true}},
}

// BenchmarkFrame measures one steady-state frame: simulate, composite, diff, and encode.
// B/frame is the terminal output per frame, the cost a slow terminal or SSH link pays.
func BenchmarkFrame(b *testing.B) {
	for _, size := range benchSizes {
		for _, w := range benchWeathers {
			for place := range placeCount {
				for _, trueColor := range []bool{true, false} {
					color := "256"
					if trueColor {
						color = "tc"
					}
					name := fmt.Sprintf("%s/%s/%s/%s", size.name, w.name, benchPlaces[place], color)
					b.Run(name, func(b *testing.B) {
						out := &countingWriter{}
						r := &renderer{trueColor: trueColor}
						r.resize(size.cols, size.rows)
						s := newScene(size.cols, size.rows*2, place, w.now, 1)
						var buf []byte
						for range 48 { // settle transitions and fill the diff buffer
							s.update(1.0 / defaultFPS)
							buf = r.frame(buf, s.draw(), "")[:0]
						}
						b.ReportAllocs()
						b.ResetTimer()
						for b.Loop() {
							s.update(1.0 / defaultFPS)
							buf = out.write(r.frame(buf, s.draw(), ""))
						}
						b.ReportMetric(float64(out.total)/float64(b.N), "B/frame")
						b.ReportMetric(float64(out.peak), "peakB/frame")
					})
				}
			}
		}
	}
}

// BenchmarkNewScene measures the stall when the scene is rebuilt on resize or place change.
func BenchmarkNewScene(b *testing.B) {
	for _, size := range benchSizes {
		for place := range placeCount {
			b.Run(size.name+"/"+benchPlaces[place], func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					s := newScene(size.cols, size.rows*2, place, weather{level: 3, wind: 1}, 1)
					s.draw()
				}
			})
		}
	}
}
