// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package progresspopup

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/form"
	formelement "github.com/toeirei/keymaster/v2/ui/tui/helpers/form/element"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/popup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
)

type progressMode int

const (
	Spinner progressMode = iota
	Bar
)

type progressId uint32

var progressIdCounter atomic.Uint32

type Model struct {
	id        progressId
	title     fmt.Stringer
	status    fmt.Stringer
	mode      progressMode
	ctx       context.Context
	ctxCancel context.CancelFunc

	size         util.Size
	progress     float64
	progressChan ProgressChan

	spinnerModel spinner.Model
	barModel     progress.Model
	formModel    *form.Form[struct{}]
}

type Progress struct {
	Progress float64
	Status   fmt.Stringer
}

// This channel is for reporting progress to the Progress-Popup-Listener. Do not close the channel, as this will be done by the Progress Popup after returning!
type ProgressChan = chan Progress

type ProgressOption func(m *Model)

func WithCancel() ProgressOption {
	return func(m *Model) { m.ctx, m.ctxCancel = context.WithCancel(m.ctx) }
}

// overrides default context and all previos cancel settings
func WithContext(ctx context.Context) ProgressOption {
	return func(m *Model) { m.ctx, m.ctxCancel = ctx, nil }
}

// WithCancelFunc wires the popup's Cancel button to a caller-owned cancel
// function without deriving a new context (unlike [WithCancel]). Use it
// together with [WithContext] so that a caller which owns the operation's
// context can share the same cancel across reopened progress popups.
func WithCancelFunc(cancel context.CancelFunc) ProgressOption {
	return func(m *Model) { m.ctxCancel = cancel }
}

func Open(mode progressMode, title fmt.Stringer, fn func(ctx context.Context, pc ProgressChan) tea.Cmd, opts ...ProgressOption) tea.Cmd {
	id := progressId(progressIdCounter.Add(1))
	progressChan := make(ProgressChan)
	model := &Model{
		id:           id,
		title:        title,
		mode:         mode,
		ctx:          context.Background(),
		ctxCancel:    nil,
		progressChan: progressChan,
	}

	switch mode {
	case Spinner:
		model.spinnerModel = spinner.New(spinner.WithSpinner(spinner.Points))
	case Bar:
		model.barModel = progress.New(progress.WithoutPercentage())
	}

	for _, opt := range opts {
		opt(model)
	}

	return tea.Sequence(
		popup.Open(util.ModelPointer(model)),
		func() tea.Msg { return progressMsgDone{model.id, fn(model.ctx, model.progressChan)} },
	)
}

func (m *Model) Init() tea.Cmd {
	var subModelCmd tea.Cmd
	switch m.mode {
	case Spinner:
		subModelCmd = m.spinnerModel.Tick
	case Bar:
		subModelCmd = m.barModel.Init()
	}

	var formOpts []form.FormOpt[struct{}]
	if m.ctxCancel != nil {
		formOpts = append(formOpts, form.WithRowItem[struct{}]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"),
			formelement.WithButtonActionCancel(),
			formelement.WithButtonGlobalKeyBindings(keys.Cancel()),
		)))
	}

	m.formModel = new(form.New(
		append([]form.FormOpt[struct{}]{
			form.WithDefaultRowAlign[struct{}](form.Center),
			form.WithOnCancel[struct{}](func() tea.Cmd {
				m.ctxCancel()
				return nil
			}),
		}, formOpts...)...,
	))

	return tea.Sequence(
		tea.Batch(subModelCmd, m.formModel.Init()),
		m.ListenProgressCmd,
	)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if m.size.UpdateFromMsg(msg) {
		m.barModel.Width = util.Clamp(20, m.size.Width/2, m.size.Width)
		return m.formModel.Update(util.Size{Width: m.size.Width, Height: 3}.ToMsg())
	}

	if msg, ok := msg.(progressMsg); ok && msg.id() == m.id {
		switch msg := msg.(type) {
		case progressMsgProgress:
			m.progress = msg.progress
			m.status = msg.status

			return m.ListenProgressCmd

		case progressMsgDone:
			close(m.progressChan)
			return tea.Sequence(
				popup.Close(),
				msg.cmd,
			)
		}
	}

	cmd := m.formModel.Update(msg)

	if m.mode == Spinner {
		cmd = tea.Batch(cmd, util.UpdateTeaModelInplace(msg, &m.spinnerModel))
	}

	return cmd
}

func (m *Model) ListenProgressCmd() tea.Msg {
	if progress, ok := <-m.progressChan; ok {
		return progressMsgProgress{m.id, progress.Progress, progress.Status}
	}
	return nil
}

func (m Model) View() string {
	blocks := make([]string, 0, 4)

	switch m.mode {
	case Spinner:
		blocks = append(blocks, m.spinnerModel.View()+" "+lipgloss.NewStyle().Bold(true).Render(m.title.String()))
	case Bar:
		if m.title != nil {
			blocks = append(blocks, lipgloss.NewStyle().Bold(true).Render(m.title.String()))
		}
		blocks = append(blocks, m.barModel.ViewAs(m.progress))
	}

	formView := m.formModel.ViewLazy()
	if m.status != nil {
		status := m.status.String()
		if m.size.Height > 0 {
			available := m.size.Height
			for _, block := range blocks {
				available -= lipgloss.Height(block)
			}
			if formView != "" {
				available -= lipgloss.Height(formView)
			}
			if available <= 0 {
				status = ""
			} else if lines := strings.Split(status, "\n"); len(lines) > available {
				status = strings.Join(append(lines[:available-1], "..."), "\n")
			}
		}
		if status != "" {
			blocks = append(blocks, lipgloss.NewStyle().Italic(true).Render(status))
		}
	}

	if formView != "" {
		blocks = append(blocks, formView)
	}

	return lipgloss.JoinVertical(lipgloss.Center, blocks...)
}

func (m *Model) Focus(parentKeyMap help.KeyMap) tea.Cmd {
	return m.formModel.Focus(parentKeyMap)
}

func (m *Model) Blur() { m.formModel.Blur() }

// *[Model] implements [util.Model]
var _ util.Model = (*Model)(nil)
