// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package choicepopup

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/form"
	formelement "github.com/toeirei/keymaster/v2/ui/tui/helpers/form/element"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/popup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/formpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
)

type Choice struct {
	Name        fmt.Stringer
	Cmd         tea.Cmd
	KeyBindings keys.KeyBindingList
}
type Choices []Choice

func Open(question fmt.Stringer, choices Choices) tea.Cmd {
	return popup.Open(util.ModelPointer(New(question, choices)))
}

func New(question fmt.Stringer, choices Choices) *formpopup.Form[struct{}] {
	// One button per row so long labels and many choices never overlap.
	opts := []form.FormOpt[struct{}]{
		form.WithRowItem[struct{}]("choice_label", formelement.NewLabel(question)),
		form.WithDefaultRowAlign[struct{}](form.Center),
	}
	for i, choice := range choices {
		opts = append(opts, form.WithRowItem[struct{}]("choice_"+fmt.Sprint(i), formelement.NewButton(
			choice.Name,
			formelement.WithButtonAction(func() (tea.Cmd, form.Action) {
				return tea.Sequence(popup.Close(), choice.Cmd), form.ActionNone
			}),
			formelement.WithButtonGlobalKeyBindings(choice.KeyBindings...),
		)))
	}

	return formpopup.New(form.New(opts...))
}
