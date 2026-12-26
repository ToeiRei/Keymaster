// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"errors"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// Number edits an int between lo and hi.
func Number(id, label string, value *int, lo, hi int) *Parsed[int] {
	parse := func(s string) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return 0, errors.New(i18n.T("form.invalid"))
		}
		if n < lo || n > hi {
			return 0, errors.New(i18n.T("form.range", lo, hi))
		}
		return n, nil
	}
	return NewParsed(id, label, value, parse, strconv.Itoa)
}

// Option is a value a [Select] offers, with its label.
type Option struct {
	Value, Label string
}

// Select picks one of the options from a list.
type Select struct {
	id, label, placeholder string
	value                  *string
	options                func() []Option
	onChange               func(string)
	required               bool
	msg                    string
}

// [Select] implements [Field]
var _ Field = (*Select)(nil)

// NewSelect is a field for the option picked in value.
func NewSelect(id, label string, value *string, options func() []Option) *Select {
	return &Select{id: id, label: label, value: value, options: options}
}

// Placeholder is shown while nothing is picked.
func (s *Select) Placeholder(p string) *Select { s.placeholder = p; return s }

// Required refuses picking nothing.
func (s *Select) Required() *Select { s.required = true; return s }

// OnChange runs after the user picked another value.
func (s *Select) OnChange(do func(string)) *Select { s.onChange = do; return s }

func (s *Select) ID() string { return s.id }

func (s *Select) view(*gg.Window) gg.View {
	options := s.options()
	opts := make([]gg.SelectOption, len(options))
	for i, o := range options {
		opts[i] = gg.SelectOption{Label: o.Label, Value: o.Value}
	}
	var selected []string
	if *s.value != "" {
		selected = []string{*s.value}
	}
	return labelled(s.label, gg.Select(gg.SelectCfg{
		ID:          s.id,
		Options:     opts,
		Selected:    selected,
		Placeholder: s.placeholder,
		Sizing:      gg.FillFit,
		A11YCfg:     gg.A11YCfg{A11YLabel: s.label},
		OnSelect: func(values []string, ctx gg.EventCtx) {
			if len(values) == 0 || values[len(values)-1] == *s.value {
				return
			}
			*s.value, s.msg = values[len(values)-1], ""
			if s.onChange != nil {
				s.onChange(*s.value)
			}
			ctx.Consume()
		},
	}), s.msg)
}

func (s *Select) validate() string {
	s.msg = ""
	if s.required && *s.value == "" {
		s.msg = i18n.T("form.required")
	}
	return s.msg
}

// Check is a checkbox for a bool.
type Check struct {
	id, label string
	value     *bool
}

// [Check] implements [Field]
var _ Field = (*Check)(nil)

// NewCheck is a checkbox for value.
func NewCheck(id, label string, value *bool) *Check { return &Check{id, label, value} }

func (c *Check) ID() string { return c.id }

func (c *Check) view(*gg.Window) gg.View {
	return gg.Checkbox(gg.CheckboxCfg{
		ID:       c.id,
		Label:    c.label,
		Selected: *c.value,
		OnClick:  func(ctx gg.EventCtx) { *c.value = !*c.value; ctx.Consume() },
	})
}

func (c *Check) validate() string { return "" }

// note is text between the fields.
type note struct {
	text func() string
}

// Note shows text between the fields, read anew each frame; nothing while
// it is "".
func Note(text func() string) Field { return note{text} }

func (n note) ID() string { return "" }

func (n note) view(*gg.Window) gg.View {
	if s := n.text(); s != "" {
		return kit.Wrapped(s)
	}
	return gg.Column(gg.ContainerCfg{Padding: gg.NoPadding})
}

func (n note) validate() string { return "" }

// group is fields that change while the form is open.
type group struct {
	fields func() []Field
}

// Group shows the fields fields returns, asked anew each frame, e.g. those
// of the connector picked above.
func Group(fields func() []Field) Field { return group{fields} }

func (g group) ID() string {
	if fs := g.fields(); len(fs) > 0 {
		return fs[0].ID()
	}
	return ""
}

func (g group) view(w *gg.Window) gg.View { return New(g.fields()...).View(w) }

func (g group) validate() string {
	if !New(g.fields()...).Validate() {
		return i18n.T("form.incomplete")
	}
	return ""
}
