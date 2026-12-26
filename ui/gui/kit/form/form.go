// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package form is a column of labelled fields bound to values the caller
// owns: a field edits its value in place and checks it on [Form.Validate].
//
//	var d data
//	f := form.New(
//		form.NewText("comment", "Comment", &d.Comment).Required(),
//		form.Date("expires", "Expires", &d.Expires),
//	)
//	... f.View(w) ...; if f.Validate() { save(d) }
package form

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// Field is one labelled control of a [Form].
type Field interface {
	// ID is the ID of the field's control.
	ID() string
	view(w *gg.Window) gg.View
	// validate checks the value and keeps the message to show; "" is fine.
	validate() string
}

// Form lays out fields under each other.
type Form struct {
	fields []Field
}

// New is a form of fields.
func New(fields ...Field) *Form { return &Form{fields} }

// View shows the fields.
func (f *Form) View(w *gg.Window) gg.View {
	views := make([]gg.View, len(f.fields))
	for i, fl := range f.fields {
		views[i] = fl.view(w)
	}
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: views})
}

// Validate checks every field and shows the problems; it reports whether
// there were none.
func (f *Form) Validate() bool {
	ok := true
	for _, fl := range f.fields {
		if fl.validate() != "" {
			ok = false
		}
	}
	return ok
}

// First is the ID of the first field with a control, for the focus.
func (f *Form) First() string {
	for _, fl := range f.fields {
		if id := fl.ID(); id != "" {
			return id
		}
	}
	return ""
}

// labelled puts label above control and the message, if any, below.
func labelled(label string, control gg.View, msg string) gg.View {
	t := gg.CurrentTheme()
	content := []gg.View{gg.Text(gg.TextCfg{Text: label, TextStyle: t.TextStyleBodySmall}), control}
	if msg != "" {
		content = append(content, kit.Styled(msg, t.TextStyleError))
	}
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: content})
}

// Text edits a string.
type Text struct {
	id, label, placeholder string
	value                  *string
	required, readOnly     bool
	multiline, masked      bool
	check                  func(string) error
	msg                    string
}

// [Text] implements [Field]
var _ Field = (*Text)(nil)

// NewText is a text field for value.
func NewText(id, label string, value *string) *Text {
	return &Text{id: id, label: label, value: value}
}

// Placeholder is shown while the field is empty.
func (t *Text) Placeholder(s string) *Text { t.placeholder = s; return t }

// Required refuses an empty value.
func (t *Text) Required() *Text { t.required = true; return t }

// ReadOnly shows the value without letting it change.
func (t *Text) ReadOnly() *Text { t.readOnly = true; return t }

// Multiline lets the value span lines.
func (t *Text) Multiline() *Text { t.multiline = true; return t }

// Masked hides the value, for passwords.
func (t *Text) Masked() *Text { t.masked = true; return t }

// Check refuses values check returns an error for, with its text.
func (t *Text) Check(check func(string) error) *Text { t.check = check; return t }

func (t *Text) ID() string { return t.id }

func (t *Text) view(*gg.Window) gg.View {
	mode := gg.InputSingleLine
	if t.multiline {
		mode = gg.InputMultiline
	}
	return labelled(t.label, gg.Input(gg.InputCfg{
		ID:            t.id,
		Text:          *t.value,
		Placeholder:   t.placeholder,
		ReadOnly:      t.readOnly,
		IsPassword:    t.masked,
		Mode:          mode,
		Sizing:        gg.FillFit,
		A11YCfg:       gg.A11YCfg{A11YLabel: t.label},
		OnTextChanged: func(s string, _ gg.EventCtx) { *t.value, t.msg = s, "" },
	}), t.msg)
}

func (t *Text) validate() string {
	t.msg = ""
	switch {
	case t.readOnly:
	case t.required && strings.TrimSpace(*t.value) == "":
		t.msg = i18n.T("form.required")
	case t.check != nil && *t.value != "":
		if err := t.check(*t.value); err != nil {
			t.msg = err.Error()
		}
	}
	return t.msg
}

// Parsed edits a value through its text, such as a time.
type Parsed[T any] struct {
	text   *Text
	value  *T
	raw    string
	parse  func(string) (T, error)
	format func(T) string
}

// [Parsed] implements [Field]
var _ Field = (*Parsed[int])(nil)

// NewParsed is a field for value, shown with format and read with parse.
func NewParsed[T any](id, label string, value *T, parse func(string) (T, error), format func(T) string) *Parsed[T] {
	p := &Parsed[T]{value: value, raw: format(*value), parse: parse, format: format}
	p.text = NewText(id, label, &p.raw).Check(func(s string) error {
		v, err := parse(s)
		if err == nil {
			*p.value = v
		}
		return err
	})
	return p
}

// Placeholder is shown while the field is empty.
func (p *Parsed[T]) Placeholder(s string) *Parsed[T] { p.text.Placeholder(s); return p }

// Required refuses an empty text.
func (p *Parsed[T]) Required() *Parsed[T] { p.text.Required(); return p }

func (p *Parsed[T]) ID() string { return p.text.id }

func (p *Parsed[T]) view(w *gg.Window) gg.View { return p.text.view(w) }

func (p *Parsed[T]) validate() string {
	if p.raw == "" {
		var zero T
		*p.value = zero
	}
	return p.text.validate()
}

// TimeLayout is how forms and lists write a time.
const TimeLayout = "2006-01-02 15:04"

// FormatTime writes t in local time; the zero time is "".
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format(TimeLayout)
}

// ParseTime reads a time written as [TimeLayout] or just a date (midnight);
// "" is the zero time.
func ParseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{TimeLayout, "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New(i18n.T("form.invalid"))
}

// Date edits a time; empty means none (the zero time).
func Date(id, label string, value *time.Time) *Parsed[time.Time] {
	return NewParsed(id, label, value, ParseTime, FormatTime).Placeholder(i18n.T("gui.form_time_placeholder"))
}

// Choices picks any number of options, shown as toggles; with [Choices.New]
// the user can type in more.
type Choices struct {
	id, label string
	value     *[]string
	options   func() []string
	normalize func(string) (string, error)
	hint      string
	input     string
	msg       string
	// color names the color of an option's chip; nil shows checkboxes
	color func(string) string
}

// [Choices] implements [Field]
var _ Field = (*Choices)(nil)

// NewChoices is a field for the options picked in value.
func NewChoices(id, label string, value *[]string, options func() []string) *Choices {
	return &Choices{id: id, label: label, value: value, options: options}
}

// New lets the user add an option, which normalize cleans up or refuses.
func (c *Choices) New(normalize func(string) (string, error)) *Choices {
	c.normalize = normalize
	return c
}

// Colors shows the options as chips in the colors fn names, see [kit.Hue].
func (c *Choices) Colors(fn func(option string) string) *Choices { c.color = fn; return c }

// Placeholder is shown in the empty field for a new option.
func (c *Choices) Placeholder(s string) *Choices { c.hint = s; return c }

func (c *Choices) ID() string { return c.id }

// ChoiceID is the ID of the toggle of the i-th option shown by the
// [Choices] field called id.
func ChoiceID(id string, i int) string { return id + "_" + strconv.Itoa(i) }

// shown are the options and the picked values that are not among them.
func (c *Choices) shown() []string {
	all := slices.Clone(c.options())
	for _, v := range *c.value {
		if !slices.Contains(all, v) {
			all = append(all, v)
		}
	}
	return all
}

func (c *Choices) toggle(v string) {
	if i := slices.Index(*c.value, v); i >= 0 {
		*c.value = slices.Delete(slices.Clone(*c.value), i, i+1)
		return
	}
	*c.value = append(slices.Clone(*c.value), v)
}

func (c *Choices) add() {
	v, err := c.normalize(c.input)
	if err != nil {
		c.msg = err.Error()
		return
	}
	if v != "" && !slices.Contains(*c.value, v) {
		*c.value = append(slices.Clone(*c.value), v)
	}
	c.input, c.msg = "", ""
}

func (c *Choices) view(*gg.Window) gg.View {
	options := c.shown()
	toggles := make([]gg.View, 0, len(options)+1)
	for i, o := range options {
		if c.color != nil {
			toggles = append(toggles, kit.ChipToggle(ChoiceID(c.id, i), o, c.color(o), slices.Contains(*c.value, o), func(*gg.Window) { c.toggle(o) }))
			continue
		}
		toggles = append(toggles, gg.Checkbox(gg.CheckboxCfg{
			// by index: an option such as os:debian may contain the ID separator
			ID:       ChoiceID(c.id, i),
			Label:    o,
			Selected: slices.Contains(*c.value, o),
			OnClick:  func(ctx gg.EventCtx) { c.toggle(o); ctx.Consume() },
		}))
	}
	content := []gg.View{gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: toggles})}
	if c.normalize != nil {
		content = append(content, gg.Input(gg.InputCfg{
			ID:            c.id,
			Text:          c.input,
			Placeholder:   cmp.Or(c.hint, i18n.T("gui.form_add_option")),
			Sizing:        gg.FillFit,
			A11YCfg:       gg.A11YCfg{A11YLabel: c.label},
			OnTextChanged: func(s string, _ gg.EventCtx) { c.input, c.msg = s, "" },
			OnEnter:       func(ctx gg.EventCtx) { c.add(); ctx.Consume() },
		}))
	}
	return labelled(c.label, gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: content}), c.msg)
}

func (c *Choices) validate() string {
	// what is still typed in counts, so it is not lost on save
	if c.normalize != nil && strings.TrimSpace(c.input) != "" {
		c.add()
	}
	return c.msg
}
