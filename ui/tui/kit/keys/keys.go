// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package keys holds the shared key bindings of the TUI. Help texts are
// resolved via i18n at call time, so bindings built per render follow the
// current language.
package keys

import (
	"charm.land/bubbles/v2/key"
	"github.com/toeirei/keymaster/v2/i18n"
)

func bind(help, text string, keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(help, i18n.T(text)))
}

func Quit() key.Binding  { return bind("q", "keys.quit", "q") }
func Exit() key.Binding  { return bind("esc", "keys.exit", "esc") }
func Close() key.Binding { return bind("esc", "keys.close", "esc") }
func Help() key.Binding  { return bind("?", "keys.help", "?") }

func Next() key.Binding      { return bind("tab", "keys.next", "tab") }
func NextEnter() key.Binding { return bind("enter", "keys.next", "enter") }
func Prev() key.Binding      { return bind("shift+tab", "keys.previous", "shift+tab") }
func NextInRow() key.Binding { return bind("→/tab", "keys.next", "right", "tab") }
func PrevInRow() key.Binding { return bind("←", "keys.previous", "left", "shift+tab") }

func Up() key.Binding    { return bind("↑/k", "keys.up", "k", "up") }
func Down() key.Binding  { return bind("↓/j", "keys.down", "j", "down") }
func Left() key.Binding  { return bind("←", "keys.left", "left") }
func Right() key.Binding { return bind("→", "keys.right", "right") }

func UpArrow() key.Binding    { return bind("↑", "keys.up", "up") }
func DownArrow() key.Binding  { return bind("↓", "keys.down", "down") }
func LeftArrow() key.Binding  { return bind("←", "keys.left", "left") }
func RightArrow() key.Binding { return bind("→", "keys.right", "right") }

func LeftBack() key.Binding  { return bind("←/esc", "keys.back", "left", "backspace", "esc") }
func RightOpen() key.Binding { return bind("→/enter", "keys.open", "right", "enter") }

func Open() key.Binding { return bind("enter", "keys.open", "enter") }

func LineUp() key.Binding       { return bind("↑/k", "keys.up", "up", "k") }
func LineDown() key.Binding     { return bind("↓/j", "keys.down", "down", "j") }
func PageUp() key.Binding       { return bind("b/pgup", "keys.page_up", "b", "pgup") }
func PageDown() key.Binding     { return bind("f/pgdn", "keys.page_down", "f", "pgdown") }
func HalfPageUp() key.Binding   { return bind("u", "keys.half_page_up", "u", "ctrl+u") }
func HalfPageDown() key.Binding { return bind("d", "keys.half_page_down", "d", "ctrl+d") }
func GotoTop() key.Binding      { return bind("g/home", "keys.goto_start", "home", "g") }
func GotoBottom() key.Binding   { return bind("G/end", "keys.goto_end", "end", "G") }

func Submit() key.Binding      { return bind("enter", "keys.submit", "enter") }
func Select() key.Binding      { return bind("enter", "keys.select", "enter") }
func Details() key.Binding     { return bind("enter", "keys.details", "enter") }
func Toggle() key.Binding      { return bind("space", "keys.toggle", "space") }
func ToggleEnter() key.Binding { return bind("space", "keys.toggle", "space", "enter") }
func SelectAll() key.Binding   { return bind("ctrl+a", "keys.select_all", "ctrl+a") }
func SortAsc() key.Binding     { return bind("s", "keys.sort_asc", "s") }
func SortDesc() key.Binding    { return bind("S", "keys.sort_desc", "S") }
func Collapse() key.Binding    { return bind("←", "keys.collapse", "left") }
func Expand() key.Binding      { return bind("→", "keys.expand", "right") }
func Save() key.Binding        { return bind("ctrl+s", "keys.save", "ctrl+s") }
func SaveCreate() key.Binding  { return bind("ctrl+s", "keys.create", "ctrl+s") }
func Cancel() key.Binding      { return bind("esc", "keys.cancel", "esc") }

func Create() key.Binding      { return bind("a/ctrl+n", "keys.add_new", "a", "ctrl+n") }
func Edit() key.Binding        { return bind("e/enter", "keys.edit", "e", "enter") }
func Duplicate() key.Binding   { return bind("d", "keys.duplicate", "d") }
func Delete() key.Binding      { return bind("del", "keys.delete", "delete") }
func Reload() key.Binding      { return bind("r", "keys.reload", "r") }
func ForceQuit() key.Binding   { return bind("ctrl+c", "keys.quit", "ctrl+c") }
func Search() key.Binding      { return bind("/", "keys.search", "/") }
func Options() key.Binding     { return bind("o", "keys.options", "o") }
func Menu() key.Binding        { return bind("m", "keys.menu", "m") }
func Back() key.Binding        { return bind("esc", "keys.back", "esc") }
func Remove() key.Binding      { return bind("del", "keys.remove", "delete", "backspace") }
func EnterEdit() key.Binding   { return bind("enter", "keys.edit", "enter") }
func EnterRemove() key.Binding { return bind("enter", "keys.remove", "enter") }
