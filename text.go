package main

import (
	"fmt"
	"strings"
)

// messages holds localized UI and error strings, one instance per language.
type messages struct {
	usage string

	levels       map[weatherKind][maxLevel + 1]string
	kinds        map[weatherKind]string
	places       [placeCount]string
	thunder      string
	bolt         string
	shootingStar string
	pause        string
	resume       string
	quit         string
	wind         string
	noWind       string
	// tight reports whether spaces between keys and labels can be omitted legibly.
	tight bool

	notTerminal string
	extraArg    string
	badLevel    string
	badWind     string
	badFPS      string
	badPlace    string
	badColor    string
	badLang     string
}

// languageOf selects the display language from -lang and POSIX locale env vars,
// falling back to English when not Japanese.
func languageOf(mode string, getenv func(string) string) (*messages, bool) {
	switch mode {
	case "en":
		return &english, true
	case "ja":
		return &japanese, true
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := getenv(name); value != "" {
			if strings.HasPrefix(value, "ja") {
				return &japanese, mode == "auto"
			}
			break
		}
	}
	return &english, mode == "auto"
}

// windText formats wind direction and strength.
func (m *messages) windText(wind int) string {
	if wind == 0 {
		return m.noWind
	}
	return m.wind + " " + windArrows(wind)
}

func windArrows(wind int) string {
	switch {
	case wind < 0:
		return strings.Repeat("<", -wind)
	case wind > 0:
		return strings.Repeat(">", wind)
	}
	return "-"
}

// hudText formats the current weather and key hints for the bottom row, shortening to fit cols.
func (m *messages) hudText(place placeKind, now weather, paused bool, cols int) string {
	type hint struct{ key, label string }
	status := fmt.Sprintf("%s %d/%d", m.levels[now.kind][now.level], now.level, maxLevel)
	level := hint{"↑↓", status}
	wind := hint{"←→", m.windText(now.wind)}
	kind := hint{"s", m.kinds[kindRain+kindSnow-now.kind]}
	thunder := hint{"t", m.thunder}
	if now.thunder {
		thunder.label += " ON"
	}
	next := hint{"b", m.places[(place+1)%placeCount]}
	summon := hint{"enter", m.bolt}
	pause := hint{"space", m.pause}
	if paused {
		pause.label = m.resume
	}
	quit := hint{"q", m.quit}

	list := func(gap string, hints ...hint) string {
		var parts []string
		for _, h := range hints {
			parts = append(parts, h.key+gap+h.label)
		}
		return strings.Join(parts, "  ")
	}
	full := []hint{level, wind, kind, thunder, next, summon, pause, quit}
	if now.starry() {
		summon.label = m.shootingStar
		full = []hint{level, next, summon, pause, quit}
	} else {
		status += "  " + m.windText(now.wind)
	}
	short := list("", full...)
	if !m.tight {
		// English needs spaces between keys and labels, so drop the wind word and one hint.
		// While paused, enter does nothing, so keep the resume hint instead.
		wind.label = windArrows(now.wind)
		last := summon
		if paused {
			last = pause
		}
		if now.starry() {
			short = list(" ", level, next, last, quit)
		} else {
			short = list(" ", level, wind, kind, thunder, next, last, quit)
		}
	}
	for _, text := range []string{list(" ", full...), short, status} {
		if hudColumn+textWidth(text) <= cols {
			return text
		}
	}
	return ""
}

var english = messages{
	usage: `hitoiki - pixel-art rain, snow and starry nights for your terminal

Usage:
  hitoiki [options]

Options:
  -bg PLACE     scene: city / paddy / sea / factory / temple / station
                (default city)
  -snow         snow instead of rain
  -thunder      add lightning (with -snow, you get thundersnow)
  -level 0..5   how hard it falls; 0 clears the sky to stars
                (default 3; rain at 5 brings some lightning by itself)
  -stars        starry sky (same as -level 0, and takes precedence over -level)
  -wind -3..3   wind; negative blows left, positive blows right (default 1)
  -fps 1..60    frames per second (default 24)
  -seed N       number that decides the scenery; reuse it to get the same one
                (default random)
  -color MODE   auto / truecolor / 256 (default auto)
  -lang MODE    language: auto / en / ja (default auto, from your locale)
  -update       install the latest release, if there is a newer one, and exit

Keys:
  b             next scene: city → paddy → sea → factory → temple → station
  s             switch between rain and snow
  t             turn lightning on / off
  enter         strike a lightning bolt, or send a shooting star when starry
  ↑ ↓ (k j)     harder / lighter; at the lightest, the sky clears to stars
  ← → (h l)     push the wind left / right
  space         pause
  q esc Ctrl-C  quit

Under a starry sky, s / t / wind do nothing and disappear from the hints.
`,
	levels: map[weatherKind][maxLevel + 1]string{
		kindRain: {"starry", "drizzle", "light rain", "rain", "heavy rain", "storm"},
		kindSnow: {"starry", "flurries", "light snow", "snow", "heavy snow", "blizzard"},
	},
	kinds:        map[weatherKind]string{kindRain: "rain", kindSnow: "snow"},
	places:       [placeCount]string{"city", "paddy", "sea", "factory", "temple", "station"},
	thunder:      "thunder",
	bolt:         "bolt",
	shootingStar: "shooting star",
	pause:        "pause",
	resume:       "play",
	quit:         "quit",
	wind:         "wind",
	noWind:       "no wind",

	notTerminal: "run this directly in a terminal (pipes and redirects are not supported)",
	extraArg:    "unexpected argument: %s",
	badLevel:    "-level must be from %d to %d: %d",
	badWind:     "-wind must be from -%d to %d: %d",
	badFPS:      "-fps must be from 1 to 60: %d",
	badPlace:    "-bg must be city, paddy, sea, factory, temple or station: %s",
	badColor:    "-color must be auto, truecolor or 256: %s",
	badLang:     "-lang must be auto, en or ja: %s",
}

var japanese = messages{
	usage: `hitoiki - ターミナルにドット絵の雨・雪・星空を映す

使い方:
  hitoiki [オプション]

オプション:
  -bg PLACE     背景。city（街）/ paddy（山と田んぼ）/ sea（海）/ factory（工場地帯）/
                temple（寺）/ station（駅）（既定 city）
  -snow         雨の代わりに雪を降らせる
  -thunder      雷を落とす（-snow と一緒に使うと雪の雷になる）
  -level 0..5   降り方の強さ。0 は雨も雪もやんだ星空（既定 3。雨の 5 では -thunder なしでも時々雷が落ちる）
  -stars        星空にする（-level 0 と同じ。-level より優先）
  -wind -3..3   風。マイナスは左、プラスは右へ流れる（既定 1）
  -fps 1..60    1 秒あたりのコマ数（既定 24）
  -seed N       景色を決める数。同じ数なら同じ景色になる（既定は毎回ランダム）
  -color MODE   auto / truecolor / 256（既定 auto）
  -lang MODE    表示の言語。auto / en / ja（既定 auto。OS の言語設定に合わせる）
  -update       新しい版が出ていれば入れ替えて、終了する

操作:
  b             背景を街 → 山と田んぼ → 海 → 工場地帯 → 寺 → 駅の順に切り替える
  s             雨と雪を切り替える
  t             雷を付ける / 消す
  enter         その場で雷を落とす。星空では星を流す
  ↑ ↓ (k j)     強く / 弱く。いちばん弱くすると、やんで星空になる
  ← → (h l)     風を左へ / 右へ
  space         一時停止
  q esc Ctrl-C  終了

星空では、効かないキー（s / t / 風）は案内から消える。
`,
	levels: map[weatherKind][maxLevel + 1]string{
		kindRain: {"星空", "小雨", "雨", "本降り", "大雨", "嵐"},
		kindSnow: {"星空", "小雪", "雪", "本降り", "大雪", "吹雪"},
	},
	kinds:        map[weatherKind]string{kindRain: "雨", kindSnow: "雪"},
	places:       [placeCount]string{"街", "田んぼ", "海", "工場", "寺", "駅"},
	thunder:      "雷",
	bolt:         "落雷",
	shootingStar: "流れ星",
	pause:        "停止",
	resume:       "再開",
	quit:         "終了",
	wind:         "風",
	noWind:       "風 なし",
	tight:        true,

	notTerminal: "ターミナルで直接実行してください（パイプやリダイレクトには対応していません）",
	extraArg:    "余分な引数です: %s",
	badLevel:    "-level は %d から %d までです: %d",
	badWind:     "-wind は -%d から %d までです: %d",
	badFPS:      "-fps は 1 から 60 までです: %d",
	badPlace:    "-bg は city / paddy / sea / factory / temple / station のどれかです: %s",
	badColor:    "-color は auto / truecolor / 256 のどれかです: %s",
	badLang:     "-lang は auto / en / ja のどれかです: %s",
}
