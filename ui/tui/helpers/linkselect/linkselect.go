// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package linkselect provides a checkbox popup for editing one side of the
// account <-> public key links in a single step.
package linkselect

import (
	"context"
	"fmt"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/form"
	formelement "github.com/toeirei/keymaster/v2/ui/tui/helpers/form/element"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/formpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/progresspopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
)

// Option is one checkbox: a record on the other side of the link.
type Option struct {
	ID     int
	Label  string
	Linked bool
}

// Loader returns every selectable record together with its current link state.
type Loader func(ctx context.Context) ([]Option, error)

// Applier persists the difference: IDs to link and IDs to unlink. It should be
// atomic, as the popup reports a single success or failure.
type Applier func(ctx context.Context, add, remove []int) error

type selection = map[string]bool

func rowId(i int) string { return "opt_" + strconv.Itoa(i) }

// Open loads the options and shows them as checkboxes. Saving applies only the
// changes, so existing links (and their expiry) stay untouched. done runs after
// the user has dismissed the result, so callers can reload their views.
func Open(title, intro fmt.Stringer, load Loader, apply Applier, done tea.Cmd) tea.Cmd {
	return progresspopup.Open(
		progresspopup.Spinner,
		i18n.Text("link_select.loading"),
		func(ctx context.Context, _ progresspopup.ProgressChan) tea.Cmd {
			options, err := load(ctx)
			if err != nil {
				return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "link_select.load_failed"), nil)
			}
			if len(options) == 0 {
				return messagepopup.Open(messagepopup.Info, i18n.Text("link_select.none"), nil)
			}
			return formpopup.Open(buildForm(title, intro, options, apply, done))
		},
		progresspopup.WithCancel(),
	)
}

func buildForm(title, intro fmt.Stringer, options []Option, apply Applier, done tea.Cmd) form.Form[selection] {
	initial := selection{}
	opts := []form.FormOpt[selection]{
		form.WithRowItem[selection]("_title", formelement.NewLabel(title)),
		form.WithRowItem[selection]("_intro", formelement.NewLabel(intro)),
	}
	for i, option := range options {
		opts = append(opts, form.WithRowItem[selection](rowId(i), formelement.NewCheckbox(i18n.RawText(option.Label))))
		initial[rowId(i)] = option.Linked
	}

	opts = append(opts,
		form.WithRow(
			form.WithItem[selection]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"),
				formelement.WithButtonActionCancel(),
				formelement.WithButtonGlobalKeyBindings(keys.Cancel()),
			)),
			form.WithItem[selection]("_save", formelement.NewButton(i18n.Text("link_select.btn_save"), formelement.WithButtonActionSubmit())),
		),
		form.WithInitialData(initial),
		form.WithOnSubmit(func(in selection, err error) (tea.Cmd, bool) {
			if err != nil {
				return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "link_select.save_failed"), nil), false
			}
			add, remove := Diff(options, in)
			if len(add) == 0 && len(remove) == 0 {
				return nil, true
			}
			return save(apply, add, remove, done), true
		}),
	)
	return form.New(opts...)
}

// Diff compares the submitted checkbox state with the loaded options.
func Diff(options []Option, in map[string]bool) (add, remove []int) {
	for i, option := range options {
		switch checked := in[rowId(i)]; {
		case checked && !option.Linked:
			add = append(add, option.ID)
		case !checked && option.Linked:
			remove = append(remove, option.ID)
		}
	}
	return add, remove
}

func save(apply Applier, add, remove []int, done tea.Cmd) tea.Cmd {
	return progresspopup.Open(
		progresspopup.Spinner,
		i18n.Text("link_select.saving"),
		func(ctx context.Context, _ progresspopup.ProgressChan) tea.Cmd {
			if err := apply(ctx, add, remove); err != nil {
				return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "link_select.save_failed"), done)
			}
			return messagepopup.Open(messagepopup.Success, i18n.Text("link_select.saved", len(add), len(remove)), done)
		},
	)
}
