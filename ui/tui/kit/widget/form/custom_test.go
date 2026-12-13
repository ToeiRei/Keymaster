// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// Rating is the custom element of docs/08-2-custom-elements.md: one to five
// stars, set with ←/→ or a click. Keep both in sync.
type Rating struct {
	form.Base[Rating, int]
	stars int
}

// [Rating] implements [form.Element]
var _ form.Element = (*Rating)(nil)

// [Rating] implements [form.Sizer]
var _ form.Sizer = (*Rating)(nil)

// [Rating] implements [kit.Keyed]
var _ kit.Keyed = (*Rating)(nil)

// [Rating] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Rating)(nil)

func NewRating(id string, label fmt.Stringer) *Rating {
	r := &Rating{}
	r.Init(r, id, label)
	return r
}

func (r *Rating) Value() any { return r.stars }

func (r *Rating) SetValue(v any) {
	if n, ok := v.(int); ok && n >= 0 && n <= 5 {
		r.stars = n
	}
}

func (r *Rating) Reset()            { r.stars = 0 }
func (r *Rating) Focusable() bool   { return !r.Disabled }
func (r *Rating) NaturalWidth() int { return max(r.LabelWidth(), 7) }

func (r *Rating) set(c *kit.Ctx, n int) tea.Cmd {
	n = min(max(n, 1), 5)
	if n == r.stars {
		return nil
	}
	r.stars = n
	return form.Changed(c)
}

func (r *Rating) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{
		{Key: key.NewBinding(key.WithKeys("left"), key.WithHelp("←/→", "rate")),
			Do: func(c *kit.Ctx) tea.Cmd { return r.set(c, r.stars-1) }},
		{Key: key.NewBinding(key.WithKeys("right")), Hidden: true,
			Do: func(c *kit.Ctx) tea.Cmd { return r.set(c, r.stars+1) }},
		{Key: keys.DownArrow(), Do: form.Do(form.Next), Hidden: true},
		{Key: keys.UpArrow(), Do: form.Do(form.Prev), Hidden: true},
	}
}

func (r *Rating) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if ev.Kind != kit.MouseClick || ev.Button != tea.MouseLeft || ev.Y != r.Top() {
		return false, nil
	}
	return true, r.set(c, ev.X/2+1)
}

func (r *Rating) Render(c *kit.Ctx, w, h int) string {
	style := c.Theme().Muted
	if c.Focused() {
		style = c.Theme().Text
	}
	stars := strings.Repeat("★ ", r.stars) + strings.Repeat("☆ ", 5-r.stars)
	return r.Frame(c, w, style.Render(ansi.Truncate(stars, w, "…")))
}

func TestCustomElement(t *testing.T) {
	type review struct {
		Stars int `form:"stars"`
	}
	var got review
	f := form.New[review](
		NewRating("stars", i18n.RawText("Stars")).Required().Validate(func(n int) error {
			if n < 2 {
				return errors.New("too harsh")
			}
			return nil
		}),
		form.NewButton(i18n.RawText("Save"), form.Do(form.Submit), keys.Save()),
	).OnSubmit(func(c *kit.Ctx, d review, err error) tea.Cmd { got = d; return nil })
	h := kittest.New(t, f)

	h.Press("ctrl+s")
	if !errors.Is(f.Elem("stars").(*Rating).Err(), form.ErrRequired) {
		t.Fatalf("empty rating passed")
	}
	h.Press("right")
	h.Press("ctrl+s")
	if err := f.Elem("stars").(*Rating).Err(); err == nil || err.Error() != "too harsh" {
		t.Fatalf("validate did not run: %v", err)
	}
	h.Press("right")
	if f.Elem("stars").(*Rating).Err() != nil {
		t.Fatalf("error not cleared on change")
	}
	h.Press("ctrl+s")
	if got.Stars != 2 {
		t.Fatalf("submitted %+v", got)
	}
	if s := ansi.Strip(h.View()); !strings.Contains(s, "★ ★ ☆") {
		t.Fatalf("stars not drawn:\n%s", s)
	}
}
