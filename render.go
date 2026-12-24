package main

import (
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	enterScreen = "\x1b[?1049h\x1b[?25l\x1b[?7l\x1b[2J" // 代替画面・カーソル非表示・自動折り返しなし
	leaveScreen = "\x1b[0m\x1b[?7h\x1b[?25h\x1b[?1049l"

	hudColumn = 1
	hudInk    = 0.42 // 文字の濃さ（0 で背景に溶け、1 で hudColor そのもの）
)

var hudColor = hex(0xcfe0ff)

// cell は 1 文字分の表示。char が 0 なら上下 2 ピクセルのドット絵、
// それ以外なら文字で、top を文字色、bottom を背景色に使う。
type cell struct {
	top, bottom rgb
	char        rune
}

const (
	wideTail = -1 // 全角文字の右半分。左半分と一緒に描かれる
	unknown  = -2 // 画面に何が出ているか分からない
)

// renderer は canvas を端末に描く。1 セルを上下 2 ピクセルとして使い、
// 前のフレームから変わったセルだけを書き出す。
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

// draw は 1 フレームを書き出す。hud の各行は、最後の行が最下行に来るように重ねる。
func (r *renderer) draw(c *canvas, hud ...string) error {
	r.buf = append(r.buf, "\x1b[?2026h"...) // 同期出力。対応端末ではちらつかない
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
	// 日本語入力の変換中の文字は、端末がカーソルの位置に描く（カーソルを隠していても）。
	// 絵の上を飛び回らないよう、カーソルはいつも右下の隅に置いておく。
	r.moveTo(r.rows-1, r.cols-1)
	r.buf = append(r.buf, "\x1b[?2026l"...)

	_, err := r.out.Write(r.buf)
	r.buf = r.buf[:0]
	return err
}

// overlay は line に hud の文字を重ねる。目立たないよう、背景は絵の色のままにして
// 文字もその色に寄せる。空白のセルには絵がそのまま見える。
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

// color は SGR の色指定を書く。base は 38（文字色）か 48（背景色）。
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

// to256 は xterm 256 色のうち、6×6×6 キューブとグレースケールから一番近い色を選ぶ。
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

// runeWidth は表示幅。HUD には ASCII と矢印、漢字・かなしか出さない。矢印の幅は
// 端末の設定によるが、絵に使う ▀ と同じ扱いなので、絵が崩れない端末なら 1 になる。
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
