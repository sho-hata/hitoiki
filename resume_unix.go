//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// notifyResume は一時停止から端末に戻ったとき（SIGCONT）を知らせるチャネルを返す。
func notifyResume() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGCONT)
	return ch, func() { signal.Stop(ch) }
}
