// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"errors"
	"maps"
	"slices"
)

// Operation runs over accounts, e.g. Client.DeployAccounts.
type Operation = func(context.Context, UserRequester, chan<- ProgressAccounts, ...AccountId) error

// AccountOperation runs on one account, e.g. Client.RotateAccountKey.
type AccountOperation = func(context.Context, UserRequester, chan<- ProgressAccount, AccountId) error

// SingleOperation runs on one target, e.g. Client.DecommissionAccount.
type SingleOperation = func(context.Context, UserRequester, chan<- ProgressAccount) error

// Each turns op into an operation over many accounts: they run one after
// another, a failed one does not stop the others, cancelling does.
func Each(op AccountOperation) Operation {
	return func(ctx context.Context, ur UserRequester, pc chan<- ProgressAccounts, ids ...AccountId) error {
		state := make(map[AccountId]ProgressAccountWithError, len(ids))
		for _, id := range ids {
			state[id] = ProgressAccountWithError{}
		}
		send := func() {
			snap := make(map[AccountId]*ProgressAccountWithError, len(state))
			for id, p := range maps.All(state) {
				snap[id] = &p
			}
			select {
			case pc <- ProgressAccounts{snap}:
			case <-ctx.Done():
			}
		}
		send()
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return err
			}
			one := make(chan ProgressAccount)
			forwarded := make(chan struct{})
			go func() {
				defer close(forwarded)
				for p := range one {
					state[id] = ProgressAccountWithError{p, nil}
					send()
				}
			}()
			err := op(ctx, ur, one, id)
			close(one)
			<-forwarded
			p := state[id]
			p.Err, p.Progress = err, 1
			state[id] = p
			send()
		}
		// a cancel during the last account must not read as success
		return ctx.Err()
	}
}

// AsOperation runs op as an operation over the one target id 0; the ids
// passed to it are ignored.
func AsOperation(op SingleOperation) Operation {
	return func(ctx context.Context, ur UserRequester, pc chan<- ProgressAccounts, _ ...AccountId) error {
		one := make(chan ProgressAccount)
		forwarded := make(chan struct{})
		go func() {
			defer close(forwarded)
			for p := range one {
				select {
				case pc <- ProgressAccounts{map[AccountId]*ProgressAccountWithError{0: {p, nil}}}:
				case <-ctx.Done():
				}
			}
		}()
		err := op(ctx, ur, one)
		close(one)
		<-forwarded
		return err
	}
}

// Failed are the accounts that ended with an error, sorted; one stopped by
// a cancel did not fail.
func (dp ProgressAccounts) Failed() []AccountId {
	var ids []AccountId
	for id, p := range dp.Accounts {
		if p != nil && p.Err != nil && !errors.Is(p.Err, context.Canceled) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// Errors counts the accounts that ended with an error, a cancel included.
func (dp ProgressAccounts) Errors() int {
	n := 0
	for _, p := range dp.Accounts {
		if p != nil && p.Err != nil {
			n++
		}
	}
	return n
}

// Aborted reports whether a run that returned err, with last as its final
// progress, was kept from completing by a cancel; cancelled says whether
// one was asked for. An operation past its point of no return still
// succeeds.
func Aborted(err error, cancelled bool, last ProgressAccounts) bool {
	return errors.Is(err, context.Canceled) || cancelled && (err != nil || last.Errors() > 0)
}
