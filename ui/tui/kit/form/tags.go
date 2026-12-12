// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

// Tags is a text input that turns each entered text into a chip. Its value
// is a []string without duplicates. Backspace on the empty input or left at
// its start moves into the chips.
type Tags struct {
	Label       fmt.Stringer
	Placeholder fmt.Stringer
	kit.Disableable
	chips   widget.Chips[string]
	input   textinput.Model
	styles  *theme.Styles
	onChips bool
}

// [Tags] implements [Element]
var _ Element = (*Tags)(nil)

// [Tags] implements [Sizer]
var _ Sizer = (*Tags)(nil)

// [Tags] implements [kit.Keyed]
var _ kit.Keyed = (*Tags)(nil)

// [Tags] implements [kit.KeyEater]
var _ kit.KeyEater = (*Tags)(nil)

// [Tags] implements [kit.Handler]
var _ kit.Handler = (*Tags)(nil)

// [Tags] implements [kit.Focuser]
var _ kit.Focuser = (*Tags)(nil)

// [Tags] implements [kit.Disabler]
var _ kit.Disabler = (*Tags)(nil)

// [Tags] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Tags)(nil)

const tagsPrompt = "> "

func NewTags(label, placeholder fmt.Stringer) *Tags {
	t := &Tags{Label: label, Placeholder: placeholder, input: newInput()}
	// the prompt leads the whole line, chips included (see Render)
	t.input.Prompt = ""
	t.chips.Label = func(s string) string { return s }
	t.chips.Removable = true
	return t
}

func (t *Tags) Value() any {
	if len(t.chips.Items) == 0 {
		return []string(nil)
	}
	return slices.Clone(t.chips.Items)
}

func (t *Tags) SetValue(v any) {
	if items, ok := v.([]string); ok {
		t.chips.Items = unique(items)
		t.chips.Clamp()
	}
}

func (t *Tags) Reset() {
	t.chips.Items, t.chips.Cursor = nil, 0
	t.input.SetValue("")
	t.toInput()
}

func (t *Tags) Focusable() bool { return !t.Disabled }

func (t *Tags) Focused(*kit.Ctx) {
	if !t.onChips {
		t.input.Focus()
	}
}

func (t *Tags) Blurred(*kit.Ctx) { t.input.Blur() }

func (t *Tags) toInput() {
	t.onChips = false
	t.input.Focus()
}

func (t *Tags) toChips() {
	t.onChips = true
	t.chips.Cursor = len(t.chips.Items) - 1
	t.input.Blur()
}

func (t *Tags) inputWidth() int {
	return max(12, ansi.StringWidth(str(t.Placeholder))+1, ansi.StringWidth(t.input.Value())+2)
}

func (t *Tags) NaturalWidth() int {
	w := t.chips.NaturalWidth()
	if w > 0 {
		w++
	}
	w += len(tagsPrompt) + t.inputWidth() + 1
	return max(ansi.StringWidth(str(t.Label)), w, 24)
}

// enter adds the typed text as a chip; an empty input moves on.
func (t *Tags) enter(c *kit.Ctx) tea.Cmd {
	text := strings.TrimSpace(t.input.Value())
	if text == "" {
		return Act(c, Next)
	}
	t.input.SetValue("")
	if slices.Contains(t.chips.Items, text) {
		return nil
	}
	t.chips.Items = append(t.chips.Items, text)
	return Changed(c)
}

func (t *Tags) remove(c *kit.Ctx, i int) tea.Cmd {
	t.chips.RemoveAt(i)
	if len(t.chips.Items) == 0 {
		t.toInput()
	}
	return Changed(c)
}

func (t *Tags) Bindings(c *kit.Ctx) []kit.Binding {
	bs := []kit.Binding{
		nav(keys.UpArrow(), Prev, true),
		nav(keys.DownArrow(), Next, true),
	}
	if t.onChips {
		return append(bs,
			kit.Binding{Key: keys.Remove(), Do: func(c *kit.Ctx) tea.Cmd { return t.remove(c, t.chips.Cursor) }},
			kit.Binding{Key: keys.LeftArrow(), Do: func(c *kit.Ctx) tea.Cmd {
				if !t.chips.Move(-1) {
					return Act(c, Prev)
				}
				return nil
			}, Hidden: true},
			kit.Binding{Key: keys.RightArrow(), Do: func(*kit.Ctx) tea.Cmd {
				if !t.chips.Move(1) {
					t.toInput()
				}
				return nil
			}, Hidden: true},
			kit.Binding{Key: keys.EnterRemove(), Do: func(c *kit.Ctx) tea.Cmd { return t.remove(c, t.chips.Cursor) }},
		)
	}
	bs = append(bs, kit.Binding{Key: keys.Submit(), Do: t.enter})
	atStart, atEnd := inputEdges(t.input)
	bs = append(bs, edges(atStart && len(t.chips.Items) == 0, atEnd)...)
	if len(t.chips.Items) > 0 && atStart {
		into := func(*kit.Ctx) tea.Cmd { t.toChips(); return nil }
		bs = append(bs, kit.Binding{Key: keys.LeftArrow(), Do: into, Hidden: true})
		if t.input.Value() == "" {
			bs = append(bs, kit.Binding{Key: keys.Remove(), Do: into, Hidden: true})
		}
	}
	return bs
}

func (t *Tags) HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if !edits(k, keyMapBindings(t.input.KeyMap)) {
		return false, nil
	}
	if t.onChips {
		// typing goes back to the input
		t.toInput()
	}
	return true, update(c, &t.input, k, textinput.Model.Update)
}

func (t *Tags) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	return update(c, &t.input, msg, textinput.Model.Update)
}

func (t *Tags) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	y := ev.Y
	if str(t.Label) != "" {
		y--
	}
	i, onX, tail := t.chips.Hit(ev.X-len(tagsPrompt), y)
	switch {
	case tail:
		t.toInput()
	case i < 0:
		return false, nil
	case onX:
		return true, t.remove(c, i)
	default:
		t.toChips()
		t.chips.Cursor = i
	}
	return true, nil
}

func (t *Tags) Render(c *kit.Ctx, w, h int) string {
	if st := c.Theme(); st != t.styles {
		t.styles = st
		t.input.SetStyles(inputStyles(st))
	}
	cw := max(1, w-len(tagsPrompt))
	t.input.Placeholder = str(t.Placeholder)
	t.input.SetWidth(max(1, min(t.inputWidth(), cw-1)))
	lines := strings.Split(t.chips.View(c, cw, c.Focused() && t.onChips, t.input.View()), "\n")
	style := c.Theme().Muted
	if c.Focused() {
		style = c.Theme().SelectedParent
	}
	for i := range lines {
		indent := strings.Repeat(" ", len(tagsPrompt))
		if i == 0 {
			indent = style.Render(tagsPrompt)
		}
		lines[i] = indent + lines[i]
	}
	view := strings.Join(lines, "\n")
	if label := labelView(c, str(t.Label), w); label != "" {
		return lipgloss.JoinVertical(lipgloss.Left, label, view)
	}
	return view
}
