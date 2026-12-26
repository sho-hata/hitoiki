package main

import (
	"bytes"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// fakeTerminal interprets only the escape sequences emitted by renderer.
type fakeTerminal struct {
	t        *testing.T
	cols     int
	cells    []cell
	row, col int
	pen      cell
}

func (f *fakeTerminal) Write(p []byte) (int, error) {
	for rest := p; len(rest) > 0; {
		if rest[0] == 0x1b {
			end := bytes.IndexFunc(rest[2:], func(r rune) bool { return r >= 0x40 && r <= 0x7e }) + 2
			f.escape(string(rest[2:end]), rest[end])
			rest = rest[end+1:]
			continue
		}
		r, size := utf8.DecodeRune(rest)
		rest = rest[size:]
		i := f.row*f.cols + f.col
		switch r {
		case ' ':
			f.cells[i] = cell{top: f.pen.bottom, bottom: f.pen.bottom}
		case '▀':
			f.cells[i] = f.pen
		default:
			f.cells[i] = cell{f.pen.top, f.pen.bottom, r}
			if runeWidth(r) == 2 {
				f.cells[i+1] = cell{f.pen.top, f.pen.bottom, wideTail}
			}
		}
		if r == '▀' {
			f.col++
		} else {
			f.col += runeWidth(r)
		}
	}
	return len(p), nil
}

func (f *fakeTerminal) escape(params string, final byte) {
	var n []int
	for part := range strings.SplitSeq(params, ";") {
		v, _ := strconv.Atoi(part)
		n = append(n, v)
	}
	switch {
	case final == 'H':
		f.row, f.col = n[0]-1, n[1]-1
	case final == 'm' && len(n) == 5:
		c := rgb{uint8(n[2]), uint8(n[3]), uint8(n[4])}
		if n[0] == 38 {
			f.pen.top = c
		} else {
			f.pen.bottom = c
		}
	case final == 'm' && len(n) == 3 && n[1] == 5:
		c := rgb{r: uint8(n[2])}
		if n[0] == 38 {
			f.pen.top = c
		} else {
			f.pen.bottom = c
		}
	case final == 'm', final == 'J', strings.HasPrefix(params, "?2026"):
	default:
		f.t.Fatalf("unknown escape sequence: %q%c", params, final)
	}
}

func TestRendererMatchesCanvas(t *testing.T) {
	const cols, rows = 60, 20
	for _, trueColor := range []bool{true, false} {
		term := &fakeTerminal{t: t, cols: cols, cells: make([]cell, cols*rows)}
		r := &renderer{out: term, trueColor: trueColor}
		r.resize(cols, rows)
		s := newScene(cols, rows*2, placeCity, weather{level: 4, wind: 2}, 1)
		huds := []string{"", "↑↓ 嵐 5/5  ←→ 風 >>>", "雨 a雪", "a雨 雪", ""}
		for i := range 100 {
			s.update(testStep)
			c := s.draw()
			hud := huds[i/20]
			if err := r.draw(c, hud); err != nil {
				t.Fatal(err)
			}
			if term.row != rows-1 || term.col != cols-1 {
				t.Fatalf("trueColor=%v frame %d: cursor left at (%d, %d), want bottom-right", trueColor, i, term.col, term.row)
			}
			var shown strings.Builder
			for row := range rows {
				for col := range cols {
					got := term.cells[row*cols+col]
					if row == rows-1 && got.char != 0 {
						if got.char != wideTail {
							shown.WriteRune(got.char)
						}
						continue
					}
					want := cell{top: c.at(col, row*2), bottom: c.at(col, row*2+1)}
					if !trueColor {
						want.top = rgb{r: uint8(to256(want.top))}
						want.bottom = rgb{r: uint8(to256(want.bottom))}
					}
					if got != want {
						t.Fatalf("trueColor=%v frame %d (%d, %d): got %v, want %v", trueColor, i, col, row, got, want)
					}
				}
			}
			if want := strings.ReplaceAll(hud, " ", ""); shown.String() != want {
				t.Fatalf("trueColor=%v frame %d HUD text: got %q, want %q", trueColor, i, shown.String(), want)
			}
		}
	}
}

func TestHUDText(t *testing.T) {
	for level := minLevel; level <= maxLevel; level++ {
		for wind := -maxWind; wind <= maxWind; wind++ {
			for _, on := range []bool{false, true} {
				now := weather{kind: kindSnow, level: level, wind: wind, thunder: on}
				for place := range placeCount {
					for _, m := range []*messages{&english, &japanese} {
						for _, now := range []weather{now, {level: level, wind: wind, thunder: on}} {
							if text := m.hudText(place, now, on, 80); !strings.Contains(text, m.quit) {
								t.Errorf("%+v: key hints do not fit in 80 columns: %q", now, text)
							}
							for cols := range 120 {
								if text := m.hudText(place, now, on, cols); text != "" && hudColumn+textWidth(text) > cols {
									t.Errorf("overflows %d columns: %q", cols, text)
								}
							}
						}
					}
				}
			}
		}
	}
	if text := japanese.hudText(placeSea, weather{wind: 3, thunder: true}, false, 80); text != "↑↓ 星空 0/5  b 工場  enter 流れ星  space 停止  q 終了" {
		t.Errorf("starry HUD = %q", text)
	}
	if text := japanese.hudText(placeCity, weather{kind: kindSnow, level: 3, wind: 3, thunder: true}, false, 80); text != "↑↓本降り 3/5  ←→風 >>>  s雨  t雷 ON  b田んぼ  enter落雷  space停止  q終了" {
		t.Errorf("80-col HUD = %q", text)
	}
	if text := japanese.hudText(placeCity, weather{level: 3, wind: 1}, false, 30); text != "本降り 3/5  風 >" {
		t.Errorf("narrow HUD = %q", text)
	}
}

func TestEnglishHUDText(t *testing.T) {
	blizzard := weather{kind: kindSnow, level: 4, wind: 3, thunder: true}
	for _, c := range []struct {
		now    weather
		paused bool
		cols   int
		want   string
	}{
		{blizzard, false, 120, "↑↓ heavy snow 4/5  ←→ wind >>>  s rain  t thunder ON  b paddy  enter bolt  space pause  q quit"},
		{blizzard, false, 80, "↑↓ heavy snow 4/5  ←→ >>>  s rain  t thunder ON  b paddy  enter bolt  q quit"},
		{blizzard, true, 80, "↑↓ heavy snow 4/5  ←→ >>>  s rain  t thunder ON  b paddy  space play  q quit"},
		{blizzard, false, 40, "heavy snow 4/5  wind >>>"},
		{weather{level: 3}, false, 80, "↑↓ rain 3/5  ←→ -  s snow  t thunder  b paddy  enter bolt  q quit"},
		{weather{level: 3}, false, 40, "rain 3/5  no wind"},
		{weather{wind: 3}, false, 80, "↑↓ starry 0/5  b paddy  enter shooting star  space pause  q quit"},
	} {
		if got := english.hudText(placeCity, c.now, c.paused, c.cols); got != c.want {
			t.Errorf("%d-col HUD = %q, want %q", c.cols, got, c.want)
		}
	}
}

func TestLanguage(t *testing.T) {
	for _, c := range []struct {
		args, all, messages, lang string
		want                      *messages
	}{
		{"", "", "", "", &english},
		{"", "", "", "ja_JP.UTF-8", &japanese},
		{"", "", "", "en_US.UTF-8", &english},
		{"", "", "en_US.UTF-8", "ja_JP.UTF-8", &english},
		{"", "ja_JP.UTF-8", "en_US.UTF-8", "C", &japanese},
		{"-lang en", "", "", "ja_JP.UTF-8", &english},
		{"-lang ja", "", "", "en_US.UTF-8", &japanese},
		{"-lang en -h", "", "", "ja_JP.UTF-8", &english},
		{"-lang en -x", "", "", "ja_JP.UTF-8", &english},
		{"-lang fr", "", "", "ja_JP.UTF-8", &japanese},
	} {
		env := map[string]string{"LC_ALL": c.all, "LC_MESSAGES": c.messages, "LANG": c.lang}
		opts, err := parseOptions(strings.Fields(c.args), func(name string) string { return env[name] })
		if opts.text != c.want {
			t.Errorf("%+v: wrong language", c)
		}
		if bad := c.args == "-lang fr" || strings.HasSuffix(c.args, "-x") || strings.HasSuffix(c.args, "-h"); (err != nil) != bad {
			t.Errorf("%+v: err = %v", c, err)
		}
	}
}

// Ensure no flag or message is added to only one language.
func TestMessagesAreComplete(t *testing.T) {
	for name, m := range map[string]*messages{"english": &english, "japanese": &japanese} {
		for _, flag := range []string{"-bg", "-snow", "-thunder", "-level", "-stars", "-wind", "-fps", "-seed", "-color", "-lang"} {
			if !strings.Contains(m.usage, "\n  "+flag+" ") {
				t.Errorf("%s usage is missing %s", name, flag)
			}
		}
		v := reflect.ValueOf(*m)
		for i := range v.NumField() {
			if field := v.Type().Field(i).Name; field != "tight" && v.Field(i).IsZero() {
				t.Errorf("%s.%s is empty", name, field)
			}
		}
	}
}

func TestRendererWritesOnlyChanges(t *testing.T) {
	var out bytes.Buffer
	r := &renderer{out: &out, trueColor: true}
	r.resize(10, 5)
	c := newCanvas(10, 10)
	r.draw(c, "")
	out.Reset()
	r.draw(c, "")
	if strings.ContainsAny(out.String(), " ▀") {
		t.Errorf("wrote cells despite no changes: %q", out.String())
	}
	c.set(3, 4, rgb{255, 0, 0})
	out.Reset()
	r.draw(c, "")
	if n := strings.Count(out.String(), "▀"); n != 1 || !strings.Contains(out.String(), "\x1b[3;4H") {
		t.Errorf("expected exactly 1 cell written: %q", out.String())
	}
}

func TestRenderer256DiffsMappedColors(t *testing.T) {
	var out bytes.Buffer
	r := &renderer{out: &out, trueColor: false}
	r.resize(4, 2)
	c := newCanvas(4, 4)
	a, b := rgb{10, 10, 10}, rgb{12, 12, 12}
	if to256(a) != to256(b) {
		t.Fatalf("expected same 256-color index for %v and %v", a, b)
	}
	c.set(1, 0, a)
	c.set(1, 1, b)
	r.draw(c, "")
	if strings.Contains(out.String(), "▀") {
		t.Errorf("expected solid space when top and bottom map to same 256-color: %q", out.String())
	}

	c.set(1, 0, b)
	out.Reset()
	r.draw(c, "")
	if strings.ContainsAny(out.String(), " ▀") {
		t.Errorf("wrote cells despite identical 256-color index: %q", out.String())
	}

	c.set(1, 0, rgb{255, 0, 0})
	out.Reset()
	r.draw(c, "")
	if n := strings.Count(out.String(), "▀"); n != 1 || !strings.Contains(out.String(), "\x1b[1;2H") {
		t.Errorf("expected exactly 1 cell written: %q", out.String())
	}
}

func TestTo256(t *testing.T) {
	for want, c := range map[int]rgb{16: {}, 231: {255, 255, 255}, 196: {255, 0, 0}, 21: {0, 0, 255}, 244: {128, 128, 128}} {
		if got := to256(c); got != want {
			t.Errorf("to256(%v) = %d, want %d", c, got, want)
		}
	}
}

func TestParseKeys(t *testing.T) {
	for input, want := range map[string][]key{
		"q":                {keyQuit},
		"\x03":             {keyQuit},
		"\x1b":             {keyQuit},
		"\x1b[A\x1b[B":     {keyUp, keyDown},
		"\x1bOC\x1bOD":     {keyRight, keyLeft},
		"\x1b[1;2A":        {keyUp},
		"\x1b[3~ ":         {keyPause},
		"\x1b[":            nil,
		"\r":               {keySummon},
		"\x1bx":            nil,
		"ｑあｊ全角q":           {keyQuit}, // ignore full-width characters
		"kjhlstbz":         {keyUp, keyDown, keyLeft, keyRight, keyKind, keyThunder, keyPlace},
		"\x1b[200~\x1b[Aq": {keyUp, keyQuit},
	} {
		if got := parseKeys([]byte(input)); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("parseKeys(%q) = %v, want %v", input, got, want)
		}
	}
}

func TestParseOptions(t *testing.T) {
	env := func(colorTerm string) func(string) string {
		return func(name string) string {
			if name == "COLORTERM" {
				return colorTerm
			}
			return ""
		}
	}
	opts, err := parseOptions([]string{"-level", "5", "-wind", "-3", "-seed", "9"}, env("truecolor"))
	if err != nil || opts.level != 5 || opts.wind != -3 || opts.seed != 9 || !opts.trueColor {
		t.Errorf("opts = %+v, err = %v", opts, err)
	}
	for args, want := range map[string]weather{
		"-snow":           {kindSnow, 3, 1, false},
		"-thunder":        {kindRain, 3, 1, true},
		"-level 0":        {kindRain, 0, 1, false},
		"-stars":          {kindRain, 0, 1, false},
		"-snow -stars":    {kindSnow, 0, 1, false},
		"-stars -level 4": {kindRain, 0, 1, false},
	} {
		if opts, err := parseOptions(strings.Fields(args), env("")); err != nil || opts.weather != want {
			t.Errorf("%s: %+v, err = %v", args, opts.weather, err)
		}
	}
	for name, place := range map[string]placeKind{"city": placeCity, "paddy": placePaddy, "sea": placeSea, "factory": placeFactory, "temple": placeTemple, "station": placeStation} {
		if opts, err := parseOptions([]string{"-bg", name}, env("")); err != nil || opts.place != place {
			t.Errorf("-bg %s: place = %v, err = %v", name, opts.place, err)
		}
	}
	if opts, _ := parseOptions(nil, env("")); opts.trueColor {
		t.Error("enabled truecolor without COLORTERM")
	}
	for _, args := range [][]string{{"-level", "-1"}, {"-level", "6"}, {"-wind", "4"}, {"-fps", "0"}, {"-color", "x"}, {"rain"}, {"-x"}, {"-bg", "moon"}} {
		if _, err := parseOptions(args, env("")); err == nil {
			t.Errorf("expected error for %v", args)
		}
	}
}

func TestPress(t *testing.T) {
	w := weather{level: 3, wind: 1}
	for _, step := range []struct {
		key  key
		want weather
	}{
		{keyThunder, weather{kindRain, 3, 1, true}},
		{keyKind, weather{kindSnow, 3, 1, true}},
		{keyLeft, weather{kindSnow, 3, 0, true}},
		{keyDown, weather{kindSnow, 2, 0, true}},
		{keyDown, weather{kindSnow, 1, 0, true}},
		{keyDown, weather{kindSnow, 0, 0, true}},
		{keyDown, weather{kindSnow, 0, 0, true}},
		// Under a starry sky only level changes; raising it restores the previous weather.
		{keyLeft, weather{kindSnow, 0, 0, true}},
		{keyThunder, weather{kindSnow, 0, 0, true}},
		{keyKind, weather{kindSnow, 0, 0, true}},
		{keyUp, weather{kindSnow, 1, 0, true}},
		{keyKind, weather{kindRain, 1, 0, true}},
	} {
		if w = w.press(step.key); w != step.want {
			t.Fatalf("after key %v: got %+v, want %+v", step.key, w, step.want)
		}
	}
}
