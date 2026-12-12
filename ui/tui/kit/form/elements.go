// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

func leftRight(prev, next bool) []kit.Binding {
	var bs []kit.Binding
	if next {
		bs = append(bs, nav(keys.DownArrow(), Next, true), nav(keys.RightArrow(), Next, true))
	}
	if prev {
		bs = append(bs, nav(keys.UpArrow(), Prev, true), nav(keys.LeftArrow(), Prev, true))
	}
	return bs
}

func leftClick(ev kit.MouseEvent) bool {
	return ev.Kind == kit.MouseClick && ev.Button == tea.MouseLeft
}

// Button runs Press on enter or click. Keys press it from anywhere in the form.
type Button struct {
	Label fmt.Stringer
	Keys  []key.Binding
	kit.Disableable
	Press func(c *kit.Ctx) tea.Cmd
}

func NewButton(label fmt.Stringer, press func(c *kit.Ctx) tea.Cmd, keys ...key.Binding) *Button {
	return &Button{label, keys, kit.Disableable{}, press}
}

func (b *Button) Value() any      { return nil }
func (b *Button) SetValue(any)    {}
func (b *Button) Reset()          {}
func (b *Button) Focusable() bool { return !b.Disabled }

func (b *Button) NaturalWidth() int { return ansi.StringWidth(str(b.Label)) + 4 }

func (b *Button) press(c *kit.Ctx) tea.Cmd {
	if b.Disabled || b.Press == nil {
		return nil
	}
	return b.Press(c)
}

func (b *Button) Bindings(c *kit.Ctx) []kit.Binding {
	click := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", strings.ToLower(str(b.Label))))
	return append([]kit.Binding{{Key: click, Do: b.press}}, leftRight(true, true)...)
}

func (b *Button) GlobalBindings() []kit.Binding {
	if b.Disabled {
		return nil
	}
	bs := make([]kit.Binding, len(b.Keys))
	for i, k := range b.Keys {
		bs[i] = kit.Binding{Key: k, Do: b.press}
	}
	return bs
}

func (b *Button) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	return true, b.press(c)
}

func (b *Button) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	style := st.Button
	switch {
	case c.Disabled():
		style = st.Muted
	case c.Focused():
		style = st.ButtonFocused
	}
	label := ansi.Truncate(str(b.Label), max(0, w-4), "…")
	return lipgloss.PlaceHorizontal(w, lipgloss.Center, style.Render("[ "+label+" ]"))
}

// Checkbox toggles a bool with space, enter or a click.
type Checkbox struct {
	Label fmt.Stringer
	kit.Disableable
	checked bool
}

func NewCheckbox(label fmt.Stringer) *Checkbox { return &Checkbox{Label: label} }

func (cb *Checkbox) Value() any { return cb.checked }
func (cb *Checkbox) SetValue(v any) {
	if b, ok := v.(bool); ok {
		cb.checked = b
	}
}
func (cb *Checkbox) Reset()          { cb.checked = false }
func (cb *Checkbox) Focusable() bool { return !cb.Disabled }

func (cb *Checkbox) NaturalWidth() int { return ansi.StringWidth(str(cb.Label)) + 4 }

func (cb *Checkbox) toggle(c *kit.Ctx) tea.Cmd {
	cb.checked = !cb.checked
	return Changed(c)
}

func (cb *Checkbox) Bindings(c *kit.Ctx) []kit.Binding {
	toggle := key.NewBinding(key.WithKeys("space", "enter"), key.WithHelp("space", i18n.T("keys.toggle")))
	return append([]kit.Binding{{Key: toggle, Do: cb.toggle}}, leftRight(true, true)...)
}

func (cb *Checkbox) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	return true, cb.toggle(c)
}

func (cb *Checkbox) Render(c *kit.Ctx, w, h int) string {
	box := widget.CheckOf(cb.checked).Box()
	if label := str(cb.Label); label != "" {
		box += " " + label
	}
	style := c.Theme().Muted
	if c.Focused() {
		style = c.Theme().SelectedParent.Bold(true)
	}
	return style.Render(ansi.Truncate(box, w, "…"))
}

// Label is static text, wrapped to the width.
type Label struct{ Text fmt.Stringer }

func NewLabel(text fmt.Stringer) *Label { return &Label{text} }

func (l *Label) Value() any      { return nil }
func (l *Label) SetValue(any)    {}
func (l *Label) Reset()          {}
func (l *Label) Focusable() bool { return false }

func (l *Label) NaturalWidth() int { return lipgloss.Width(str(l.Text)) }

func (l *Label) Render(c *kit.Ctx, w, h int) string {
	return c.Theme().Text.Width(w).Render(str(l.Text))
}

// Spacer is an empty row of the given height.
type Spacer struct{ Height int }

func NewSpacer(height int) *Spacer { return &Spacer{height} }

func (s *Spacer) Value() any        { return nil }
func (s *Spacer) SetValue(any)      {}
func (s *Spacer) Reset()            {}
func (s *Spacer) Focusable() bool   { return false }
func (s *Spacer) NaturalWidth() int { return 0 }

func (s *Spacer) Render(c *kit.Ctx, w, h int) string {
	return strings.Repeat("\n", max(0, s.Height-1)) + " "
}

// Hidden carries a value without showing it, e.g. an id.
type Hidden struct{ value any }

func NewHidden() *Hidden { return &Hidden{} }

func (hv *Hidden) Value() any                         { return hv.value }
func (hv *Hidden) SetValue(v any)                     { hv.value = v }
func (hv *Hidden) Reset()                             { hv.value = nil }
func (hv *Hidden) Focusable() bool                    { return false }
func (hv *Hidden) NaturalWidth() int                  { return 0 }
func (hv *Hidden) Render(c *kit.Ctx, w, h int) string { return "" }

// Picker holds a value chosen in a popup. Open receives the current value and
// calls set with the new one, returning set's command.
type Picker[T any] struct {
	Label fmt.Stringer
	kit.Disableable
	Open   func(c *kit.Ctx, current T, set func(T) tea.Cmd) tea.Cmd
	Format func(T) string
	value  T
}

func NewPicker[T any](label fmt.Stringer, open func(c *kit.Ctx, current T, set func(T) tea.Cmd) tea.Cmd, format func(T) string) *Picker[T] {
	return &Picker[T]{Label: label, Open: open, Format: format}
}

func (p *Picker[T]) Value() any { return p.value }
func (p *Picker[T]) SetValue(v any) {
	if t, ok := v.(T); ok {
		p.value = t
	}
}
func (p *Picker[T]) Reset()          { var zero T; p.value = zero }
func (p *Picker[T]) Focusable() bool { return !p.Disabled }

func (p *Picker[T]) NaturalWidth() int {
	return max(ansi.StringWidth(str(p.Label)), ansi.StringWidth(p.Format(p.value))+4)
}

func (p *Picker[T]) open(c *kit.Ctx) tea.Cmd {
	if p.Disabled || p.Open == nil {
		return nil
	}
	return p.Open(c, p.value, func(v T) tea.Cmd {
		p.value = v
		return Changed(c)
	})
}

func (p *Picker[T]) Bindings(c *kit.Ctx) []kit.Binding {
	return append([]kit.Binding{{Key: keys.Open(), Do: p.open}}, leftRight(true, true)...)
}

func (p *Picker[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	return true, p.open(c)
}

func (p *Picker[T]) Render(c *kit.Ctx, w, h int) string {
	value := "[ " + ansi.Truncate(p.Format(p.value), max(0, w-4), "…") + " ]"
	if label := labelView(c, str(p.Label), w); label != "" {
		return lipgloss.JoinVertical(lipgloss.Left, label, value)
	}
	return value
}
