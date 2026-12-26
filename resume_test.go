package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/sho-hata/osc7577"
)

// extractOSC7577 extracts every OSC 7577 payload (after "7577;") from stream.
func extractOSC7577(stream []byte) [][]byte {
	const (
		prefix = "\x1b]7577;"
		suffix = "\x1b\\"
	)
	var payloads [][]byte
	for rest := stream; len(rest) > 0; {
		start := bytes.Index(rest, []byte(prefix))
		if start < 0 {
			break
		}
		rest = rest[start+len(prefix):]
		end := bytes.Index(rest, []byte(suffix))
		if end < 0 {
			break
		}
		payloads = append(payloads, append([]byte(nil), rest[:end]...))
		rest = rest[end+len(suffix):]
	}
	return payloads
}

func newTestStore(token osc7577.Token) *osc7577.Store {
	return &osc7577.Store{
		Parser: osc7577.Parser{Token: token},
		// Skip OS process lookup in unit tests to focus on protocol behavior.
		Lookup: func(int) (osc7577.Process, error) { return osc7577.Process{}, errors.ErrUnsupported },
	}
}

func TestResumeCommandRoundTrip(t *testing.T) {
	token := osc7577.NewToken()
	noEnv := func(string) string { return "" }

	for place := range placeCount {
		for _, kind := range []weatherKind{kindRain, kindSnow} {
			for level := minLevel; level <= maxLevel; level++ {
				for _, wind := range []int{-maxWind, 0, maxWind} {
					for _, thunder := range []bool{false, true} {
						for _, extra := range []struct {
							fps   int
							color string
							lang  string
						}{
							{defaultFPS, "auto", "auto"},
							{60, "256", "ja"},
							{12, "truecolor", "en"},
						} {
							want := options{
								weather: weather{kind: kind, level: level, wind: wind, thunder: thunder},
								place:   place,
								fps:     extra.fps,
								seed:    9876543210,
								color:   extra.color,
								lang:    extra.lang,
							}
							cmd := resumeCommand("hitoiki", want)
							if err := cmd.Validate(); err != nil {
								t.Fatalf("invalid command %+v: %v", cmd, err)
							}
							if cmd.Dir != "" {
								t.Fatalf("Dir should be empty: %q", cmd.Dir)
							}
							if len(cmd.Argv) > osc7577.MinArgs {
								t.Fatalf("too many args: %d", len(cmd.Argv))
							}
							seq, err := osc7577.Encode(osc7577.Report{PID: 1, Time: time.Now(), Command: &cmd}, token)
							if err != nil {
								t.Fatalf("Encode failed: %v", err)
							}
							if len(seq) > osc7577.MinSequence {
								t.Fatalf("sequence too long: %d bytes", len(seq))
							}

							got, err := parseOptions(cmd.Argv[1:], noEnv)
							if err != nil {
								t.Fatalf("parseOptions(%q) failed: %v", cmd.Argv[1:], err)
							}
							if got.place != want.place || got.weather != want.weather ||
								got.fps != want.fps || got.seed != want.seed ||
								got.color != want.color || got.lang != want.lang {
								t.Fatalf("round-trip mismatch:\n got  = %+v\n want = %+v\n argv = %q", got, want, cmd.Argv)
							}
						}
					}
				}
			}
		}
	}
}

func TestResumeProgram(t *testing.T) {
	absExec := filepath.Join(t.TempDir(), "hitoiki")
	okExec := func() (string, error) { return absExec, nil }
	failExec := func() (string, error) { return "", errors.New("no executable") }

	if got := resumeProgram("hitoiki", okExec); got != "hitoiki" {
		t.Errorf("bare name: got %q, want %q", got, "hitoiki")
	}
	if got := resumeProgram(absExec, failExec); got != absExec {
		t.Errorf("abs path: got %q, want %q", got, absExec)
	}
	for _, arg0 := range []string{"./hitoiki", "../hitoiki", "", ".", "..", "-hitoiki", "bad\nname"} {
		if got := resumeProgram(arg0, okExec); got != absExec {
			t.Errorf("arg0=%q: got %q, want %q", arg0, got, absExec)
		}
	}
	if got := resumeProgram("./hitoiki", failExec); !filepath.IsAbs(got) {
		t.Errorf("fallback when executable fails should be absolute: %q", got)
	}
	if got := resumeProgram("", failExec); got != "" {
		t.Errorf("unresolvable program should be empty: %q", got)
	}
	if r := newResumer(new(bytes.Buffer), osc7577.NewToken(), "", failExec); r != nil {
		t.Errorf("newResumer should return nil when program cannot be resolved")
	}
}

func TestNilResumerIsNoop(t *testing.T) {
	var r *resumer
	r.report(options{place: placeCity})
	r.clear()
}

// syncBuffer synchronizes writes from loop with reads from the test.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

func applyAllReports(t *testing.T, store *osc7577.Store, out []byte) int {
	t.Helper()
	payloads := extractOSC7577(out)
	for _, p := range payloads {
		if err := store.Apply(p); err != nil {
			t.Fatalf("Store.Apply(%q) failed: %v", p, err)
		}
	}
	return len(payloads)
}

func TestLoopReportsStateChangesAndSignals(t *testing.T) {
	for _, c := range []struct {
		name      string
		finish    func(keys chan key, signals chan os.Signal)
		wantClear bool
	}{
		{
			name:      "quit key clears record",
			finish:    func(keys chan key, _ chan os.Signal) { keys <- keyQuit },
			wantClear: true,
		},
		{
			name:      "SIGINT clears record",
			finish:    func(_ chan key, signals chan os.Signal) { signals <- os.Interrupt },
			wantClear: true,
		},
		{
			name:      "SIGTERM keeps record",
			finish:    func(_ chan key, signals chan os.Signal) { signals <- syscall.SIGTERM },
			wantClear: false,
		},
		{
			name:      "SIGHUP keeps record",
			finish:    func(_ chan key, signals chan os.Signal) { signals <- syscall.SIGHUP },
			wantClear: false,
		},
		{
			name:      "closed input keeps record",
			finish:    func(keys chan key, _ chan os.Signal) { close(keys) },
			wantClear: false,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			token := osc7577.NewToken()
			store := newTestStore(token)
			var out syncBuffer
			resume := newResumer(&out, token, "hitoiki", nil)

			initial := options{
				weather: weather{kind: kindRain, level: 3, wind: 1},
				place:   placeCity,
				fps:     defaultFPS,
				seed:    4242,
				color:   "auto",
				lang:    "ja",
				text:    &japanese,
			}
			keys := make(chan key)
			signals := make(chan os.Signal)
			resumed := make(chan os.Signal)
			newerFound := make(chan string)

			done := make(chan error, 1)
			go func() {
				done <- loop(
					initial,
					&out,
					func() (int, int, error) { return 80, 24, nil },
					resume,
					keys,
					signals,
					resumed,
					newerFound,
				)
			}()

			// Move scene to temple (city -> paddy -> sea -> factory -> temple) and
			// switch to snow, level 5, wind -1, thunder ON.
			for _, k := range []key{
				keyPlace, keyPlace, keyPlace, keyPlace, // temple
				keyKind,             // snow
				keyUp, keyUp, keyUp, // level 5 (3rd press is a no-op)
				keyLeft, keyLeft, // wind -1
				keyThunder, // thunder ON
				keyPause,   // pause does not re-report
				keySummon,  // summon does not re-report
			} {
				keys <- k
			}
			// Verify that regaining the terminal (SIGCONT) triggers a re-report.
			resumed <- syscall.SIGTERM // dummy signal value for the test
			// Synchronize so the previous event finishes before exiting.
			keys <- keyPause
			c.finish(keys, signals)

			if err := <-done; err != nil {
				t.Fatalf("loop failed: %v", err)
			}

			count := applyAllReports(t, store, out.Bytes())
			// initial(1) + place(4) + kind(1) + up(2) + left(2) + thunder(1) + resumed(1) = 12,
			// plus 1 when cleared. Unchanged up / pause / summon do not report.
			wantReports := 12
			if c.wantClear {
				wantReports++
			}
			if count != wantReports {
				t.Errorf("report count = %d, want %d", count, wantReports)
			}

			records := store.Records()
			if c.wantClear {
				if len(records) != 0 {
					t.Fatalf("records remaining after clear: %+v", records)
				}
				return
			}
			if len(records) != 1 {
				t.Fatalf("record count = %d, want 1", len(records))
			}
			restored, err := parseOptions(records[0].Argv[1:], func(string) string { return "" })
			if err != nil {
				t.Fatalf("parseOptions(%q) failed: %v", records[0].Argv, err)
			}
			wantWeather := weather{kind: kindSnow, level: 5, wind: -1, thunder: true}
			if restored.place != placeTemple || restored.weather != wantWeather || restored.seed != 4242 || restored.lang != "ja" {
				t.Errorf("restored = %+v, want temple / %+v / seed=4242 / lang=ja", restored, wantWeather)
			}
		})
	}
}
