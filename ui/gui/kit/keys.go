// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"runtime"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Command is what a shortcut asks a page to do. The keys are those of the
// terminal interface.
type Command int

// The commands.
const (
	// NoCommand is no shortcut.
	NoCommand Command = iota
	Down
	Up
	PageDown
	PageUp
	HalfDown
	HalfUp
	First
	Last
	SelectAll
	New
	Edit
	Duplicate
	Delete
	Reload
	Search
	// Options is how a list looks, Menu what one can do with a record.
	Options
	Menu
	SortNext
	SortNextDown
	// Default makes a record the default one.
	Default
	Help
	Quit
	// Save presses the button with [Saves].
	Save
	// Restart starts the program again.
	Restart
	// Back and Forward go through the pages one has seen.
	Back
	Forward
	// Sidebar opens and closes the navigation.
	Sidebar
)

// Commander is a page with shortcuts. Command does c and reports whether the
// page knows it; it runs only while nothing covers the page and nobody types.
type Commander interface {
	Command(w *gg.Window, c Command) bool
}

// typed are the commands by the character typed, whatever key it is on.
var typed = map[rune]Command{
	'j': Down, 'k': Up, 'f': PageDown, 'b': PageUp, 'g': First, 'G': Last,
	'a': New, 'e': Edit, 'd': Duplicate, 'r': Reload, '/': Search, 'o': Options, 'm': Menu,
	's': SortNext, 'S': SortNextDown, '*': Default, '?': Help, 'q': Quit,
}

// pressed are the commands of keys that type nothing.
var pressed = map[gg.KeyCode]Command{
	gg.KeyDown: Down, gg.KeyUp: Up, gg.KeyPageDown: PageDown, gg.KeyPageUp: PageUp, gg.KeyHome: First, gg.KeyEnd: Last,
	gg.KeyDelete: Delete, gg.KeyBackspace: Delete,
}

// chords are the commands of keys with Ctrl or Cmd.
var chords = map[gg.KeyCode]Command{gg.KeyS: Save, gg.KeyN: New, gg.KeyA: SelectAll, gg.KeyD: HalfDown, gg.KeyU: HalfUp, gg.KeyR: Restart, gg.KeyB: Sidebar}

// ways are the commands of the keys that browsers have for them on this
// system: with Cmd on a Mac, with Alt elsewhere.
var ways = map[gg.KeyCode]Command{gg.KeyLeft: Back, gg.KeyRight: Forward}

func wayKey() gg.Modifier {
	if runtime.GOOS == "darwin" {
		return gg.ModSuper
	}
	return gg.ModAlt
}

// CommandOf is the command of the event e, which no control has used.
// [NoCommand] is returned for all others.
func CommandOf(e *gg.Event) Command {
	const chord = gg.ModCtrl | gg.ModSuper
	switch e.Type {
	case gg.EventChar:
		// AltGr, which some layouts need for a character, is Ctrl and Alt
		if m := e.Modifiers & (chord | gg.ModAlt); m&chord != 0 && m != gg.ModCtrl|gg.ModAlt {
			return NoCommand
		}
		return typed[rune(e.CharCode)]
	case gg.EventKeyDown:
		m := e.Modifiers & (chord | gg.ModAlt | gg.ModShift)
		if c, ok := ways[e.KeyCode]; ok && m == wayKey() {
			return c
		}
		switch m {
		case gg.ModNone:
			return pressed[e.KeyCode]
		case gg.ModCtrl, gg.ModSuper:
			return chords[e.KeyCode]
		}
	}
	return NoCommand
}

// ShortcutOf is the key of c as menus and tooltips write it.
func ShortcutOf(c Command) string {
	switch c {
	case Back, Forward:
		key := map[Command]string{Back: "←", Forward: "→"}[c]
		if runtime.GOOS == "darwin" {
			return "⌘" + key
		}
		return "Alt+" + key
	case Save, Restart, Sidebar:
		key := map[Command]string{Save: "S", Restart: "R", Sidebar: "B"}[c]
		if runtime.GOOS == "darwin" {
			return "⌘" + key
		}
		return i18n.T("gui.key_ctrl") + "+" + key
	case Delete:
		return i18n.T("gui.key_delete")
	case SortNextDown, Last:
		return i18n.T("help.key_shift") + "+" + map[Command]string{SortNextDown: "S", Last: "G"}[c]
	}
	for r, x := range typed {
		if x == c {
			if r >= 'a' && r <= 'z' {
				r -= 'a' - 'A'
			}
			return string(r)
		}
	}
	return ""
}

// WithShortcut is label, a tooltip, with the key of c.
func WithShortcut(label string, c Command) string { return label + "  ·  " + ShortcutOf(c) }

// Shortcut names the key of c in the tooltip of a [SymbolButton].
func Shortcut(c Command) ButtonOption {
	return func(b *stage.Button) { b.Tip = WithShortcut(b.Label, c) }
}

// Saves makes [Save] press the button, and names the key in its tooltip.
func Saves() ButtonOption {
	return func(b *stage.Button) { b.Saves, b.Tip = true, ShortcutOf(Save) }
}
