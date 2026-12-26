package main

// sprite is pixel art with one character per pixel; '.' is transparent.
type sprite []string

var spritePalette = map[byte]rgb{
	// vending machine
	'W': hex(0xa3b1cb),
	'w': hex(0x7787ab),
	'g': hex(0x4c597d),
	'k': hex(0x1a2140),
	'1': hex(0xa85c5a),
	'2': hex(0x5585a6),
	'3': hex(0xa8905a),
	'4': hex(0x5f9172),
	// moon
	'm': hex(0xcdc6ac),
	'n': hex(0x86847f),
	// farmhouse
	't': hex(0x232b48),
	'T': hex(0x39436a),
	'p': hex(0x171d33),
	'L': hex(0x947b55),
	'd': hex(0x0d1122),
	// boat
	'a': hex(0x39446c),
	'A': hex(0x5a668f),
	'b': hex(0x222a49),
	'c': hex(0x68739a),
	// stone lantern
	'h': hex(0x3f496c),
	'H': hex(0x283150),
	'i': hex(0xc79d63),
}

var vendingMachine = sprite{
	"ggggggggg",
	"gWWWWWWWg",
	"gW1W2W3Wg",
	"gWWWWWWWg",
	"gW4W1W2Wg",
	"gWWWWWWWg",
	"gwwwwwwwg",
	"gw3wwwkwg",
	"gwwwwwkwg",
	"gwwwwwwwg",
	"gwkkkkkwg",
	"gwwwwwwwg",
	"kgkkkkkgk",
}

func (s sprite) each(paint func(x, y int, c rgb)) {
	for y, line := range s {
		for x := range len(line) {
			if line[x] != '.' {
				paint(x, y, spritePalette[line[x]])
			}
		}
	}
}
