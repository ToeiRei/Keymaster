// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"iter"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
)

// cell is one position of a template: a slot the user fills or a literal.
type cell struct {
	kind rune // 0 for a literal
	lit  rune
	val  rune // 0 while an empty slot
}

func (c cell) slot() bool   { return c.kind != 0 }
func (c cell) filled() bool { return c.val != 0 }

// Template is a text input with a fixed pattern such as "dd:dd". The user
// fills only the slots; literals are skipped. Its value is T, parsed from
// the filled text.
//
// Pattern slots: d digit, a letter, x letter or digit, h hex digit, * any
// printable character. A backslash makes the next character a literal; all
// other characters are literals.
type Template[T any] struct {
	Base[Template[T], T]
	placeholder fmt.Stringer
	parseFn     func(s string) (T, error)
	formatFn    func(v T) string
	padded      bool
	blank       bool
	pattern     string
	cells       []cell
	cursor      int
}

// [Template] implements [Element]
var _ Element = (*Template[string])(nil)

// [Template] implements [Sizer]
var _ Sizer = (*Template[string])(nil)

// [Template] implements [Checker]
var _ Checker = (*Template[string])(nil)

// [Template] implements [Emptier]
var _ Emptier = (*Template[string])(nil)

// [Template] implements [kit.Keyed]
var _ kit.Keyed = (*Template[string])(nil)

// [Template] implements [kit.KeyEater]
var _ kit.KeyEater = (*Template[string])(nil)

// [Template] implements [kit.Handler]
var _ kit.Handler = (*Template[string])(nil)

// [Template] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Template[string])(nil)

// [Template] implements [kit.Disabler]
var _ kit.Disabler = (*Template[string])(nil)

// [Template] implements [kit.Focuser]
var _ kit.Focuser = (*Template[string])(nil)

const templatePrompt = "> "

// NewTemplate parses the filled text into T with parse, which fails invalid
// input (a [i18n.LocalizedError] is shown as is, others as ErrInvalid);
// format turns a value into text for the pattern.
func NewTemplate[T any](id string, label fmt.Stringer, pattern string, parse func(string) (T, error), format func(T) string) *Template[T] {
	t := &Template[T]{parseFn: parse, formatFn: format, pattern: pattern, cells: parsePattern(pattern)}
	t.Init(t, id, label)
	return t
}

// Placeholder is shown in empty slots, character by character, e.g.
// "hh:mm"; its length should match the pattern. Without it "_" is shown.
func (t *Template[T]) Placeholder(s fmt.Stringer) *Template[T] { t.placeholder = s; return t }

// Pad lets runs of digits between literals be typed short: they count as
// right-aligned and zero-filled, are filled when focus leaves, and their
// leading zeros are drawn muted. The time presets use it.
func (t *Template[T]) Pad() *Template[T] { t.padded = true; return t }

// PadBlank is [Template.Pad], but draws the filling zeros as spaces, so
// "10.0.0.1" shows as " 10.  0.  0.  1". The value keeps the zeros. The
// IPv4 preset uses it.
func (t *Template[T]) PadBlank() *Template[T] { t.padded, t.blank = true, true; return t }

// NewMask is a template whose value is the filled text, literals included,
// or "" while it is empty.
func NewMask(id string, label fmt.Stringer, pattern string) *Template[string] {
	return NewTemplate(id, label, pattern, func(s string) (string, error) { return s, nil }, func(s string) string { return s })
}

func parsePattern(p string) []cell {
	var cells []cell
	escaped := false
	for _, r := range p {
		switch {
		case escaped:
			cells = append(cells, cell{lit: r})
			escaped = false
		case r == '\\':
			escaped = true
		case strings.ContainsRune("dax*h", r):
			cells = append(cells, cell{kind: r})
		default:
			cells = append(cells, cell{lit: r})
		}
	}
	return cells
}

const hexDigits = "0123456789abcdefABCDEF"

func accepts(kind, r rune) bool {
	switch kind {
	case 'd':
		return r >= '0' && r <= '9'
	case 'a':
		return unicode.IsLetter(r)
	case 'x':
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	case 'h':
		return strings.ContainsRune(hexDigits, r)
	case '*':
		return unicode.IsPrint(r)
	}
	return false
}

// Pattern returns the pattern the template was made with.
func (t *Template[T]) Pattern() string { return t.pattern }

// Text is the filled text, literals included, with "_" for empty slots.
// With Pad, short runs of digits are filled with zeros.
func (t *Template[T]) Text() string { return cellText(t.view()) }

// view is the cells as they count: with Pad, short runs padded.
func (t *Template[T]) view() []cell {
	if !t.padded {
		return t.cells
	}
	cells := slices.Clone(t.cells)
	padAll(cells)
	return cells
}

func cellText(cells []cell) string {
	var b strings.Builder
	for _, c := range cells {
		switch {
		case !c.slot():
			b.WriteRune(c.lit)
		case !c.filled():
			b.WriteRune('_')
		default:
			b.WriteRune(c.val)
		}
	}
	return b.String()
}

func (t *Template[T]) filledSlots() (n, slots int) {
	for _, c := range t.view() {
		if c.slot() {
			slots++
			if c.filled() {
				n++
			}
		}
	}
	return n, slots
}

func (t *Template[T]) Empty() bool { n, _ := t.filledSlots(); return n == 0 }

func (t *Template[T]) complete() bool { n, slots := t.filledSlots(); return n == slots }

func (t *Template[T]) parse() (T, error) {
	var zero T
	switch {
	case t.Empty():
		return zero, nil
	case !t.complete():
		return zero, ErrIncomplete
	}
	return parseShown(t.Text(), t.parseFn)
}

// Value is the parsed value; zero while the template is empty, incomplete
// or invalid (see Check).
func (t *Template[T]) Value() any { v, _ := t.parse(); return v }

func (t *Template[T]) Check() error { _, err := t.parse(); return err }

// SetValue fills the template from a T, or from text in the pattern's
// layout. A zero T clears it.
func (t *Template[T]) SetValue(v any) {
	var s string
	switch x := v.(type) {
	case T:
		if !isZero(x) {
			s = t.formatFn(x)
		}
	case string:
		s = x
	default:
		return
	}
	t.clear()
	for _, r := range s {
		t.put(r)
	}
	t.cursor = t.nextSlot(0)
}

func (t *Template[T]) clear() {
	for i := range t.cells {
		t.cells[i].val = 0
	}
	t.cursor = t.nextSlot(0)
}

func (t *Template[T]) Reset()          { t.clear() }
func (t *Template[T]) Focusable() bool { return !t.Disabled }

func (t *Template[T]) NaturalWidth() int {
	return max(t.LabelWidth(), len(templatePrompt)+len(t.cells)+1)
}

// nextSlot is the first slot at or after i, or len(cells).
func (t *Template[T]) nextSlot(i int) int {
	if j := slices.IndexFunc(t.cells[i:], cell.slot); j >= 0 {
		return i + j
	}
	return len(t.cells)
}

// prevSlot is the last slot before i, or -1.
func (t *Template[T]) prevSlot(i int) int {
	for i--; i >= 0; i-- {
		if t.cells[i].slot() {
			return i
		}
	}
	return -1
}

// put types r at the cursor: into the slot if it fits, or past the next
// literal r. It reports whether r was used.
func (t *Template[T]) put(r rune) bool {
	if t.cursor < len(t.cells) && accepts(t.cells[t.cursor].kind, r) {
		t.cells[t.cursor].val = r
		t.cursor = t.nextSlot(t.cursor + 1)
		return true
	}
	isLit := func(c cell) bool { return !c.slot() && c.lit == r }
	// the literal was skipped already, e.g. "-" in "2026-12"
	for j := t.cursor - 1; j >= 0 && !t.cells[j].slot(); j-- {
		if isLit(t.cells[j]) {
			return true
		}
	}
	if j := slices.IndexFunc(t.cells[t.cursor:], isLit); j >= 0 {
		j += t.cursor
		padRun(t.cells, j)
		t.cursor = t.nextSlot(j + 1)
		return true
	}
	return false
}

// runStart is where the run of digits ending before j starts, or -1 when
// the run does not start at a literal or the beginning.
func runStart(cells []cell, j int) int {
	start := j
	for start > 0 && cells[start-1].kind == 'd' {
		start--
	}
	if start > 0 && cells[start-1].slot() {
		return -1
	}
	return start
}

// runEnds yields the end of every run of digits: each literal and the end
// of the cells.
func runEnds(cells []cell) iter.Seq[int] {
	return func(yield func(int) bool) {
		for j, c := range cells {
			if !c.slot() && !yield(j) {
				return
			}
		}
		yield(len(cells))
	}
}

// padAll pads every run of digits that ends at a literal or the end.
func padAll(cells []cell) {
	for j := range runEnds(cells) {
		padRun(cells, j)
	}
}

// padRun right-aligns a partly typed run of digits before the literal at j
// and fills it with zeros, so "9:" becomes "09:" and "_5" "05". A run with
// a gap between its digits stays as it is.
func padRun(cells []cell, j int) {
	start := runStart(cells, j)
	if start < 0 {
		return
	}
	run := cells[start:j]
	first := slices.IndexFunc(run, cell.filled)
	if first < 0 {
		return
	}
	digits := run[first:]
	if end := slices.IndexFunc(digits, func(c cell) bool { return !c.filled() }); end >= 0 {
		if slices.ContainsFunc(digits[end:], cell.filled) {
			return
		}
		digits = digits[:end]
	}
	shift := len(run) - len(digits)
	copy(run[shift:], digits)
	for i := range shift {
		run[i].val = '0'
	}
}

// shown is the cells as drawn: as typed while focused, padded otherwise.
func (t *Template[T]) shown(focused bool) []cell {
	if !t.padded || focused {
		return t.cells
	}
	cells := slices.Clone(t.cells)
	padAll(cells)
	return cells
}

// partly reports whether slot i is in a run of digits that has some digits.
func partly(cells []cell, i int) bool {
	if cells[i].kind != 'd' {
		return false
	}
	for j := i; j >= 0 && cells[j].kind == 'd'; j-- {
		if cells[j].filled() {
			return true
		}
	}
	for j := i; j < len(cells) && cells[j].kind == 'd'; j++ {
		if cells[j].filled() {
			return true
		}
	}
	return false
}

// typed applies text from typing or a paste and reports a change.
func (t *Template[T]) typed(c *kit.Ctx, text string) tea.Cmd {
	before := cellText(t.cells)
	for _, r := range text {
		t.put(r)
	}
	if cellText(t.cells) != before {
		return Changed(c)
	}
	return nil
}

func (t *Template[T]) Bindings(c *kit.Ctx) []kit.Binding {
	left := func(c *kit.Ctx) tea.Cmd {
		if p := t.prevSlot(t.cursor); p >= 0 {
			t.cursor = p
			return nil
		}
		return Act(c, Prev)
	}
	right := func(c *kit.Ctx) tea.Cmd {
		if t.cursor < len(t.cells) {
			t.cursor = t.nextSlot(t.cursor + 1)
			return nil
		}
		return Act(c, Next)
	}
	return []kit.Binding{
		nav(keys.NextEnter(), Next, false),
		nav(keys.DownArrow(), Next, true),
		nav(keys.UpArrow(), Prev, true),
		{Key: keys.LeftArrow(), Do: left, Hidden: true},
		{Key: keys.RightArrow(), Do: right, Hidden: true},
	}
}

var (
	templateBackspace = key.NewBinding(key.WithKeys("backspace"))
	templateDelete    = key.NewBinding(key.WithKeys("delete", "ctrl+d"))
	templateHome      = key.NewBinding(key.WithKeys("home", "ctrl+a"))
	templateEnd       = key.NewBinding(key.WithKeys("end", "ctrl+e"))
	templateClear     = key.NewBinding(key.WithKeys("ctrl+u"))
)

// HandleKey takes printable text, also characters no slot accepts, so they
// never reach outer bindings, and the editing keys.
func (t *Template[T]) HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd) {
	switch {
	case edits(k, nil):
		return true, t.typed(c, k.Text)
	case key.Matches(k, templateBackspace):
		if p := t.prevSlot(t.cursor); p >= 0 {
			t.cursor = p
			return true, t.erase(c, p)
		}
	case key.Matches(k, templateDelete):
		return true, t.erase(c, t.cursor)
	case key.Matches(k, templateHome):
		t.cursor = t.nextSlot(0)
	case key.Matches(k, templateEnd):
		t.toEnd()
	case key.Matches(k, templateClear):
		if !t.Empty() {
			t.clear()
			return true, Changed(c)
		}
	default:
		return false, nil
	}
	return true, nil
}

func (t *Template[T]) erase(c *kit.Ctx, i int) tea.Cmd {
	if i < 0 || i >= len(t.cells) || !t.cells[i].filled() {
		return nil
	}
	t.cells[i].val = 0
	return Changed(c)
}

// toEnd puts the cursor after the last filled slot.
func (t *Template[T]) toEnd() {
	t.cursor = t.nextSlot(0)
	for i, cl := range t.cells {
		if cl.filled() {
			t.cursor = t.nextSlot(i + 1)
		}
	}
}

func (t *Template[T]) Focused(*kit.Ctx) {}

// Blurred fills short runs of digits with Pad; the cursor moves past them,
// so typing on later does not land in the filling zeros.
func (t *Template[T]) Blurred(*kit.Ctx) {
	if t.padded {
		padAll(t.cells)
		t.toEnd()
	}
}

// filler reports a leading zero of a run of digits that Pad draws muted.
func (t *Template[T]) filler(cells []cell, i int) bool {
	if !t.padded || cells[i].val != '0' || i+1 >= len(cells) || cells[i+1].kind != 'd' {
		return false
	}
	for j := i - 1; j >= 0 && cells[j].kind == 'd'; j-- {
		if cells[j].val != '0' {
			return false
		}
	}
	return true
}

// Handle takes pastes.
func (t *Template[T]) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	if p, ok := msg.(tea.PasteMsg); ok {
		return t.typed(c, p.Content)
	}
	return nil
}

func (t *Template[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) || ev.Y != t.Top() {
		return false, nil
	}
	i := min(max(0, ev.X-len(templatePrompt)), len(t.cells))
	if p := t.nextSlot(i); p < len(t.cells) || i >= len(t.cells) {
		t.cursor = p
	}
	return true, nil
}

func (t *Template[T]) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	focused := c.Focused()
	text, prompt := st.Muted, st.Muted
	if focused {
		text, prompt = st.Text, st.SelectedParent
	}
	cells := t.shown(focused)
	ph := t.placeholderRunes()
	empty := t.Empty()
	var b strings.Builder
	b.WriteString(prompt.Render(templatePrompt))
	for i := range cells {
		r, muted := t.glyph(cells, i, ph, empty, focused)
		style := text
		if muted {
			style = st.Muted
		}
		if focused && i == t.cursor {
			style = style.Reverse(true)
		}
		b.WriteString(style.Render(string(r)))
	}
	if focused && t.cursor >= len(t.cells) {
		b.WriteString(lipgloss.NewStyle().Reverse(true).Render(" "))
	}
	return t.Frame(c, w, ansi.Truncate(b.String(), w, "…"))
}

// placeholderRunes is the placeholder per cell, or nil when its length does
// not match the pattern.
func (t *Template[T]) placeholderRunes() []rune {
	if ph := []rune(str(t.placeholder)); len(ph) == len(t.cells) {
		return ph
	}
	return nil
}

// glyph is the rune drawn for cell i and whether it is drawn muted.
func (t *Template[T]) glyph(cells []cell, i int, ph []rune, empty, focused bool) (r rune, muted bool) {
	cl := cells[i]
	switch {
	case !cl.slot():
		return cl.lit, empty
	case !cl.filled() && ph != nil && (!t.padded || !partly(cells, i)):
		return ph[i], true
	case !cl.filled():
		return '_', true
	case focused || !t.filler(cells, i):
		return cl.val, false
	case t.blank:
		return ' ', false
	}
	return cl.val, true
}
