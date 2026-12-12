// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/form"
	formelement "github.com/toeirei/keymaster/v2/ui/tui/helpers/form/element"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/choicepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/formpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/progresspopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
	"github.com/toeirei/keymaster/v2/util/slicest"
)

// accountOperation starts a deploy or verify over the given accounts, streaming
// aggregate progress on the provided channel. It is satisfied directly by
// [client.Client.DeployAccounts] and [client.Client.VerifyAccounts].
// MsgFinished is sent once the user has dismissed the result of a deploy or verify
// run, so views showing deployment state (e.g. the dashboard) can refresh.
type MsgFinished struct{}

type accountOperation = func(context.Context, client.UserRequester, chan<- client.ProgressAccounts, ...client.AccountId) error

// runInteractive owns the operation and its context outside of the progress
// popup, so that a connector's user request can close the progress popup, show
// a form popup, and reopen the progress popup after the user replies. Context
// cancellation aborts the whole operation.
func runInteractive(parent context.Context, title, noun fmt.Stringer, start accountOperation, accounts ...client.Account) tea.Cmd {
	if len(accounts) == 0 {
		return messagepopup.Open(messagepopup.Info, i18n.Text("deploy.op_no_accounts", noun), nil)
	}

	ids := slicest.Map(accounts, func(account client.Account) client.AccountId { return account.Id })
	accountNamesMap := slicest.ToMap(accounts, func(account client.Account) (client.AccountId, string) { return account.Id, account.String() })
	accountNamesWidth := slicest.Reduce(slicest.MapValues(accountNamesMap), func(accountName string, width int) int { return max(width, len(accountName)) })
	accountNameRenderer := lipgloss.NewStyle().Width(accountNamesWidth)

	// The operation owns its own cancellable context, shared across every
	// reopened progress popup via [progresspopup.WithCancelFunc].
	ctx, cancel := context.WithCancel(parent)
	requester := newUserRequester(ctx)

	dpc := make(chan client.ProgressAccounts)
	var opErr error
	go func() {
		defer close(dpc)
		opErr = start(ctx, requester, dpc, ids...)
	}()

	statusText := func(dp client.ProgressAccounts) fmt.Stringer {
		return i18n.RawText(strings.Join(
			slicest.Map(ids, func(id client.AccountId) string {
				return fmt.Sprintf("%s [%s]", accountNameRenderer.Render(accountNamesMap[id]), dp.Accounts[id].Status)
			}),
			"\n",
		))
	}

	finalMessage := func(dp client.ProgressAccounts) tea.Cmd {
		onClose := util.TeaMsgToCmd(MsgFinished{})
		if opErr != nil && (ctx.Err() == nil || !errors.Is(opErr, ctx.Err())) {
			return messagepopup.Open(messagepopup.Error, i18n.WrapError(opErr, "deploy.op_failed"), onClose)
		}
		if ctx.Err() != nil {
			lines := []fmt.Stringer{i18n.Text("deploy.op_cancelled")}
			for _, id := range ids {
				if p := dp.Accounts[id]; p != nil {
					if p.Err != nil {
						lines = append(lines, i18n.Text("deploy.op_account_error", accountNameRenderer.Render(accountNamesMap[id]), p.Err.Error()))
					} else {
						lines = append(lines, i18n.RawText(fmt.Sprintf("%s [%s]", accountNameRenderer.Render(accountNamesMap[id]), p.Status)))
					}
				}
			}
			return messagepopup.Open(messagepopup.Warning, i18n.Join("\n", lines...), onClose)
		}
		if dp.Accounts == nil {
			return messagepopup.Open(messagepopup.Error, i18n.Text("deploy.op_failed", "no progress reported"), onClose)
		}

		severity := messagepopup.Success
		switch {
		case slicest.Contains(slicest.MapValues(dp.Accounts), func(dpa *client.ProgressAccountWithError) bool { return dpa.Err != nil }):
			severity = messagepopup.Error
		}

		return messagepopup.Open(
			severity,
			i18n.Join("\n", slicest.Map(ids, func(id client.AccountId) fmt.Stringer {
				if dp.Accounts[id].Err != nil {
					return i18n.Text("deploy.op_account_error", accountNameRenderer.Render(accountNamesMap[id]), dp.Accounts[id].Err.Error())
				}
				return i18n.Text("deploy.op_account_success", accountNameRenderer.Render(accountNamesMap[id]))
			})...),
			onClose,
		)
	}

	// leg drives one progress popup: it forwards progress until the operation
	// finishes (-> final message) or a connector requests user input (-> form).
	// last carries the most recent aggregate progress across reopened popups.
	var last client.ProgressAccounts
	var leg func(ctx context.Context, pc progresspopup.ProgressChan) tea.Cmd
	reopen := func() tea.Cmd {
		return progresspopup.Open(
			progresspopup.Bar,
			title,
			leg,
			progresspopup.WithContext(ctx),
			progresspopup.WithCancelFunc(cancel),
		)
	}

	leg = func(_ context.Context, pc progresspopup.ProgressChan) tea.Cmd {
		for {
			select {
			case dp, ok := <-dpc:
				if !ok {
					// All accounts finished (or fully wound down after cancel).
					cmd := finalMessage(last)
					cancel()
					return cmd
				}
				last = dp
				pc <- progresspopup.Progress{Progress: dp.Progress(), Status: statusText(dp)}

			case req := <-requester.request:
				return requestForm(req, requester, cancel, reopen)
			}
		}
	}

	return reopen()
}

// requestForm builds the popup for a connector's user request. The user's reply
// unblocks the parked connector goroutine, then the progress popup is reopened.
// Cancelling a request aborts the whole operation.
func requestForm(req any, requester *userRequester, cancel context.CancelFunc, reopen func() tea.Cmd) tea.Cmd {
	switch req := req.(type) {
	case TextRequest:
		return textRequestForm(req, requester, cancel, reopen)

	case ChoiceRequest:
		return choiceRequestForm(req, requester, cancel, reopen)

	default:
		// Unexpected request value (e.g. request channel closed) -> just resume.
		return reopen()
	}
}

type textAnswer struct {
	Answer string `form:"answer"`
}

// textRequestForm shows a text-input popup for a [TextRequest]. On submit it
// replies with the entered value; on cancel it aborts the whole operation.
func textRequestForm(prompt fmt.Stringer, requester *userRequester, cancel context.CancelFunc, reopen func() tea.Cmd) tea.Cmd {
	return formpopup.Open(form.New(
		form.WithRowItem[textAnswer]("_prompt", formelement.NewLabel(prompt)),
		form.WithRowItem[textAnswer]("answer", formelement.NewText(i18n.Text(""), i18n.Text(""))),
		form.WithRow(
			form.WithItem[textAnswer]("_submit", formelement.NewButton(i18n.Text("deploy.op_submit"), formelement.WithButtonActionSubmit())),
			form.WithItem[textAnswer]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"),
				formelement.WithButtonActionCancel(),
				formelement.WithButtonGlobalKeyBindings(keys.Cancel()),
			)),
		),
		form.WithOnSubmit(func(res textAnswer, _ error) (tea.Cmd, bool) {
			return tea.Sequence(requester.replyTextCmd(res.Answer), reopen()), true
		}),
		form.WithOnCancel[textAnswer](func() tea.Cmd {
			cancel()
			return reopen()
		}),
		form.WithDefaultRowAlign[textAnswer](form.Center),
	))
}

// choiceRequestForm shows a choice popup for a [ChoiceRequest]. Selecting an
// option replies with its index; a trailing Cancel choice aborts the whole
// operation.
func choiceRequestForm(req ChoiceRequest, requester *userRequester, cancel context.CancelFunc, reopen func() tea.Cmd) tea.Cmd {
	popupChoices := slicest.MapI(req.Choices, func(i int, label fmt.Stringer) choicepopup.Choice {
		return choicepopup.Choice{
			Name: label,
			Cmd:  tea.Sequence(requester.replyChoiceCmd(i), reopen()),
		}
	})
	popupChoices = append(popupChoices, choicepopup.Choice{
		Name:        i18n.Text("crud.btn_cancel"),
		Cmd:         tea.Sequence(cancelCmd(cancel), reopen()),
		KeyBindings: keys.KeyBindingList{keys.Cancel()},
	})
	var question fmt.Stringer = i18n.Text("deploy.op_connector_choice")
	if req.Question != nil {
		question = req.Question
	}
	return choicepopup.Open(question, popupChoices)
}

// cancelCmd cancels the operation's context from within a [tea.Cmd].
func cancelCmd(cancel context.CancelFunc) tea.Cmd {
	return func() tea.Msg { cancel(); return nil }
}
