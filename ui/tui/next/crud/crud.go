// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package crud is a list page with create, edit, duplicate and delete for one
// kind of record, built on the kit form and popups.
package crud

import (
	"context"
	"errors"
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/next/popups/choice"
	"github.com/toeirei/keymaster/ui/tui/next/popups/message"
)

// Action is an extra list key; with a Label it is also a toolbar button.
// selected is nil when the list is empty.
type Action[R any] struct {
	Key   key.Binding
	Label fmt.Stringer
	Do    func(c *kit.Ctx, selected *R) tea.Cmd
}

// Config describes the records. R is the record, C the create form data and
// U the update form data (structs with "form" tags or string keyed maps).
// Create, Update and Delete may be nil to leave the operation out.
type Config[R, C, U any, ID comparable] struct {
	Singular, Plural fmt.Stringer

	ID     func(R) ID
	List   func(ctx context.Context) ([]R, error)
	Create func(ctx context.Context, data C) (R, error)
	Update func(ctx context.Context, id ID, data U) (R, error)
	Delete func(ctx context.Context, id ID) error

	Columns    []widget.Column[R]
	CreateRows func() []form.Part
	UpdateRows func() []form.Part
	ToUpdate   func(R) U

	// Preset fills a new create form; nil starts empty.
	Preset func() C
	// Duplicate, when set, opens the create form from the selected record.
	Duplicate func(R) C
	Actions   []Action[R]
	// Search adds a search field matching the column texts (key /).
	Search  bool
	Filters []Filter[R]
	// ReloadAfterChange reloads the list after a change instead of patching it.
	ReloadAfterChange bool
}

// DiscardGuard asks before a form throws away changes. Keeping the changes is
// the harmless answer and the click-outside action; discarding never is.
func DiscardGuard(c *kit.Ctx, discard func() tea.Cmd) tea.Cmd {
	choice.Open(c, i18n.Text("crud.discard_guard_question"),
		keep(),
		choice.Choice{Label: i18n.Text("crud.btn_discard"), Do: discard},
	)
	return nil
}

// keep is the harmless cancel answer of a confirmation.
func keep() choice.Choice {
	return choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, ClickOutside: true}
}

// failed reports err in a message popup; cancellation is not an error.
func failed(c *kit.Ctx, err error, text string, args ...any) tea.Cmd {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	message.Open(c, message.Error, i18n.Text(text, append(args, err.Error())...), nil)
	return nil
}
