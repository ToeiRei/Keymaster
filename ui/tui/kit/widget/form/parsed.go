// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"strings"

	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// Parsed is a text input whose value is T, parsed from the text, e.g. an
// IPv6 address. Unlike a [Template] the text has no fixed layout.
type Parsed[T any] struct {
	textInput[Parsed[T], T]
	parse  func(s string) (T, error)
	format func(v T) string
}

// [Parsed] implements [Element]
var _ Element = (*Parsed[int])(nil)

// [Parsed] implements [Part]
var _ Part = (*Parsed[int])(nil)

// [Parsed] implements [Checker]
var _ Checker = (*Parsed[int])(nil)

// [Parsed] implements [Emptier]
var _ Emptier = (*Parsed[int])(nil)

// [Parsed] implements [kit.KeyEater]
var _ kit.KeyEater = (*Parsed[int])(nil)

// [Parsed] implements [kit.Handler]
var _ kit.Handler = (*Parsed[int])(nil)

// NewParsed turns the trimmed text into T with parse, which fails invalid
// input; format shows a value.
func NewParsed[T any](id string, label fmt.Stringer, parse func(string) (T, error), format func(T) string) *Parsed[T] {
	p := &Parsed[T]{parse: parse, format: format}
	p.init(p, id, label)
	return p
}

// Value is the parsed value; zero while the text is empty or invalid.
func (p *Parsed[T]) Value() any { v, _ := parseText(p.Text(), p.parse); return v }

func (p *Parsed[T]) Check() error { _, err := parseText(p.Text(), p.parse); return err }

func (p *Parsed[T]) Empty() bool { return strings.TrimSpace(p.Text()) == "" }

// SetValue shows a T, or takes text as is. A zero T clears the input.
func (p *Parsed[T]) SetValue(v any) {
	switch x := v.(type) {
	case T:
		if isZero(x) {
			p.input.SetValue("")
		} else {
			p.input.SetValue(p.format(x))
		}
	case string:
		p.input.SetValue(x)
	}
}
