// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests reading, fitting and remembering the size of the window.

package gui

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
)

func TestParseFrame(t *testing.T) {
	first := frame{startWidth, startHeight, false}
	for in, want := range map[string]frame{
		"1280x800":            {1280, 800, false},
		" 1280x800 maximized": {1280, 800, true},
		"":                    first,
		"wide":                first,
		"0x0":                 first,
		"-5x300":              first,
		"99999x800":           first,
		"1280":                first,
	} {
		got, ok := parseFrame(in)
		if got != want || ok != (want != first) {
			t.Errorf("%q: %+v %v", in, got, ok)
		}
		if again, _ := parseFrame(got.String()); again != got {
			t.Errorf("%q does not come back: %+v", in, again)
		}
	}
}

func TestAFrameFitsTheScreen(t *testing.T) {
	for _, c := range []struct {
		f             frame
		width, height int
		want          frame
	}{
		{frame{2000, 1200, true}, 1440, 800, frame{1440, 800, true}},
		{frame{1000, 700, false}, 1440, 800, frame{1000, 700, false}},
		{frame{20, 20, false}, 1440, 800, frame{leastWidth, leastHeight, false}},
		{frame{1000, 700, false}, 600, 400, frame{600, 400, false}},
		{frame{2000, 1200, false}, 0, 0, frame{2000, 1200, false}},
	} {
		if got := c.f.within(c.width, c.height); got != c.want {
			t.Errorf("%+v on %dx%d: %+v", c.f, c.width, c.height, got)
		}
	}
}

func TestTheSizeOfTheWindowIsRemembered(t *testing.T) {
	big, small := frame{2000, 1200, false}, frame{1440, 800, false}
	for name, c := range map[string]struct {
		saved, opened frame
		width, height int
		full, waiting bool
		want          frame
		changed       bool
	}{
		"left as it was":                  {small, small, 1440, 800, false, false, small, false},
		"another size":                    {small, small, 1000, 700, false, true, frame{1000, 700, false}, true},
		"smaller only for a small screen": {big, small, 1440, 800, false, true, big, false},
		"filling the screen":              {small, small, 1920, 1080, true, true, frame{1440, 800, true}, true},
	} {
		t.Run(name, func(t *testing.T) {
			w := gg.NewWindow(gg.WindowCfg{State: new(int), Width: c.width, Height: c.height})
			gg.DispatchWindowState(w, c.full, false)
			f := &framing{saved: c.saved, opened: c.opened, normal: c.opened, waiting: c.waiting}
			if got, changed := f.last(w); got != c.want || changed != c.changed {
				t.Errorf("%+v %v", got, changed)
			}
		})
	}
}
