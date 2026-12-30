// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"fmt"
	"slices"
	"strconv"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
)

// target is what an action needs selected.
type target int

const (
	always target = iota
	one
	many
)

// Action is a list operation: a key and, with a label, a button in the
// action row. It is offered only while its records are selected.
type Action[R any] struct {
	key    key.Binding
	label  fmt.Stringer
	target target
	do     func(c *kit.Ctx, rs []R) tea.Cmd
	// menu puts the action into the action menu instead of the action row
	menu bool
}

// One acts on one record: the only checked one, else the one under the
// cursor. It is off while several are checked. label may be nil (key only).
func One[R any](label fmt.Stringer, k key.Binding, do func(c *kit.Ctx, r R) tea.Cmd) Action[R] {
	return Action[R]{k, label, one, func(c *kit.Ctx, rs []R) tea.Cmd { return do(c, rs[0]) }, false}
}

// Many acts on the checked records, else on the cursor row: its record or
// all records of a group.
func Many[R any](label fmt.Stringer, k key.Binding, do func(c *kit.Ctx, rs []R) tea.Cmd) Action[R] {
	return Action[R]{k, label, many, do, false}
}

// Always needs no record.
func Always[R any](label fmt.Stringer, k key.Binding, do func(c *kit.Ctx) tea.Cmd) Action[R] {
	return Action[R]{k, label, always, func(c *kit.Ctx, _ []R) tea.Cmd { return do(c) }, false}
}

// targets returns the records an action of kind t acts on; false when the
// selection does not fit.
func (l *List[R, ID]) targets(t target) ([]R, bool) {
	if l.toggleOn != nil {
		// the checks are a flag, not a selection
		switch t {
		case one:
			r, ok := l.table.Current()
			return []R{r}, ok
		case many:
			rs := l.table.CurrentItems()
			return rs, len(rs) > 0
		}
		return nil, true
	}
	switch t {
	case one:
		switch n := l.table.CheckedCount(); {
		case n == 1:
			return l.table.Checked(), true
		case n > 1:
			return nil, false
		}
		r, ok := l.table.Current()
		return []R{r}, ok
	case many:
		rs := l.table.Checked()
		if len(rs) == 0 {
			rs = l.table.CurrentItems()
		}
		return rs, len(rs) > 0
	}
	return nil, true
}

func (l *List[R, ID]) enabled(a Action[R]) bool {
	_, ok := l.targets(a.target)
	return ok
}

func (l *List[R, ID]) run(a Action[R]) func(c *kit.Ctx) tea.Cmd {
	return func(c *kit.Ctx) tea.Cmd {
		rs, ok := l.targets(a.target)
		if !ok {
			return nil
		}
		return a.do(c, rs)
	}
}

func (l *List[R, ID]) buildOps() []Action[R] {
	var ops []Action[R]
	if l.creator != nil {
		ops = append(ops, Always[R](i18n.Text("crud.btn_create"), keys.Create(), func(c *kit.Ctx) tea.Cmd {
			return l.creator.open(c, l.host(l.created), nil)
		}))
	}
	if l.open != nil {
		ops = append(ops, One(i18n.Text("crud.btn_open"), keys.Open(), l.open))
	}
	if l.updater != nil {
		edit := keys.Edit()
		if l.open != nil {
			// enter opens
			edit = key.NewBinding(key.WithKeys("e"), key.WithHelp("e", edit.Help().Desc))
		}
		ops = append(ops, One(i18n.Text("crud.btn_edit"), edit, func(c *kit.Ctx, r R) tea.Cmd {
			return l.updater.open(c, l.host(l.updated), r, l.id(r))
		}))
	}
	if l.creator != nil && l.creator.duplicates() {
		ops = append(ops, One(i18n.Text("crud.btn_duplicate"), keys.Duplicate(), func(c *kit.Ctx, r R) tea.Cmd {
			return l.creator.open(c, l.host(l.created), &r)
		}))
	}
	if l.del != nil || l.delMany != nil {
		ops = append(ops, Many(i18n.Text("crud.delete"), keys.Delete(), l.confirmDelete))
	}
	if !l.local {
		ops = append(ops, Always[R](nil, keys.Reload(), func(*kit.Ctx) tea.Cmd { return l.Reload() }))
	}
	if l.hasView() {
		ops = append(ops, Always[R](nil, keys.Options(), l.openView))
	}
	ops = append(ops, l.actions...)
	if slices.ContainsFunc(ops, func(a Action[R]) bool { return a.menu }) {
		ops = append(ops, Always[R](i18n.Text("crud.btn_menu"), keys.Menu(), l.openMenu))
	}
	return ops
}

// menuItem is a menu action and its number, its place among all menu actions.
type menuItem[R any] struct {
	n int
	a Action[R]
}

// openMenu lists the menu actions the selection allows; picking one runs it.
// An action keeps its number while others are off, so its digit stays the same.
func (l *List[R, ID]) openMenu(c *kit.Ctx) tea.Cmd {
	var items []menuItem[R]
	n := 0
	for _, a := range l.ops {
		if !a.menu || a.label == nil {
			continue
		}
		n++
		if l.enabled(a) {
			items = append(items, menuItem[R]{n, a})
		}
	}
	if len(items) == 0 {
		message.Open(c, message.Info, i18n.Text("crud.menu_empty"), nil)
		return nil
	}
	// the first nine are numbered; their digit picks them
	idx := make([]int, len(items))
	var digits []key.Binding
	for i, it := range items {
		idx[i] = i
		if it.n <= 9 {
			digits = append(digits, key.NewBinding(key.WithKeys(strconv.Itoa(it.n))))
		}
	}
	label := func(i int) string {
		if it := items[i]; it.n <= 9 {
			return strconv.Itoa(it.n) + "  " + it.a.label.String()
		}
		return "   " + items[i].a.label.String()
	}
	choose.New(i18n.Text("crud.menu_title"), idx, label).
		Shortcuts(digits...).
		Open(c, func(i int) tea.Cmd { return l.run(items[i].a)(c) })
	return nil
}
