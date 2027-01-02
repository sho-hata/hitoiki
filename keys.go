package main

import "io"

type key int

const (
	keyNone key = iota
	keyQuit
	keyPause
	keyKind
	keyPlace
	keyPlaceBack
	keyThunder
	keySummon
	keyUp
	keyDown
	keyLeft
	keyRight
)

// readKeys reads input, sends parsed keys to keys, and closes keys when input ends.
func readKeys(in io.Reader, keys chan<- key) {
	defer close(keys)
	buf := make([]byte, 64)
	for {
		n, err := in.Read(buf)
		for _, k := range parseKeys(buf[:n]) {
			keys <- k
		}
		if err != nil {
			return
		}
	}
}

func parseKeys(input []byte) []key {
	var keys []key
	for len(input) > 0 {
		k, size := parseKey(input)
		if k != keyNone {
			keys = append(keys, k)
		}
		input = input[size:]
	}
	return keys
}

func parseKey(input []byte) (key, int) {
	if input[0] == 0x1b {
		if len(input) == 1 {
			return keyQuit, 1 // bare Esc
		}
		if input[1] != '[' && input[1] != 'O' {
			return keyNone, 2 // Alt + key
		}
		// Skip to the final byte; modified arrow keys (e.g. \x1b[1;2A) are treated as plain arrows.
		for i := 2; i < len(input); i++ {
			if input[i] >= 0x40 && input[i] <= 0x7e {
				switch input[i] {
				case 'A':
					return keyUp, i + 1
				case 'B':
					return keyDown, i + 1
				case 'C':
					return keyRight, i + 1
				case 'D':
					return keyLeft, i + 1
				}
				return keyNone, i + 1
			}
		}
		return keyNone, len(input)
	}
	switch input[0] {
	case 'q', 'Q', 0x03:
		return keyQuit, 1
	case ' ':
		return keyPause, 1
	case 's':
		return keyKind, 1
	case 'b':
		return keyPlace, 1
	case 'B':
		return keyPlaceBack, 1
	case 't':
		return keyThunder, 1
	case '\r', '\n':
		return keySummon, 1
	case 'k', '+':
		return keyUp, 1
	case 'j', '-':
		return keyDown, 1
	case 'h':
		return keyLeft, 1
	case 'l':
		return keyRight, 1
	}
	return keyNone, 1
}
