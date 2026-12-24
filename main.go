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

type options struct {
	weather
	place     placeKind
	fps       int
	seed      uint64
	trueColor bool
	update    bool
	text      *messages
}

func main() {
	opts, err := parseOptions(os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(opts.text.usage)
		return
	}
	switch {
	case err != nil:
	case opts.update:
		err = update()
	default:
		err = run(opts)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hitoiki:", err)
		os.Exit(1)
	}
}

func update() error {
	u, err := newUpdater()
	if err != nil {
		return err
	}
	return u.update()
}

func parseOptions(args []string, getenv func(string) string) (options, error) {
	var opts options
	var color, place, lang string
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
	flags.StringVar(&lang, "lang", "auto", "")
	flags.BoolVar(&opts.update, "update", false, "")
	err := flags.Parse(args)
	// 使い方とエラーも同じ言語で出せるよう、先に決めておく
	text, known := languageOf(lang, getenv)
	opts.text = text
	if err != nil {
		return opts, err
	}
	switch {
	case !known:
		return opts, fmt.Errorf(text.badLang, lang)
	case flags.NArg() > 0:
		return opts, fmt.Errorf(text.extraArg, flags.Arg(0))
	case opts.level < minLevel || opts.level > maxLevel:
		return opts, fmt.Errorf(text.badLevel, minLevel, maxLevel, opts.level)
	case abs(opts.wind) > maxWind:
		return opts, fmt.Errorf(text.badWind, maxWind, maxWind, opts.wind)
	case opts.fps < 1 || opts.fps > 60:
		return opts, fmt.Errorf(text.badFPS, opts.fps)
	}
	index := slices.Index([]string{"city", "paddy", "sea", "factory", "temple", "station"}, place)
	if index < 0 {
		return opts, fmt.Errorf(text.badPlace, place)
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
		return opts, fmt.Errorf(text.badColor, color)
	}
	return opts, nil
}

func run(opts options) error {
	stdin, stdout := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(stdin) || !term.IsTerminal(stdout) {
		return errors.New(opts.text.notTerminal)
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
	newerFound := watchForUpdate(os.Getenv)

	frame := time.Second / time.Duration(opts.fps)
	ticker := time.NewTicker(frame)
	defer ticker.Stop()

	screen := &renderer{out: os.Stdout, trueColor: opts.trueColor}
	var view *scene
	paused, newer := false, ""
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
		case newer = <-newerFound:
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
			hud := opts.text.hudText(opts.place, opts.weather, paused, cols)
			if err := screen.draw(view.draw(), updateText(newer, cols), hud); err != nil {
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
