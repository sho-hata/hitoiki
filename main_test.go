package main

import (
	"bytes"
	"os"
	"sync"
	"syscall"
	"testing"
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
	opts := options{fps: 60, color: "auto", lang: "en", text: &english}
	done := make(chan error, 1)
	go func() {
		done <- loop(opts, out, func() (int, int, error) { return 80, 24, nil },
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
