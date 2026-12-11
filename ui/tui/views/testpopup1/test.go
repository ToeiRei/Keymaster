// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package testpopup1

import (
	"github.com/charmbracelet/bubbles/help"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/form"
	formelement "github.com/toeirei/keymaster/v2/ui/tui/helpers/form/element"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/popup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
)

type formData struct {
	Firstname string `mapstructure:"firstname"`
	Lastname  string `mapstructure:"lastname"`
}

type Model struct {
	form form.Form[formData]
}

func New() *Model {
	return &Model{
		form: form.New(
			form.WithRowItem[formData]("firstname", formelement.NewText(i18n.Text("Vorname"), i18n.Text("Max"))),
			form.WithRowItem[formData]("lastname", formelement.NewText(i18n.Text("Nachname"), i18n.Text("Mustermann"))),
			form.WithRow(
				form.WithItem[formData]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"), formelement.WithButtonActionCancel())),
				form.WithItem[formData]("_submit", formelement.NewButton(i18n.Text("deploy.op_submit"), formelement.WithButtonActionSubmit())),
			),
			form.WithOnSubmit(func(result formData, err error) (tea.Cmd, bool) {
				return tea.Sequence(
					popup.Close(),
					util.TeaMsgToCmd(result),
				), true
			}),
			form.WithOnCancel[formData](func() tea.Cmd {
				return popup.Close()
			}),
		),
	}
}

func (m *Model) Init() tea.Cmd {
	return m.form.Init()
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	return m.form.Update(msg)
}

func (m Model) View() string {
	// TODO only for testing... size of form needs to be made non greedy
	return lipgloss.NewStyle().MaxWidth(40).Render(m.form.View())
	// return m.form.View()
}

func (m *Model) Focus(parentKeyMap help.KeyMap) tea.Cmd {
	return m.form.Focus(parentKeyMap)
}
func (m *Model) Blur() {
	m.form.Blur()
}

// *[Model] implements [util.Model]
var _ util.Model = (*Model)(nil)
