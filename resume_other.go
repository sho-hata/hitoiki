//go:build !unix

package main

import "os"

func notifyResume() (<-chan os.Signal, func()) {
	return nil, func() {}
}
