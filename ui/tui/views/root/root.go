// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package root

import (
	"fmt"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/tui/components/header"
	"github.com/toeirei/keymaster/v2/ui/tui/components/stack"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/popup"
	windowtitle "github.com/toeirei/keymaster/v2/ui/tui/helpers/title"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/views/content"
	"github.com/toeirei/keymaster/v2/ui/tui/views/footer"
)

const title string = "Keymaster"

type Model struct {
	stack        *stack.Model
	footer       *util.Model
	titleHandler *windowtitle.TitleHandler
}

// New creates the root view; test enables the developer "Test" menu and
// the callbacks persist settings (nil skips saving).
func New(c client.Client, test bool, version, databaseType string, dashboardFilter client.AuditFilter, saveFilter func(client.AuditFilter) error, saveLanguage func(code string) error) *Model {
	headerPtr := util.ModelPointer(header.New())
	footerPtr := util.ModelPointer(footer.New(&BaseKeyMap))

	return &Model{
		stack: stack.New(
			stack.WithOrientation(stack.Vertical),
			stack.WithItem(headerPtr, header.SizeConfig),
			stack.WithFocusNext(),
			stack.WithItem(
				util.ModelPointer(popup.NewInjector(
					util.ModelPointer(content.New(c, test, version, databaseType, dashboardFilter, saveFilter, saveLanguage)),
				)),
				stack.VariableSize(1)),
			stack.WithItem(footerPtr, footer.SizeConfig),
		),
		footer:       footerPtr,
		titleHandler: windowtitle.NewHandler(fmt.Sprintf("%s %s", title, buildvars.Version), " | "),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Sequence(
		m.titleHandler.Init(),
		m.stack.Init(),
		m.stack.Focus(util.EmptyKeyMap{}),
	)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// handle keys messages
	if msg, ok := msg.(tea.KeyMsg); ok {
		switch {
		case key.Matches(msg, BaseKeyMap.Help):
			util.BorrowModelFunc(m.footer, func(_footer *footer.Model) {
				_footer.ToggleExpanded()
			})
		}

		return m, m.stack.Update(msg)
	}

	// handle window title messages
	if cmd := m.titleHandler.Handle(msg); cmd != nil {
		return m, cmd
	}

	// handle other messages
	return m, m.stack.Update(msg)
}

func (m Model) View() string {
	return m.stack.View()
}

// *[Model] implements [util.Model]
var _ tea.Model = (*Model)(nil)
