package main

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sho-hata/osc7577"
)

// stalledTerminal serializes writes like os.File and blocks the first frame
// write until release is closed, simulating a terminal that stopped reading.
type stalledTerminal struct {
	mu               sync.Mutex
	buf              bytes.Buffer
	once             sync.Once
	started, release chan struct{}
}

func (s *stalledTerminal) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if bytes.Contains(p, []byte("\x1b[?2026h")) {
		s.once.Do(func() { close(s.started) })
		<-s.release
	}
	return s.buf.Write(p)
}

func (s *stalledTerminal) bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.buf.Bytes()...)
}

// A terminal that reads output slowly must not delay key or resume-signal
// handling (even with OSC 7577 enabled), and the loop must let the write in
// flight finish and flush the clear before returning.
func TestLoopKeepsHandlingKeysWhileOutputStalls(t *testing.T) {
	token := osc7577.NewToken()
	store := newTestStore(token)
	out := &stalledTerminal{started: make(chan struct{}), release: make(chan struct{})}
	resume := newResumer(token, "hitoiki", nil)
	keys := make(chan key)
	resumed := make(chan os.Signal)
	opts := options{lang: "en", text: &english}
	done := make(chan error, 1)
	go func() {
		done <- loop(opts, 1, out, func() (int, int, error) { return 80, 24, nil },
			resume, keys, make(chan os.Signal), resumed, make(chan string))
	}()

	select {
	case <-out.started:
	case <-time.After(2 * time.Second):
		t.Fatal("no frame was written")
	}
	select {
	case resumed <- syscall.SIGTERM:
	case <-time.After(time.Second):
		t.Fatal("resume signal waited for the stalled write")
	}
	for _, k := range []key{keyUp, keyKind, keyQuit} {
		select {
		case keys <- k:
		case <-time.After(time.Second):
			t.Fatalf("key %v waited for the stalled write", k)
		}
	}
	select {
	case <-done:
		t.Fatal("loop returned while a frame was still being written")
	case <-time.After(50 * time.Millisecond):
	}
	close(out.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("loop did not return after the write finished")
	}

	// initial report + resumed report + quit clear must all arrive cleanly.
	if count := applyAllReports(t, store, out.bytes()); count != 3 {
		t.Errorf("OSC 7577 report count = %d, want 3", count)
	}
	if records := store.Records(); len(records) != 0 {
		t.Errorf("records remaining after quit clear: %+v", records)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// Reports queued behind a stalled write must carry the time they are sent. The
// terminal ignores one older than osc7577.DefaultWindow, and would then start
// hitoiki again although the user quit it.
func TestReportsStayFreshWhileOutputStalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		token := osc7577.NewToken()
		store := newTestStore(token)
		started, release := make(chan struct{}), make(chan struct{})
		stalled, reports := false, 0
		out := writerFunc(func(p []byte) (int, error) {
			if !stalled && bytes.Contains(p, []byte("\x1b[?2026h")) {
				stalled = true
				close(started)
				<-release
			}
			for _, payload := range extractOSC7577(p) {
				reports++
				if err := store.Apply(payload); err != nil {
					t.Errorf("report %d: %v", reports, err)
				}
			}
			return len(p), nil
		})
		keys := make(chan key)
		resumed := make(chan os.Signal)
		opts := options{lang: "en", text: &english}
		done := make(chan error, 1)
		go func() {
			done <- loop(opts, 1, out, func() (int, int, error) { return 80, 24, nil },
				newResumer(token, "hitoiki", nil), keys, make(chan os.Signal), resumed, make(chan string))
		}()

		<-started
		if len(store.Records()) != 1 {
			t.Error("no record before the stall")
		}
		resumed <- syscall.SIGTERM // dummy value; SIGCONT does not exist on Windows
		keys <- keyQuit
		time.Sleep(osc7577.DefaultWindow + 2*time.Second)
		close(release)
		if err := <-done; err != nil {
			t.Error(err)
		}

		if reports != 3 { // start, SIGCONT, quit
			t.Errorf("report count = %d, want 3", reports)
		}
		if records := store.Records(); len(records) != 0 {
			t.Errorf("records remaining after quit: %+v", records)
		}
	})
}

// Quitting must not hide that the write in flight failed.
func TestLoopReturnsWriteErrorAfterQuit(t *testing.T) {
	failed := errors.New("write failed")
	started, release := make(chan struct{}), make(chan struct{})
	out := writerFunc(func([]byte) (int, error) {
		close(started)
		<-release
		return 0, failed
	})
	keys := make(chan key)
	opts := options{lang: "en", text: &english}
	done := make(chan error, 1)
	go func() {
		done <- loop(opts, 1, out, func() (int, int, error) { return 80, 24, nil },
			nil, keys, make(chan os.Signal), make(chan os.Signal), make(chan string))
	}()

	<-started
	keys <- keyQuit
	close(release)
	if err := <-done; !errors.Is(err, failed) {
		t.Errorf("loop returned %v, want %v", err, failed)
	}
}

// While the terminal is stalled the animation must go on without queueing
// frames. Once it reads again, one frame must bring the screen up to date.
func TestScreenCatchesUpAfterOutputStalls(t *testing.T) {
	const (
		cols, rows = 80, 24
		tick       = time.Second / fps
		seed       = 7
	)
	synctest.Test(t, func(t *testing.T) {
		newTerminal := func() *fakeTerminal {
			return &fakeTerminal{t: t, cols: cols, cells: make([]cell, cols*rows)}
		}
		var mu sync.Mutex // guards terminal and writes
		terminal, writes := newTerminal(), 0
		stall := make(chan struct{})
		out := writerFunc(func(p []byte) (int, error) {
			<-stall
			mu.Lock()
			defer mu.Unlock()
			writes++
			return terminal.Write(p)
		})
		keys := make(chan key)
		opts := options{trueColor: true, text: &english}
		done := make(chan error, 1)
		go func() {
			done <- loop(opts, seed, out, func() (int, int, error) { return cols, rows, nil },
				nil, keys, make(chan os.Signal), make(chan os.Signal), make(chan string))
		}()

		// want goes through the same ticks and keys as the scene inside loop.
		sky := initialWeather
		want := newScene(cols, rows*2, placeCity, sky, seed)
		advance := func(ticks int) {
			for range ticks {
				want.update(tick.Seconds())
			}
			time.Sleep(time.Duration(ticks) * tick)
			synctest.Wait()
		}
		check := func(when string, wantWrites int) {
			t.Helper()
			mu.Lock()
			defer mu.Unlock()
			if writes != wantWrites {
				t.Errorf("%s: %d writes, want %d", when, writes, wantWrites)
			}
			// A new renderer draws every cell, so it does not depend on earlier frames.
			full, screen := &renderer{trueColor: true}, newTerminal()
			full.resize(cols, rows)
			screen.Write(full.frame(nil, want.draw(), "", english.hudText(placeCity, sky, false, cols)))
			if !slices.Equal(terminal.cells, screen.cells) {
				t.Errorf("%s: the screen does not show the current scene", when)
			}
		}

		time.Sleep(tick / 2) // stay between ticks
		advance(100)
		keys <- keyUp
		sky = sky.press(keyUp)
		want.setWeather(sky)
		advance(100)

		close(stall)
		synctest.Wait()
		check("after the stall", 2)
		advance(1)
		check("one tick later", 3)

		keys <- keyQuit
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
}

func TestSceneKeysStepBothWays(t *testing.T) {
	const cols, rows = 80, 24
	synctest.Test(t, func(t *testing.T) {
		terminal := &fakeTerminal{t: t, cols: cols, cells: make([]cell, cols*rows)}
		keys := make(chan key)
		opts := options{trueColor: true, text: &english}
		done := make(chan error, 1)
		go func() {
			done <- loop(opts, 1, terminal, func() (int, int, error) { return cols, rows, nil },
				nil, keys, make(chan os.Signal), make(chan os.Signal), make(chan string))
		}()

		// The hint names the scene that b would show next.
		check := func(when, next string) {
			t.Helper()
			time.Sleep(2 * time.Second / fps)
			synctest.Wait()
			var hud strings.Builder
			for _, c := range terminal.cells[cols*(rows-1):] {
				if c.char > 0 {
					hud.WriteRune(c.char)
				} else {
					hud.WriteByte(' ')
				}
			}
			if !strings.Contains(hud.String(), "  b "+next+"  ") {
				t.Errorf("%s: HUD = %q, want b to lead to %s", when, hud.String(), next)
			}
		}

		check("start in the city", "paddy")
		for _, next := range []string{"city", "station", "temple", "factory", "sea", "paddy"} {
			keys <- keyPlaceBack
			check("Shift-B", next)
		}
		keys <- keyPlaceBack
		keys <- keyPlace
		check("Shift-B then b", "paddy")

		keys <- keyQuit
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
}
