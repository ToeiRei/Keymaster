// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package qr

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTextHalfBlocks(t *testing.T) {
	// 2x3 grid:  X .
	//            X X
	//            . X
	grid := [][]bool{{true, false}, {true, true}, {false, true}}
	c := Code{3, func(x, y int) bool { return x < 2 && grid[y][x] }}
	got := c.Text(0, false)
	want := []string{"█▄ ", " ▀ "}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if w, h := c.Cells(1); w != 5 || h != 3 {
		t.Fatalf("cells with quiet zone: %dx%d", w, h)
	}
	quiet := c.Text(1, false)
	if quiet[0] != " ▄   " || strings.TrimSpace(quiet[2]) != "" {
		t.Fatalf("quiet zone: %q", quiet)
	}
	light := c.Text(1, true)
	if light[0] != "█▀███" || light[2] != "█████" {
		t.Fatalf("light modules: %q", light)
	}
}

func TestEncodeURL(t *testing.T) {
	url := "https://github.com/ToeiRei/Keymaster/issues/new?template=bug_report.md"
	a, err := Encode(url)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Encode(url)
	if a.Size() < 21 || (a.Size()-17)%4 != 0 {
		t.Fatalf("not a QR size: %d", a.Size())
	}
	if !slices.Equal(a.Text(2, false), b.Text(2, false)) {
		t.Fatalf("encoding is not deterministic")
	}
	// finder pattern: dark corner, light separator
	if !a.Black(0, 0) || !a.Black(6, 6) || a.Black(7, 7) {
		t.Fatalf("finder pattern missing")
	}
	w, h := a.Cells(2)
	lines := a.Text(2, true)
	if len(lines) != h || utf8.RuneCountInString(lines[0]) != w {
		t.Fatalf("text %dx%d, cells %dx%d", utf8.RuneCountInString(lines[0]), len(lines), w, h)
	}
}
