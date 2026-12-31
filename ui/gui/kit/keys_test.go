// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests which command each key press stands for.

package kit

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
)

func TestCommandOf(t *testing.T) {
	char := func(r rune, m gg.Modifier) gg.Event {
		return gg.Event{Type: gg.EventChar, CharCode: uint32(r), Modifiers: m}
	}
	key := func(k gg.KeyCode, m gg.Modifier) gg.Event {
		return gg.Event{Type: gg.EventKeyDown, KeyCode: k, Modifiers: m}
	}
	for name, c := range map[string]struct {
		e    gg.Event
		want Command
	}{
		// Shift+7 on a German keyboard
		"slash with shift": {char('/', gg.ModShift), Search},
		"AltGr":            {char('/', gg.ModCtrl|gg.ModAlt), Search},
		"letter with Cmd":  {char('e', gg.ModSuper), NoCommand},
		"capital":          {char('G', gg.ModShift), Last},
		"unknown":          {char('x', 0), NoCommand},
		"save":             {key(gg.KeyS, gg.ModCtrl), Save},
		"save on a Mac":    {key(gg.KeyS, gg.ModSuper), Save},
		"save as":          {key(gg.KeyS, gg.ModSuper|gg.ModShift), NoCommand},
		// its character follows
		"key of a letter": {key(gg.KeyE, 0), NoCommand},
		"delete":          {key(gg.KeyDelete, 0), Delete},
		"key up":          {gg.Event{Type: gg.EventKeyUp, KeyCode: gg.KeyDelete}, NoCommand},
	} {
		if got := CommandOf(&c.e); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}
