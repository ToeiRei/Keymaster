// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package router

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
)

func (m *Model) activeModelGet() *util.Model {
	return m.modelStack[len(m.modelStack)-1]
}

func (m *Model) activeModelSet(model *util.Model) {
	m.modelStack[len(m.modelStack)-1] = model
}

func (m *Model) activeModelPop() *util.Model {
	model := m.activeModelGet()
	m.modelStack = m.modelStack[:len(m.modelStack)-1]
	return model
}

func (m *Model) activeModelUpdate(msg tea.Msg) tea.Cmd {
	return (*m.activeModelGet()).Update(msg)
}

func (m *Model) activeModelReinit() tea.Cmd {
	return tea.Sequence(
		m.activeModelUpdate(tea.WindowSizeMsg(m.size)),
		(*m.activeModelGet()).Focus(m.parentKeyMap),
	)
}

func (m *Model) activeModelInit() tea.Cmd {
	return tea.Sequence(
		(*m.activeModelGet()).Init(),
		m.activeModelUpdate(InitMsg{RouterControll: Controll{rid: m.id}}),
		m.activeModelUpdate(tea.WindowSizeMsg(m.size)),
		(*m.activeModelGet()).Focus(m.parentKeyMap),
	)
}
