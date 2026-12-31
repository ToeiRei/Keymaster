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
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Field is one labelled control of a [Form].
type Field interface {
	// ID is the ID of the field's control.
	ID() string
	// view draws the field width wide
	view(s *stage.Stage, width float32) gg.View
	// validate checks the value and keeps the message to show; "" is fine.
	validate() string
	// state is what is entered, to tell whether it changed.
	state() string
}

// Form lays out fields under each other.
type Form struct {
	fields []Field
	// start is the state when it was first shown
	start string
	shown bool
}

// New is a form of fields.
func New(fields ...Field) *Form { return &Form{fields: fields} }

// gap is the room between two fields.
const gap = 20

// View shows the fields, as wide as [kit.Room].
func (f *Form) View(w *gg.Window) gg.View {
	if !f.shown {
		f.start, f.shown = f.state(), true
	}
	return f.column(stage.New(w), kit.Room(w))
}

func (f *Form) state() string {
	var all strings.Builder
	for _, fl := range f.fields {
		all.WriteString(strconv.Quote(fl.state()))
	}
	return all.String()
}

// Changed reports whether anything was entered since the form was first shown.
func (f *Form) Changed() bool { return f.shown && f.state() != f.start }

func (f *Form) column(s *stage.Stage, width float32) gg.View {
	var views []gg.View
	for _, fl := range f.fields {
		if v := fl.view(s, width); v != nil {
			views = append(views, v)
		}
	}
	return stage.Column(width, gap, views...)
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

// Text edits a string.
type Text struct {
	id, label, placeholder string
	value                  *string
	required, readOnly     bool
	multiline, masked      bool
	mono, date             bool
	height                 float32
	hint                   string
	quick                  []stage.Option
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

// Mono writes the value in the font for keys and paths.
func (t *Text) Mono() *Text { t.mono = true; return t }

// Hint is shown below the field.
func (t *Text) Hint(s string) *Text { t.hint = s; return t }

// Check refuses values check returns an error for, with its text.
func (t *Text) Check(check func(string) error) *Text { t.check = check; return t }

func (t *Text) ID() string { return t.id }

func (t *Text) view(s *stage.Stage, width float32) gg.View {
	return s.Labelled(t.label, s.Input(stage.Input{
		ID:          t.id,
		Value:       *t.value,
		Placeholder: t.placeholder,
		Label:       t.label,
		Width:       width,
		Height:      t.height,
		Masked:      t.masked,
		Multiline:   t.multiline,
		ReadOnly:    t.readOnly,
		Mono:        t.mono,
		Bad:         t.msg != "",
		Date:        t.date,
		Clear:       t.date && !t.required,
		Quick:       t.quick,
		Change:      func(_ *gg.Window, v string) { *t.value, t.msg = v, "" },
	}), t.hint, t.msg, width)
}

func (t *Text) state() string { return *t.value }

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

// Hint is shown below the field.
func (p *Parsed[T]) Hint(s string) *Parsed[T] { p.text.Hint(s); return p }

func (p *Parsed[T]) ID() string { return p.text.id }

func (p *Parsed[T]) view(s *stage.Stage, width float32) gg.View { return p.text.view(s, width) }

func (p *Parsed[T]) state() string { return p.raw }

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

// Date edits a time, typed or picked from a calendar; empty means none (the
// zero time).
func Date(id, label string, value *time.Time) *Parsed[time.Time] {
	p := NewParsed(id, label, value, ParseTime, FormatTime).Placeholder(i18n.T("gui.form_time_placeholder"))
	p.text.date = true
	return p
}

// Expiry is a [Date] in the future, with buttons for usual times from now.
func Expiry(id, label string, value *time.Time) *Parsed[time.Time] {
	p, now := Date(id, label, value), time.Now()
	for _, q := range []struct {
		key string
		day time.Time
	}{{"gui.in_30_days", now.AddDate(0, 0, 30)}, {"gui.in_90_days", now.AddDate(0, 0, 90)}, {"gui.in_1_year", now.AddDate(1, 0, 0)}} {
		p.text.quick = append(p.text.quick, stage.Option{Label: i18n.T(q.key), Value: q.day.Format(time.DateOnly)})
	}
	return p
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

// manyChoices are more than one looks through; a field narrows them down.
const manyChoices = 12

func (c *Choices) view(s *stage.Stage, width float32) gg.View {
	options := c.shown()
	typed := strings.ToLower(strings.TrimSpace(c.input))
	var toggles []gg.View
	for i, o := range options {
		on := slices.Contains(*c.value, o)
		if len(options) > manyChoices && typed != "" && !on && !strings.Contains(strings.ToLower(o), typed) {
			continue
		}
		color := ""
		if c.color != nil {
			color = c.color(o)
		}
		// by index: an option such as os:debian may contain the ID separator
		toggles = append(toggles, kit.ChipToggle(ChoiceID(c.id, i), o, color, on, func(*gg.Window) { c.toggle(o) }))
	}
	var content []gg.View
	if len(toggles) > 0 {
		content = append(content, stage.Flow(width, 6, toggles...))
	}
	if c.normalize != nil {
		content = append(content, s.Input(stage.Input{
			ID:          c.id,
			Value:       c.input,
			Placeholder: cmp.Or(c.hint, i18n.T("gui.form_add_option")),
			Label:       c.label,
			Icon:        stage.IconPlus,
			Width:       width,
			Bad:         c.msg != "",
			Change:      func(_ *gg.Window, v string) { c.input, c.msg = v, "" },
			Enter:       func(*gg.Window) { c.add() },
		}))
	}
	return s.Labelled(c.label, stage.Column(width, 8, content...), "", c.msg, width)
}

func (c *Choices) state() string { return strings.Join(append(slices.Clone(*c.value), c.input), "\n") }

func (c *Choices) validate() string {
	// what is still typed in counts, so it is not lost on save
	if c.normalize != nil && strings.TrimSpace(c.input) != "" {
		c.add()
	}
	return c.msg
}
