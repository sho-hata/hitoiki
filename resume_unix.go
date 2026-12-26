//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// notifyResume returns a channel that receives SIGCONT when the process
// regains the terminal after being suspended.
func notifyResume() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGCONT)
	return ch, func() { signal.Stop(ch) }
}
