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
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// Tags is a text input that turns each entered text into a chip. Its value
// is a []string without duplicates. Backspace on the empty input or left at
// its start moves into the chips.
type Tags struct {
	Base[Tags, []string]
	placeholder fmt.Stringer
	chips       widget.Chips[string]
	input       textinput.Model
	styles      *theme.Styles
	disabled    bool
	onChips     bool
	normalize   func(string) (string, error)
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

func NewTags(id string, label fmt.Stringer) *Tags {
	t := &Tags{chips: widget.Chips[string]{Label: func(s string) string { return s }, Removable: true}, input: newInput()}
	t.Init(t, id, label)
	// the prompt leads the whole line, chips included (see Render)
	t.input.Prompt = ""
	return t
}

// Placeholder is shown while the input is empty.
func (t *Tags) Placeholder(s fmt.Stringer) *Tags { t.placeholder = s; return t }

// ChipStyle styles each chip, e.g. in the color of its tag.
func (t *Tags) ChipStyle(f func(st *theme.Styles, tag string) lipgloss.Style) *Tags {
	t.chips.Style = f
	return t
}

// Normalize rewrites each entered text, e.g. to lower case; an error keeps
// the text in the input and shows it. Normalized chips stay sorted, so
// removing and re-adding one leaves the value as it was.
func (t *Tags) Normalize(f func(string) (string, error)) *Tags { t.normalize = f; return t }

func (t *Tags) Value() any     { return chipsValue(&t.chips) }
func (t *Tags) SetValue(v any) { setChips(&t.chips, v) }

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
	return max(12, ansi.StringWidth(str(t.placeholder))+1, ansi.StringWidth(t.input.Value())+2)
}

func (t *Tags) NaturalWidth() int {
	w := t.chips.NaturalWidth()
	if w > 0 {
		w++
	}
	w += len(tagsPrompt) + t.inputWidth() + 1
	return max(t.TextWidth(), w, 24)
}

// enter adds the typed text as a chip; an empty input moves on.
func (t *Tags) enter(c *kit.Ctx) tea.Cmd {
	text := strings.TrimSpace(t.input.Value())
	if text == "" {
		return Act(c, Next)
	}
	if t.normalize != nil {
		normalized, err := t.normalize(text)
		t.err = err
		if err != nil {
			return nil
		}
		text = normalized
	}
	t.input.SetValue("")
	if slices.Contains(t.chips.Items, text) {
		return nil
	}
	t.chips.Items = append(t.chips.Items, text)
	if t.normalize != nil {
		slices.Sort(t.chips.Items)
	}
	return Changed(c)
}

func (t *Tags) remove(c *kit.Ctx, i int) tea.Cmd {
	t.chips.RemoveAt(i)
	if len(t.chips.Items) == 0 {
		t.toInput()
	}
	return Changed(c)
}

func (t *Tags) removeCursor(c *kit.Ctx) tea.Cmd { return t.remove(c, t.chips.Cursor) }

// chipLeft moves along the chips, then out.
func (t *Tags) chipLeft(c *kit.Ctx) tea.Cmd {
	if !t.chips.Move(-1) {
		return Act(c, Prev)
	}
	return nil
}

// chipRight moves along the chips, then back to the input.
func (t *Tags) chipRight(*kit.Ctx) tea.Cmd {
	if !t.chips.Move(1) {
		t.toInput()
	}
	return nil
}

func (t *Tags) Bindings(c *kit.Ctx) []kit.Binding {
	bs := []kit.Binding{
		nav(keys.UpArrow(), Prev, true),
		nav(keys.DownArrow(), Next, true),
	}
	if t.onChips {
		return append(bs,
			kit.Binding{Key: keys.Remove(), Do: t.removeCursor},
			kit.Binding{Key: keys.LeftArrow(), Do: t.chipLeft, Hidden: true},
			kit.Binding{Key: keys.RightArrow(), Do: t.chipRight, Hidden: true},
			kit.Binding{Key: keys.EnterRemove(), Do: t.removeCursor},
		)
	}
	return append(bs, t.inputBindings()...)
}

func (t *Tags) inputBindings() []kit.Binding {
	hasChips := len(t.chips.Items) > 0
	atStart, atEnd := inputEdges(t.input)
	bs := append([]kit.Binding{{Key: keys.Submit(), Do: t.enter}}, edges(atStart && !hasChips, atEnd)...)
	if !hasChips || !atStart {
		return bs
	}
	into := func(*kit.Ctx) tea.Cmd { t.toChips(); return nil }
	bs = append(bs, kit.Binding{Key: keys.LeftArrow(), Do: into, Hidden: true})
	if t.input.Value() == "" {
		bs = append(bs, kit.Binding{Key: keys.Remove(), Do: into, Hidden: true})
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
	i, onX, tail := t.chips.Hit(ev.X-len(tagsPrompt), ev.Y-t.Top())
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
	if st, off := c.Theme(), c.Disabled(); st != t.styles || off != t.disabled {
		t.styles, t.disabled = st, off
		t.input.SetStyles(inputStyles(st, off))
	}
	cw := max(1, w-len(tagsPrompt))
	t.input.Placeholder = str(t.placeholder)
	t.input.SetWidth(max(1, min(t.inputWidth(), cw-1)))
	view := t.chips.View(c, cw, c.Focused() && t.onChips, t.input.View())
	prompt := LookOf(c).Decor
	indent := strings.Repeat(" ", len(tagsPrompt))
	return t.Frame(c, w, prompt.Render(tagsPrompt)+strings.ReplaceAll(view, "\n", "\n"+indent))
}
