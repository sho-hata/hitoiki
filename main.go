// hitoiki はターミナルにドット絵の雨・雪・星空を映す。
package main

import (
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

const usage = `hitoiki - ターミナルにドット絵の雨・雪・星空を映す

使い方:
  hitoiki [オプション]

オプション:
  -bg PLACE     背景。city（街）/ paddy（山と田んぼ）/ sea（海）/ factory（工場地帯）（既定 city）
  -snow         雨の代わりに雪を降らせる
  -thunder      雷を落とす（-snow と一緒に使うと雪の雷になる）
  -level 0..5   降り方の強さ。0 は雨も雪もやんだ星空（既定 3。雨の 5 では -thunder なしでも時々雷が落ちる）
  -stars        星空にする（-level 0 と同じ。-level より優先）
  -wind -3..3   風。マイナスは左、プラスは右へ流れる（既定 1）
  -fps 1..60    1 秒あたりのコマ数（既定 24）
  -seed N       景色を決める数。同じ数なら同じ景色になる（既定は毎回ランダム）
  -color MODE   auto / truecolor / 256（既定 auto）

操作:
  b             背景を街 → 山と田んぼ → 海 → 工場地帯の順に切り替える
  s             雨と雪を切り替える
  t             雷を付ける / 消す
  enter         その場で雷を落とす。星空では星を流す
  ↑ ↓ (k j)     強く / 弱く。いちばん弱くすると、やんで星空になる
  ← → (h l)     風を左へ / 右へ
  space         一時停止
  q esc Ctrl-C  終了

星空では、効かないキー（s / t / 風）は案内から消える。
`

type options struct {
	weather
	place     placeKind
	fps       int
	seed      uint64
	trueColor bool
}

func main() {
	opts, err := parseOptions(os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(usage)
		return
	}
	if err == nil {
		err = run(opts)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hitoiki:", err)
		os.Exit(1)
	}
}

func parseOptions(args []string, getenv func(string) string) (options, error) {
	var opts options
	var color, place string
	var snow, stars bool
	flags := flag.NewFlagSet("hitoiki", flag.ContinueOnError)
	flags.SetOutput(new(strings.Builder)) // 使い方とエラーは main で出す
	flags.StringVar(&place, "bg", "city", "")
	flags.BoolVar(&snow, "snow", false, "")
	flags.BoolVar(&stars, "stars", false, "")
	flags.BoolVar(&opts.thunder, "thunder", false, "")
	flags.IntVar(&opts.level, "level", 3, "")
	flags.IntVar(&opts.wind, "wind", 1, "")
	flags.IntVar(&opts.fps, "fps", 24, "")
	flags.Uint64Var(&opts.seed, "seed", rand.Uint64(), "")
	flags.StringVar(&color, "color", "auto", "")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	switch {
	case flags.NArg() > 0:
		return opts, fmt.Errorf("余分な引数です: %s", flags.Arg(0))
	case opts.level < minLevel || opts.level > maxLevel:
		return opts, fmt.Errorf("-level は %d から %d までです: %d", minLevel, maxLevel, opts.level)
	case abs(opts.wind) > maxWind:
		return opts, fmt.Errorf("-wind は -%d から %d までです: %d", maxWind, maxWind, opts.wind)
	case opts.fps < 1 || opts.fps > 60:
		return opts, fmt.Errorf("-fps は 1 から 60 までです: %d", opts.fps)
	}
	index := slices.Index([]string{"city", "paddy", "sea", "factory"}, place)
	if index < 0 {
		return opts, fmt.Errorf("-bg は city / paddy / sea / factory のどれかです: %s", place)
	}
	opts.place = placeKind(index)
	if snow {
		opts.kind = kindSnow
	}
	if stars {
		opts.level = minLevel
	}
	switch color {
	case "auto":
		value := getenv("COLORTERM")
		opts.trueColor = value == "truecolor" || value == "24bit" || strings.HasSuffix(getenv("TERM"), "-direct")
	case "truecolor":
		opts.trueColor = true
	case "256":
	default:
		return opts, fmt.Errorf("-color は auto / truecolor / 256 のどれかです: %s", color)
	}
	return opts, nil
}

func run(opts options) error {
	stdin, stdout := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(stdin) || !term.IsTerminal(stdout) {
		return errors.New("ターミナルで直接実行してください（パイプやリダイレクトには対応していません）")
	}
	saved, err := term.MakeRaw(stdin)
	if err != nil {
		return err
	}
	defer term.Restore(stdin, saved)
	defer os.Stdout.WriteString(leaveScreen)
	if _, err := os.Stdout.WriteString(enterScreen); err != nil {
		return err
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	keys := make(chan key)
	go readKeys(os.Stdin, keys)

	frame := time.Second / time.Duration(opts.fps)
	ticker := time.NewTicker(frame)
	defer ticker.Stop()

	screen := &renderer{out: os.Stdout, trueColor: opts.trueColor}
	var view *scene
	paused := false
	last := time.Now()
	for {
		select {
		case <-signals:
			return nil
		case k, ok := <-keys:
			if !ok || k == keyQuit {
				return nil
			}
			switch {
			case k == keyPause:
				paused = !paused
			case k == keyPlace:
				opts.place = (opts.place + 1) % placeCount
			case k == keySummon && view != nil && !paused:
				view.summon()
			}
			opts.weather = opts.press(k)
			if view != nil {
				view.setWeather(opts.weather)
			}
		case now := <-ticker.C:
			cols, rows, err := term.GetSize(stdout)
			if err != nil {
				return err
			}
			if cols < 1 || rows < 1 {
				continue
			}
			resized := cols != screen.cols || rows != screen.rows
			if resized {
				screen.resize(cols, rows)
			}
			if view == nil || resized || view.place != opts.place {
				next := newScene(cols, rows*2, opts.place, opts.weather, opts.seed)
				if view != nil {
					next.inherit(view)
				}
				view = next
			}
			// 出力が詰まったりスリープから戻ったりしても、雨粒が飛ばないようにする
			elapsed := min(now.Sub(last), 100*time.Millisecond)
			last = now
			if !paused {
				view.update(elapsed.Seconds())
			}
			if err := screen.draw(view.draw(), hudText(opts.place, opts.weather, paused, cols)); err != nil {
				return err
			}
		}
	}
}

// press はキーを押した後の天気を返す。星空では何も降らず風も雷もないので、強さの
// ほかは変えられない。
func (w weather) press(k key) weather {
	switch k {
	case keyUp:
		w.level = min(maxLevel, w.level+1)
	case keyDown:
		w.level = max(minLevel, w.level-1)
	}
	if w.starry() {
		return w
	}
	switch k {
	case keyKind:
		w.kind = kindRain + kindSnow - w.kind
	case keyThunder:
		w.thunder = !w.thunder
	case keyLeft:
		w.wind = max(-maxWind, w.wind-1)
	case keyRight:
		w.wind = min(maxWind, w.wind+1)
	}
	return w
}

// hudText は最下行に出す、今の天気とキーの案内。cols に収まらなければ短くする。
func hudText(place placeKind, now weather, paused bool, cols int) string {
	names := map[weatherKind][maxLevel + 1]string{
		kindRain: {"星空", "小雨", "雨", "本降り", "大雨", "嵐"},
		kindSnow: {"星空", "小雪", "雪", "本降り", "大雪", "吹雪"},
	}
	nextKind := map[weatherKind]string{kindRain: "雪", kindSnow: "雨"}[now.kind]
	nextPlace := [placeCount]string{"田んぼ", "海", "工場", "街"}[place]
	wind := "なし"
	if now.wind < 0 {
		wind = strings.Repeat("<", -now.wind)
	} else if now.wind > 0 {
		wind = strings.Repeat(">", now.wind)
	}
	thunder := "雷"
	if now.thunder {
		thunder = "雷 ON"
	}
	pause := "停止"
	if paused {
		pause = "再開"
	}

	status := fmt.Sprintf("%s %d/%d", names[now.kind][now.level], now.level, maxLevel)
	hints := [][2]string{{"↑↓", status}}
	if now.starry() {
		hints = append(hints, [][2]string{{"b", nextPlace}, {"enter", "流れ星"}}...)
	} else {
		status += "  風 " + wind
		hints = append(hints, [][2]string{
			{"←→", "風 " + wind}, {"s", nextKind}, {"t", thunder}, {"b", nextPlace}, {"enter", "落雷"},
		}...)
	}
	hints = append(hints, [2]string{"space", pause}, [2]string{"q", "終了"})
	list := func(gap string) string {
		var parts []string
		for _, hint := range hints {
			parts = append(parts, hint[0]+gap+hint[1])
		}
		return strings.Join(parts, "  ")
	}
	for _, text := range []string{list(" "), list(""), status} {
		if hudColumn+textWidth(text) <= cols {
			return text
		}
	}
	return ""
}
