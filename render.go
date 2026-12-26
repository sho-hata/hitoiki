package main

import (
	"io"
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

// renderer draws a canvas to the terminal using two vertical pixels per cell,
// emitting only cells that changed since the previous frame.
type renderer struct {
	out       io.Writer
	trueColor bool

	cols, rows int
	prev       []cell
	buf        []byte
}

func (r *renderer) resize(cols, rows int) {
	r.cols, r.rows = cols, rows
	r.prev = make([]cell, cols*rows)
	for i := range r.prev {
		r.prev[i].char = unknown
	}
	r.buf = append(r.buf[:0], "\x1b[0m\x1b[2J"...)
}

// draw writes one frame. hud lines are overlaid so the last line sits on the bottom row.
func (r *renderer) draw(c *canvas, hud ...string) error {
	r.buf = append(r.buf, "\x1b[?2026h"...) // synchronized output to prevent flicker on supporting terminals
	var pen cell
	penSet := false
	for row := range r.rows {
		line := make([]cell, r.cols)
		for col := range line {
			line[col] = cell{top: c.at(col, row*2), bottom: c.at(col, row*2+1)}
		}
		if i := row - (r.rows - len(hud)); i >= 0 {
			overlay(line, hud[i])
		}
		cursor := -1
		for col, now := range line {
			i := row*r.cols + col
			if r.prev[i] == now {
				continue
			}
			r.prev[i] = now
			if now.char == wideTail {
				continue
			}

			if cursor != col {
				r.moveTo(row, col)
			}
			if !penSet || pen.bottom != now.bottom {
				r.color(48, now.bottom)
				pen.bottom = now.bottom
			}
			char := now.char
			if char == 0 {
				char = '▀'
				if now.top == now.bottom {
					char = ' '
				}
			}
			if !penSet || (char != ' ' && pen.top != now.top) {
				r.color(38, now.top)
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

	_, err := r.out.Write(r.buf)
	r.buf = r.buf[:0]
	return err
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

// color writes an SGR color escape; base is 38 (foreground) or 48 (background).
func (r *renderer) color(base int64, c rgb) {
	r.buf = append(r.buf, "\x1b["...)
	r.buf = strconv.AppendInt(r.buf, base, 10)
	if r.trueColor {
		r.buf = append(r.buf, ";2;"...)
		r.buf = strconv.AppendInt(r.buf, int64(c.r), 10)
		r.buf = append(r.buf, ';')
		r.buf = strconv.AppendInt(r.buf, int64(c.g), 10)
		r.buf = append(r.buf, ';')
		r.buf = strconv.AppendInt(r.buf, int64(c.b), 10)
	} else {
		r.buf = append(r.buf, ";5;"...)
		r.buf = strconv.AppendInt(r.buf, int64(to256(c)), 10)
	}
	r.buf = append(r.buf, 'm')
}

// to256 picks the closest color in the xterm 256-color 6x6x6 cube and grayscale ramp.
func to256(c rgb) int {
	levels := [6]int{0, 95, 135, 175, 215, 255}
	nearest := func(v uint8) int {
		best := 0
		for i, level := range levels {
			if abs(level-int(v)) < abs(levels[best]-int(v)) {
				best = i
			}
		}
		return best
	}
	distance := func(r, g, b int) int {
		dr, dg, db := r-int(c.r), g-int(c.g), b-int(c.b)
		return 2*dr*dr + 4*dg*dg + 3*db*db
	}
	ri, gi, bi := nearest(c.r), nearest(c.g), nearest(c.b)
	gray := max(0, min(23, ((int(c.r)+int(c.g)+int(c.b))/3-3)/10))
	level := 8 + gray*10
	if distance(level, level, level) < distance(levels[ri], levels[gi], levels[bi]) {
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
