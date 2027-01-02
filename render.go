package main

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	enterScreen = "\x1b[?1049h\x1b[?25l\x1b[?7l\x1b[2J" // alt screen, hide cursor, disable wrap, clear
	leaveScreen = "\x1b[0m\x1b[?7h\x1b[?25h\x1b[?1049l"

	hudColumn = 1
	hudInk    = 0.42 // text opacity (0 blends into background, 1 is full hudColor)
)

var hudColor = hex(0xcfe0ff)

// cell represents one terminal cell. When char is 0 it holds two vertical
// pixels; otherwise it displays char with top as foreground and bottom as background.
type cell struct {
	top, bottom rgb
	char        rune
}

const (
	wideTail = -1 // trailing half of a wide character, drawn together with its leading cell
	unknown  = -2 // cell contents on screen are unknown
)

type ink uint32

const paletteInk ink = 1 << 24

func trueColorInk(c rgb) ink { return ink(c.r)<<16 | ink(c.g)<<8 | ink(c.b) }

func nearestPaletteInk(c rgb) ink { return paletteInk | ink(to256(c)) }

type inkedCell struct {
	top, bottom ink
	char        rune
}

func (r *renderer) inked(c cell) inkedCell {
	if r.trueColor {
		return inkedCell{trueColorInk(c.top), trueColorInk(c.bottom), c.char}
	}
	top := nearestPaletteInk(c.top)
	bottom := top
	if c.bottom != c.top {
		bottom = nearestPaletteInk(c.bottom)
	}
	return inkedCell{top, bottom, c.char}
}

// renderer encodes a canvas as terminal output using two vertical pixels per cell,
// emitting only cells that changed since the previous frame.
type renderer struct {
	trueColor bool

	cols, rows int
	shown      []cell // canvas colors behind the cells in prev; unchanged cells skip color mapping
	prev       []inkedCell
	line       []cell
	buf        []byte
	cleared    bool // the next frame must clear the screen first
}

func (r *renderer) resize(cols, rows int) {
	r.cols, r.rows = cols, rows
	r.prev = make([]inkedCell, cols*rows)
	r.shown = make([]cell, cols*rows)
	for i := range r.prev {
		r.prev[i].char = unknown
		r.shown[i].char = unknown
	}
	r.line = make([]cell, cols)
	r.cleared = true
}

// frame appends one frame to dst and returns it. hud lines are overlaid so the
// last line sits on the bottom row.
func (r *renderer) frame(dst []byte, c *canvas, hud ...string) []byte {
	r.buf = append(dst, "\x1b[?2026h"...) // synchronized output to prevent flicker on supporting terminals
	if r.cleared {
		// Clear inside the synchronized update so a resize never shows a blank screen.
		r.buf = append(r.buf, "\x1b[0m\x1b[2J"...)
		r.cleared = false
	}
	var pen inkedCell
	penSet := false
	direct := c.w == r.cols && c.h >= r.rows*2
	for row := range r.rows {
		hudLine := ""
		if i := row - (r.rows - len(hud)); i >= 0 {
			hudLine = hud[i]
		}
		var topRow, botRow []rgb
		if direct {
			topRow = c.px[row*2*c.w : row*2*c.w+r.cols]
			botRow = c.px[(row*2+1)*c.w : (row*2+1)*c.w+r.cols]
		}
		if hudLine != "" {
			if direct {
				for col := range r.line {
					r.line[col] = cell{top: topRow[col], bottom: botRow[col]}
				}
			} else {
				for col := range r.line {
					r.line[col] = cell{top: c.at(col, row*2), bottom: c.at(col, row*2+1)}
				}
			}
			overlay(r.line, hudLine)
		}
		cursor := -1
		base := row * r.cols
		for col := range r.cols {
			var source cell
			switch {
			case hudLine != "":
				source = r.line[col]
			case direct:
				source = cell{top: topRow[col], bottom: botRow[col]}
			default:
				source = cell{top: c.at(col, row*2), bottom: c.at(col, row*2+1)}
			}
			i := base + col
			if r.shown[i] == source {
				continue
			}
			r.shown[i] = source
			now := r.inked(source)
			if r.prev[i] == now {
				continue
			}
			r.prev[i] = now
			if now.char == wideTail {
				continue
			}

			switch {
			case cursor < 0 || cursor > col:
				r.moveTo(row, col)
			case cursor < col:
				r.forward(col - cursor)
			}
			char := now.char
			if char == 0 {
				char = '▀'
				if now.top == now.bottom {
					char = ' '
				}
			}
			setBottom := !penSet || pen.bottom != now.bottom
			setTop := !penSet || (char != ' ' && pen.top != now.top)
			r.buf = appendPen(r.buf, setBottom, now.bottom, setTop, now.top)
			if setBottom {
				pen.bottom = now.bottom
			}
			if setTop {
				pen.top = now.top
			}
			penSet = true
			r.buf = utf8.AppendRune(r.buf, char)
			cursor = col + 1
			if now.char > 0 {
				cursor = col + runeWidth(char)
			}
		}
	}
	// Terminals draw IME preedit text at the cursor even when the cursor is hidden.
	// Keep the cursor parked in the bottom-right corner so it does not jump across the art.
	r.moveTo(r.rows-1, r.cols-1)
	r.buf = append(r.buf, "\x1b[?2026l"...)
	out := r.buf
	r.buf = nil // the caller owns the returned buffer until it passes it back as dst
	return out
}

// overlay places hud text onto line. To keep it unobtrusive, the background stays
// the art's color and the foreground is tinted toward it; spaces leave the art untouched.
func overlay(line []cell, hud string) {
	col := hudColumn
	for _, char := range hud {
		width := runeWidth(char)
		if col+width > len(line) {
			return
		}
		if char != ' ' {
			under := mix(line[col].top, line[col].bottom, 0.5)
			text := cell{top: mix(under, hudColor, hudInk), bottom: under, char: char}
			line[col] = text
			if width == 2 {
				text.char = wideTail
				line[col+1] = text
			}
		}
		col += width
	}
}

func (r *renderer) moveTo(row, col int) {
	r.buf = append(r.buf, "\x1b["...)
	r.buf = strconv.AppendInt(r.buf, int64(row+1), 10)
	r.buf = append(r.buf, ';')
	r.buf = strconv.AppendInt(r.buf, int64(col+1), 10)
	r.buf = append(r.buf, 'H')
}

// forward moves the cursor n columns right; it is shorter than an absolute move.
func (r *renderer) forward(n int) {
	r.buf = append(r.buf, "\x1b["...)
	if n > 1 {
		r.buf = strconv.AppendInt(r.buf, int64(n), 10)
	}
	r.buf = append(r.buf, 'C')
}

// appendPen sets the background and/or foreground in a single SGR sequence.
func appendPen(buf []byte, setBottom bool, bottom ink, setTop bool, top ink) []byte {
	if !setBottom && !setTop {
		return buf
	}
	buf = append(buf, "\x1b["...)
	if setBottom {
		buf = appendInk(buf, "48;", bottom)
	}
	if setBottom && setTop {
		buf = append(buf, ';')
	}
	if setTop {
		buf = appendInk(buf, "38;", top)
	}
	return append(buf, 'm')
}

func appendInk(buf []byte, sgr string, k ink) []byte {
	buf = append(buf, sgr...)
	if k&paletteInk != 0 {
		buf = append(buf, "5;"...)
		buf = appendByte(buf, uint8(k))
	} else {
		buf = append(buf, "2;"...)
		buf = appendByte(buf, uint8(k>>16))
		buf = append(buf, ';')
		buf = appendByte(buf, uint8(k>>8))
		buf = append(buf, ';')
		buf = appendByte(buf, uint8(k))
	}
	return buf
}

func appendByte(buf []byte, v uint8) []byte {
	if v >= 100 {
		buf = append(buf, '0'+v/100)
	}
	if v >= 10 {
		buf = append(buf, '0'+(v/10)%10)
	}
	return append(buf, '0'+v%10)
}

var cubeLevels = [6]int{0, 95, 135, 175, 215, 255}

// to256 picks the closest color in the xterm 256-color 6x6x6 cube and grayscale ramp.
func to256(c rgb) int {
	nearest := func(v uint8) int {
		if v < 48 {
			return 0
		}
		return max(1, (int(v)-36)/40)
	}
	distance := func(r, g, b int) int {
		dr, dg, db := r-int(c.r), g-int(c.g), b-int(c.b)
		return 2*dr*dr + 4*dg*dg + 3*db*db
	}
	ri, gi, bi := nearest(c.r), nearest(c.g), nearest(c.b)
	gray := max(0, min(23, ((int(c.r)+int(c.g)+int(c.b))/3-3)/10))
	level := 8 + gray*10
	if distance(level, level, level) < distance(cubeLevels[ri], cubeLevels[gi], cubeLevels[bi]) {
		return 232 + gray
	}
	return 16 + 36*ri + 6*gi + bi
}

func abs(v int) int { return max(v, -v) }

// runeWidth returns the display width of r. The HUD only emits ASCII, arrows, and
// Japanese characters. Arrow width depends on terminal settings, but matches ▀, so
// any terminal that renders the pixel art cleanly treats arrows as width 1.
func runeWidth(r rune) int {
	if r < 0x80 || strings.ContainsRune("←↑→↓", r) {
		return 1
	}
	return 2
}

func textWidth(s string) (width int) {
	for _, r := range s {
		width += runeWidth(r)
	}
	return width
}
