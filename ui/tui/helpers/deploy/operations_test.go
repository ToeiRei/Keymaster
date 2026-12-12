// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/help"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/popup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
)

type testBackground struct{}

func (*testBackground) Init() tea.Cmd             { return nil }
func (*testBackground) Update(tea.Msg) tea.Cmd    { return nil }
func (*testBackground) View() string              { return strings.Repeat(" ", 80) + "\n" + strings.Repeat(" ", 80) }
func (*testBackground) Focus(help.KeyMap) tea.Cmd { return nil }
func (*testBackground) Blur()                     {}

type testViewRequest chan string

type testOperationUI struct {
	injector *popup.Injector
	start    tea.Cmd
}

func (m *testOperationUI) Init() tea.Cmd {
	m.injector.Init()
	m.injector.Focus(util.EmptyKeyMap{})
	return m.start
}

func (m *testOperationUI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if ch, ok := msg.(testViewRequest); ok {
		ch <- m.injector.View()
		return m, nil
	}
	return m, m.injector.Update(msg)
}

func (m *testOperationUI) View() string { return m.injector.View() }

func TestInteractiveOperationProgressAndCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started := make(chan struct{})
	stopped := make(chan error, 1)
	start := func(ctx context.Context, _ client.UserRequester, progress chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		progress <- client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{
			ids[0]: {ProgressAccount: client.ProgressAccount{Progress: 0.5, Status: i18n.RawText("working")}},
		}}
		close(started)
		<-ctx.Done()
		stopped <- ctx.Err()
		return ctx.Err()
	}
	model := &testOperationUI{
		injector: popup.NewInjector(util.ModelPointer(&testBackground{})),
		start: runInteractive(ctx, i18n.RawText("Deploy"), i18n.RawText("deploy"), start,
			client.Account{Id: 1, Username: "root", Host: "example.com"}),
	}
	program := tea.NewProgram(model, tea.WithInput(nil), tea.WithoutRenderer(), tea.WithContext(ctx))
	done := make(chan error, 1)
	go func() {
		_, err := program.Run()
		done <- err
	}()
	defer program.Quit()
	program.Send(tea.WindowSizeMsg{Width: 80, Height: 20})
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("progress was not consumed")
	}
	program.Send(tea.KeyMsg{Type: tea.KeyEsc})
	select {
	case err := <-stopped:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("operation stopped with %v", err)
		}
	case <-ctx.Done():
		t.Fatal("escape did not reach the running operation")
	}
}
