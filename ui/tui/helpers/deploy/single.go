// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/progresspopup"
)

// SingleOperation is a client call that reports progress for one target and may
// ask the user questions through the requester.
type SingleOperation = func(ctx context.Context, requester client.UserRequester, progress chan<- client.ProgressAccount) error

// RunSingle shows a progress popup while op runs. When the connector asks the
// user something (host key trust, choices), the popup makes room for the
// question and comes back afterwards. done receives the operation's error and
// whether the user cancelled; it returns the command that follows, typically
// the next popup. Cancelling aborts op through its context.
func RunSingle(parent context.Context, title fmt.Stringer, op SingleOperation, done func(err error, cancelled bool) tea.Cmd) tea.Cmd {
	ctx, cancel := context.WithCancel(parent)
	requester := newUserRequester(ctx)

	progress := make(chan client.ProgressAccount)
	var opErr error
	go func() {
		defer close(progress)
		opErr = op(ctx, requester, progress)
	}()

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
			case p, ok := <-progress:
				if !ok {
					requester.Close()
					cancelled := ctx.Err() != nil
					cancel()
					return done(opErr, cancelled)
				}
				pc <- progresspopup.Progress{Progress: p.Progress, Status: p.Status}

			case req := <-requester.request:
				return requestForm(req, requester, cancel, reopen)
			}
		}
	}

	return reopen()
}
