// hitoiki displays pixel-art rain, snow, and starry nights in the terminal.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/sho-hata/osc7577"
	"golang.org/x/term"
)

const defaultFPS = 24

// initialWeather is the sky every run starts with; keys change it from there.
var initialWeather = weather{kind: kindRain, level: 3, wind: 1}

type options struct {
	fps       int
	color     string
	lang      string
	trueColor bool
	update    bool
	version   bool
	text      *messages
}

func main() {
	token, hasToken := osc7577.TakeToken()
	opts, err := parseOptions(os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(opts.text.usage)
		return
	}
	switch {
	case err != nil:
	case opts.version:
		fmt.Println(currentVersion())
	case opts.update:
		err = update()
	default:
		var resume *resumer
		if hasToken {
			resume = newResumer(token, os.Args[0], os.Executable)
		}
		err = run(opts, resume)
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
	flags := flag.NewFlagSet("hitoiki", flag.ContinueOnError)
	flags.SetOutput(new(strings.Builder)) // usage and errors are printed in main
	flags.IntVar(&opts.fps, "fps", defaultFPS, "")
	flags.StringVar(&opts.color, "color", "auto", "")
	flags.StringVar(&opts.lang, "lang", "auto", "")
	flags.BoolVar(&opts.update, "update", false, "")
	flags.BoolVar(&opts.version, "v", false, "")
	err := flags.Parse(args)
	// Resolve the language first so usage and parse errors use the same language.
	text, known := languageOf(opts.lang, getenv)
	opts.text = text
	if err != nil {
		return opts, err
	}
	switch {
	case !known:
		return opts, fmt.Errorf(text.badLang, opts.lang)
	case flags.NArg() > 0:
		return opts, fmt.Errorf(text.extraArg, flags.Arg(0))
	case opts.fps < 1 || opts.fps > 60:
		return opts, fmt.Errorf(text.badFPS, opts.fps)
	}
	switch opts.color {
	case "auto":
		value := getenv("COLORTERM")
		opts.trueColor = value == "truecolor" || value == "24bit" || strings.HasSuffix(getenv("TERM"), "-direct")
	case "truecolor":
		opts.trueColor = true
	case "256":
	default:
		return opts, fmt.Errorf(text.badColor, opts.color)
	}
	return opts, nil
}

func run(opts options, resume *resumer) error {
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
	defer signal.Stop(signals)
	resumed, stopResume := notifyResume()
	defer stopResume()
	keys := make(chan key)
	go readKeys(os.Stdin, keys)
	newerFound := watchForUpdate(os.Getenv)

	return loop(opts, rand.Uint64(), os.Stdout, func() (int, int, error) {
		return term.GetSize(stdout)
	}, resume, keys, signals, resumed, newerFound)
}

func loop(
	opts options,
	seed uint64,
	out io.Writer,
	size func() (int, int, error),
	resume *resumer,
	keys <-chan key,
	signals <-chan os.Signal,
	resumed <-chan os.Signal,
	newerFound <-chan string,
) (err error) {
	frame := time.Second / time.Duration(opts.fps)
	ticker := time.NewTicker(frame)
	defer ticker.Stop()

	// All terminal output goes through one goroutine, at most one write at a time.
	// A terminal that reads slowly (large window, SSH, slow emulator) then lowers
	// the frame rate instead of slowing the animation clock or delaying key and
	// signal handling.
	type written struct {
		buf []byte
		err error
	}
	writes := make(chan written, 1)
	writing := false
	var buf []byte
	var pending []resumeAction
	defer func() {
		if writing {
			w := <-writes // let the last write finish before the caller restores the screen
			if w.err != nil {
				if err == nil {
					err = w.err
				}
				return
			}
		}
		if b := resume.appendAll(nil, pending, opts); len(b) > 0 {
			_, _ = out.Write(b)
		}
	}()

	screen := &renderer{trueColor: opts.trueColor}
	var view *scene
	place, sky := placeCity, initialWeather
	paused, newer := false, ""
	hud, notice := "", ""
	hudDirty, frameDirty := true, true
	last := time.Now()
	flush := func() {
		if writing {
			return
		}
		buf = resume.appendAll(buf[:0], pending, opts)
		pending = pending[:0]
		if frameDirty && view != nil {
			if hudDirty {
				notice = updateText(newer, screen.cols)
				hud = opts.text.hudText(place, sky, paused, screen.cols)
				hudDirty = false
			}
			frameDirty = false
			buf = screen.frame(buf, view.draw(), notice, hud)
		}
		if len(buf) == 0 {
			return
		}
		writing = true
		go func(b []byte) {
			_, err := out.Write(b)
			writes <- written{b, err}
		}(buf)
		buf = nil
	}

	pending = append(pending, resumeReport)
	flush()
	for {
		select {
		case sig := <-signals:
			if sig == os.Interrupt {
				pending = append(pending, resumeClear)
			}
			return nil
		case <-resumed:
			pending = append(pending, resumeReport)
			flush()
		case k, ok := <-keys:
			if !ok {
				return nil
			}
			if k == keyQuit {
				pending = append(pending, resumeClear)
				return nil
			}
			switch {
			case k == keyPause:
				paused = !paused
			case k == keyPlace:
				place = (place + 1) % placeCount
			case k == keySummon && view != nil && !paused:
				view.summon()
			}
			sky = sky.press(k)
			if view != nil {
				view.setWeather(sky)
			}
			hudDirty, frameDirty = true, true
		case newer = <-newerFound:
			hudDirty, frameDirty = true, true
		case w := <-writes:
			writing, buf = false, w.buf
			if w.err != nil {
				pending = nil
				return w.err
			}
			flush() // send queued reports or catch up if ticks passed while the terminal was busy
		case <-ticker.C:
			cols, rows, err := size()
			if err != nil {
				return err
			}
			if cols < 1 || rows < 1 {
				continue
			}
			resized := cols != screen.cols || rows != screen.rows
			if resized {
				screen.resize(cols, rows)
				hudDirty, frameDirty = true, true
			}
			if view == nil || resized || view.place != place {
				next := newScene(cols, rows*2, place, sky, seed)
				if view != nil {
					next.inherit(view)
				}
				view = next
				frameDirty = true
			}
			// Measure dt from the clock, not the tick's timestamp, which is stale when
			// the tick waited. Cap it so waking from sleep does not make drops jump.
			now := time.Now()
			elapsed := min(now.Sub(last), 100*time.Millisecond)
			last = now
			if !paused {
				view.update(elapsed.Seconds())
				frameDirty = true
			}
			flush()
		}
	}
}

// press returns the updated weather after a key press. Under a starry sky
// there is no precipitation, wind, or lightning, so only the level can change.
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
