// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import "context"

// AskPassword asks the user for the server's password or PIN. wrong is why it
// asks again, nil at first. An error gives up, and is what the call that
// needed the password returns.
type AskPassword func(ctx context.Context, wrong error) (string, error)

// PasswordAsker is implemented by a [Client] whose server may want the
// password before a critical call.
type PasswordAsker interface {
	// SetAskPassword tells how to ask; calls then wait for the answer. Without
	// it they fail with [ErrPasswordNeeded].
	SetAskPassword(ask AskPassword)
}

// OnPassword makes c ask when its server wants the password; most clients
// never do. The answer is awaited in the goroutine of the call.
func OnPassword(c Client, ask AskPassword) {
	if a, ok := c.(PasswordAsker); ok {
		a.SetAskPassword(ask)
	}
}
