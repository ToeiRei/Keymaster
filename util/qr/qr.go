// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package qr encodes text as a QR code and renders it as terminal text with
// half blocks, two modules per character cell.
package qr

import (
	"strings"

	rscqr "rsc.io/qr"
)

// Code is a square grid of modules.
type Code struct {
	size  int
	black func(x, y int) bool
}

// Encode encodes text with low error correction, which keeps long URLs small.
func Encode(text string) (Code, error) {
	c, err := rscqr.Encode(text, rscqr.L)
	if err != nil {
		return Code{}, err
	}
	return Code{c.Size, c.Black}, nil
}

// Size is the number of modules on a side, without quiet zone.
func (c Code) Size() int { return c.size }

// Black reports whether the module at x, y is dark; outside it is light.
func (c Code) Black(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.size && y < c.size && c.black(x, y)
}

// Cells is the size in character cells with a quiet zone of quiet modules.
func (c Code) Cells(quiet int) (w, h int) {
	n := c.size + 2*quiet
	return n, (n + 1) / 2
}

// Text renders the code with a quiet zone. Blocks are the dark modules; with
// light they are the light ones instead, for drawing in a light color on a
// dark terminal. Either way the code must end up dark on light to scan.
func (c Code) Text(quiet int, light bool) []string {
	w, h := c.Cells(quiet)
	lines := make([]string, h)
	var b strings.Builder
	for row := range h {
		b.Reset()
		for col := range w {
			x, y := col-quiet, 2*row-quiet
			switch top, bottom := c.Black(x, y) != light, c.Black(x, y+1) != light; {
			case top && bottom:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bottom:
				b.WriteRune('▄')
			default:
				b.WriteByte(' ')
			}
		}
		lines[row] = b.String()
	}
	return lines
}
