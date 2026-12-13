// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
)

// terminalRequester answers connector questions (host key trust, ...) on a
// terminal. Once ctx ends, e.g. on Ctrl+C, every answer is empty.
type terminalRequester struct {
	ctx context.Context
	in  *bufio.Reader
	out io.Writer
}

func newTerminalRequester(ctx context.Context, in io.Reader, out io.Writer) *terminalRequester {
	return &terminalRequester{ctx, bufio.NewReader(in), out}
}

// RequestText prints the prompt and returns the entered line.
func (t *terminalRequester) RequestText(prompt fmt.Stringer) string {
	_, _ = fmt.Fprintf(t.out, "%s: ", prompt)
	return t.readLine()
}

func (t *terminalRequester) readLine() string {
	// a read cut short by ctx goes on in the background, so no other may start
	if t.ctx.Err() != nil {
		return ""
	}
	line := make(chan string, 1)
	go func() {
		s, _ := t.in.ReadString('\n')
		line <- s
	}()
	select {
	case s := <-line:
		return strings.TrimSpace(s)
	case <-t.ctx.Done():
		_, _ = fmt.Fprintln(t.out)
		return ""
	}
}

// RequestChoice prints the question and numbered choices and returns the
// chosen index, or -1 when the answer is not one of them.
func (t *terminalRequester) RequestChoice(question fmt.Stringer, choices []fmt.Stringer) int {
	_, _ = fmt.Fprintf(t.out, "%s\n", question)
	for i, choice := range choices {
		_, _ = fmt.Fprintf(t.out, "  %d) %s\n", i+1, choice)
	}
	_, _ = fmt.Fprint(t.out, "Choice (anything else aborts): ")
	n, err := strconv.Atoi(t.readLine())
	if err != nil || n < 1 || n > len(choices) {
		return -1
	}
	return n - 1
}

// deleteAccountFromHost removes Keymaster from the account's host and then
// deletes the account. Unless yes is set it asks first. With force the account
// is deleted even if the host cannot be cleaned up.
func deleteAccountFromHost(ctx context.Context, c client.Client, in io.Reader, out io.Writer, id client.AccountId, force, yes bool) error {
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return err
	}

	requester := newTerminalRequester(ctx, in, out)
	if !yes {
		_, _ = fmt.Fprintf(out, "Delete %s (ID: %d)? Keymaster's key and header are removed from the host first. (yes/no): ", account, id)
		if !strings.EqualFold(requester.readLine(), "yes") {
			_, _ = fmt.Fprintln(out, "Deletion cancelled.")
			return nil
		}
	}

	progress := make(chan client.ProgressAccount)
	printed := make(chan struct{})
	go func() {
		defer close(printed)
		for p := range progress {
			if p.Status != nil {
				_, _ = fmt.Fprintf(out, "  %3.0f%% %s\n", p.Progress*100, p.Status)
			}
		}
	}()
	err = c.DecommissionAccount(ctx, requester, progress, id, force)
	close(progress)
	<-printed

	if err != nil {
		return fmt.Errorf("could not remove Keymaster from %s: %w (use --force to delete the account anyway)", account, err)
	}
	_, _ = fmt.Fprintf(out, "Account deleted (ID: %d)\n", id)
	return nil
}
