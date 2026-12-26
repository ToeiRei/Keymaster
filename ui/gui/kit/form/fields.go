// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"cmp"
	"errors"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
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

// Option is a value a [Select] offers, with its label. [Select.Cards] shows
// Hint and Icon too.
type Option struct {
	Value, Label, Hint, Icon string
}

// searchable are more options than one looks through.
const searchable = 8

// Select picks one of the options from a list, or from cards.
type Select struct {
	id, label, placeholder string
	value                  *string
	options                func() []Option
	onChange               func(string)
	required               bool
	cards                  bool
	columns                int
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

// Cards shows all options at once, in columns, with their hints and icons.
func (s *Select) Cards(columns int) *Select { s.cards, s.columns = true, columns; return s }

func (s *Select) ID() string { return s.id }

func (s *Select) pick(v string) {
	if v == *s.value {
		return
	}
	*s.value, s.msg = v, ""
	if s.onChange != nil {
		s.onChange(v)
	}
}

func (s *Select) view(st *stage.Stage, width float32) gg.View {
	var options []stage.Option
	for _, o := range s.options() {
		options = append(options, stage.Option{Value: o.Value, Label: o.Label, Hint: o.Hint, Icon: o.Icon})
	}
	var control gg.View
	if s.cards {
		columns := s.columns
		if width < 480 {
			columns = 1
		}
		control = st.Choices(s.id, options, *s.value, width, columns, func(_ *gg.Window, v string) { s.pick(v) })
	} else {
		control = st.Picker(stage.Picker{ID: s.id, Label: s.label, Empty: s.placeholder, Options: options, Values: []string{*s.value}, Search: len(options) > searchable, Width: width, Bad: s.msg != "",
			SearchText: i18n.T("crud.search_placeholder"), NoMatches: i18n.T("gui.no_matches"), Pick: func(_ *gg.Window, vs []string) { s.pick(vs[0]) }})
	}
	return st.Labelled(s.label, control, "", s.msg, width)
}

func (s *Select) state() string { return *s.value }

func (s *Select) validate() string {
	s.msg = ""
	if s.required && *s.value == "" {
		s.msg = i18n.T("form.required")
	}
	return s.msg
}

// Check is a checkbox for a bool.
type Check struct {
	id, label, hint string
	value           *bool
}

// [Check] implements [Field]
var _ Field = (*Check)(nil)

// NewCheck is a checkbox for value.
func NewCheck(id, label string, value *bool) *Check {
	return &Check{id: id, label: label, value: value}
}

// Hint is shown below the label.
func (c *Check) Hint(s string) *Check { c.hint = s; return c }

func (c *Check) ID() string { return c.id }

func (c *Check) view(s *stage.Stage, width float32) gg.View {
	return s.Check(c.id, c.label, c.hint, *c.value, width, func(*gg.Window) { *c.value = !*c.value })
}

func (c *Check) state() string { return strconv.FormatBool(*c.value) }

func (c *Check) validate() string { return "" }

// note is text between the fields.
type note struct {
	text func() string
}

// Note shows text between the fields, read anew each frame; nothing while
// it is "".
func Note(text func() string) Field { return note{text} }

func (n note) ID() string { return "" }

func (n note) view(s *stage.Stage, width float32) gg.View {
	if text := n.text(); text != "" {
		return s.Paragraph(text, s.Muted, stage.SizeSmall, false, width)
	}
	return nil
}

func (n note) validate() string { return "" }

func (n note) state() string { return "" }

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

func (g group) view(s *stage.Stage, width float32) gg.View {
	if fs := g.fields(); len(fs) > 0 {
		return New(fs...).column(s, width)
	}
	return nil
}

// pair is two fields beside each other.
type pair struct {
	a, b  Field
	share float32
}

// Pair shows a and b beside each other, a with share of the width; under
// each other where that is too narrow.
func Pair(a, b Field, share float32) Field { return pair{a, b, share} }

func (p pair) ID() string { return p.a.ID() }

func (p pair) view(s *stage.Stage, width float32) gg.View {
	const between = 12
	if width < 420 {
		return stage.Column(width, gap, p.a.view(s, width), p.b.view(s, width))
	}
	left := float32(int((width - between) * p.share))
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(between), VAlign: gg.VAlignTop,
		Content: []gg.View{p.a.view(s, left), p.b.view(s, width-between-left)}}))
}

func (p pair) state() string { return New(p.a, p.b).state() }

func (g group) state() string { return New(g.fields()...).state() }

func (p pair) validate() string {
	a, b := p.a.validate(), p.b.validate()
	return cmp.Or(a, b)
}

func (g group) validate() string {
	if !New(g.fields()...).Validate() {
		return i18n.T("form.incomplete")
	}
	return ""
}
