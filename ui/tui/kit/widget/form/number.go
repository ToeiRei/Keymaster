// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// Number is a whole number input. Shift+↑/↓ and the wheel step it; with a
// range they stay inside it and other values are invalid. Unlike other typed
// inputs it shows 0 instead of leaving it empty.
type Number struct {
	textInput[Number, int]
	step     int
	min, max int
	bounded  bool
}

// [Number] implements [Element]
var _ Element = (*Number)(nil)

// [Number] implements [Part]
var _ Part = (*Number)(nil)

// [Number] implements [Sizer]
var _ Sizer = (*Number)(nil)

// [Number] implements [Checker]
var _ Checker = (*Number)(nil)

// [Number] implements [Emptier]
var _ Emptier = (*Number)(nil)

// [Number] implements [kit.Keyed]
var _ kit.Keyed = (*Number)(nil)

// [Number] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Number)(nil)

func NewNumber(id string, label fmt.Stringer) *Number {
	n := &Number{step: 1}
	n.init(n, id, label)
	n.allow = func(r rune) bool { return r == '-' || (r >= '0' && r <= '9') }
	return n
}

// Range limits the number to lo..hi.
func (n *Number) Range(lo, hi int) *Number { n.min, n.max, n.bounded = lo, hi, true; return n }

// Step is the amount shift+↑/↓ and the wheel add (default 1).
func (n *Number) Step(step int) *Number { n.step = max(1, step); return n }

func (n *Number) parse() (int, error) { return parseText(n.Text(), strconv.Atoi) }

func (n *Number) Value() any { v, _ := n.parse(); return v }

func (n *Number) Empty() bool { return strings.TrimSpace(n.Text()) == "" }

// SetValue takes any integer, 0 included, or text as is.
func (n *Number) SetValue(v any) {
	rv := reflect.ValueOf(v)
	switch {
	case rv.CanInt():
		n.input.SetValue(strconv.FormatInt(rv.Int(), 10))
	case rv.CanUint():
		n.input.SetValue(strconv.FormatUint(rv.Uint(), 10))
	case rv.Kind() == reflect.String:
		n.input.SetValue(rv.String())
	}
}

func (n *Number) Check() error {
	v, err := n.parse()
	if err != nil {
		return err
	}
	if n.bounded && (v < n.min || v > n.max) {
		return i18n.NewError("form.range", n.min, n.max)
	}
	return nil
}

func (n *Number) NaturalWidth() int {
	if n.width > 0 {
		return n.width
	}
	digits := 6
	if n.bounded {
		digits = max(len(strconv.Itoa(n.min)), len(strconv.Itoa(n.max)))
	}
	return max(n.LabelWidth(), len(n.input.Prompt)+digits+2, 10)
}

func (n *Number) add(c *kit.Ctx, d int) tea.Cmd {
	v, err := n.parse()
	if err != nil {
		return nil
	}
	v += d * n.step
	if n.bounded {
		v = min(max(v, n.min), n.max)
	}
	before := n.input.Value()
	n.input.SetValue(strconv.Itoa(v))
	n.input.CursorEnd()
	if n.input.Value() == before {
		return nil
	}
	return Changed(c)
}

func (n *Number) Bindings(c *kit.Ctx) []kit.Binding {
	up := key.NewBinding(key.WithKeys("shift+up"), key.WithHelp("shift+↑", i18n.T("keys.increase")))
	down := key.NewBinding(key.WithKeys("shift+down"), key.WithHelp("shift+↓", i18n.T("keys.decrease")))
	return append(n.textInput.Bindings(c),
		kit.Binding{Key: up, Do: func(c *kit.Ctx) tea.Cmd { return n.add(c, 1) }},
		kit.Binding{Key: down, Do: func(c *kit.Ctx) tea.Cmd { return n.add(c, -1) }},
	)
}

func (n *Number) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if ev.Kind != kit.MouseWheel || !c.Focused() {
		return false, nil
	}
	switch ev.Button {
	case tea.MouseWheelUp:
		return true, n.add(c, 1)
	case tea.MouseWheelDown:
		return true, n.add(c, -1)
	}
	return false, nil
}
