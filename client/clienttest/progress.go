// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
)

// ProgressLog is every progress report of a call, as it was received.
type ProgressLog struct {
	km *Keymaster
	// single is the account of a single-account call; its updates are
	// kept as snapshots of it alone.
	single bool
	// received are the snapshots as sent; copies are what they held when
	// they arrived, to catch snapshots changed after sending.
	received []client.ProgressAccounts
	copies   []map[client.AccountId]client.ProgressAccountWithError
}

// collectAccount runs a single-account call, collecting its progress until
// it returns, and then closes the channel: a send after that panics.
func collectAccount(id client.AccountId, run func(chan<- client.ProgressAccount) error) (*ProgressLog, error) {
	log := &ProgressLog{single: true}
	progress := make(chan client.ProgressAccount)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for p := range progress {
			snapshot := client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{id: {ProgressAccount: p}}}
			log.add(snapshot)
		}
	}()
	err := run(progress)
	close(progress)
	<-done
	return log, err
}

// collectAccounts is [collectAccount] for calls on several accounts.
func collectAccounts(run func(chan<- client.ProgressAccounts) error) (*ProgressLog, error) {
	log := &ProgressLog{}
	progress := make(chan client.ProgressAccounts)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for p := range progress {
			log.add(p)
		}
	}()
	err := run(progress)
	close(progress)
	<-done
	return log, err
}

func (p *ProgressLog) add(snapshot client.ProgressAccounts) {
	copied := make(map[client.AccountId]client.ProgressAccountWithError, len(snapshot.Accounts))
	for id, account := range snapshot.Accounts {
		copied[id] = *account
	}
	p.received = append(p.received, snapshot)
	p.copies = append(p.copies, copied)
}

// last is the final report of account id.
func (p *ProgressLog) last(id client.AccountId) (client.ProgressAccountWithError, bool) {
	for _, v := range slices.Backward(p.copies) {
		if account, ok := v[id]; ok {
			return account, true
		}
	}
	return client.ProgressAccountWithError{}, false
}

// changedAfterSending names snapshots whose content changed after they were
// sent.
func (p *ProgressLog) changedAfterSending() []int {
	var changed []int
	for i, snapshot := range p.received {
		if len(snapshot.Accounts) != len(p.copies[i]) {
			changed = append(changed, i)
			continue
		}
		for id, account := range snapshot.Accounts {
			if was, ok := p.copies[i][id]; !ok || was.Progress != account.Progress || messageId(was.Status) != messageId(account.Status) || !sameError(was.Err, account.Err) {
				changed = append(changed, i)
				break
			}
		}
	}
	return changed
}

// ShouldFinish checks that the last report of each account is complete.
func (p *ProgressLog) ShouldFinish(accounts ...AccountSpec) {
	p.km.t.Helper()
	for _, a := range accounts {
		id := p.km.accountId(a)
		if last, ok := p.last(id); !ok || last.Progress != 1 {
			p.km.errorf("the progress of %s ended at %v, want 1:\n%s", a, last.Progress, p)
		}
	}
}

// ShouldHaveReported checks that account was reported with the status of
// i18n message statusId at some point.
func (p *ProgressLog) ShouldHaveReported(a AccountSpec, statusId string) {
	p.km.t.Helper()
	id := p.km.accountId(a)
	for _, snapshot := range p.copies {
		if account, ok := snapshot[id]; ok && messageId(account.Status) == statusId {
			return
		}
	}
	p.km.errorf("%s was never reported as %s:\n%s", a, statusId, p)
}

// ShouldBeEmpty checks that nothing was reported.
func (p *ProgressLog) ShouldBeEmpty() {
	p.km.t.Helper()
	if len(p.copies) > 0 {
		p.km.errorf("expected no progress, got:\n%s", p)
	}
}

func (p *ProgressLog) String() string {
	var b strings.Builder
	for i, snapshot := range p.copies {
		ids := slices.Sorted(maps.Keys(snapshot))
		parts := make([]string, len(ids))
		for j, id := range ids {
			account := snapshot[id]
			name := "-"
			if !p.single {
				name = p.km.accountName(id)
			}
			parts[j] = fmt.Sprintf("%s %.2f %s", name, account.Progress, messageId(account.Status))
			if account.Err != nil {
				parts[j] += " (" + account.Err.Error() + ")"
			}
		}
		fmt.Fprintf(&b, "  %d: %s\n", i, strings.Join(parts, ", "))
	}
	return b.String()
}

// messageId is the i18n id behind a status, or its text.
func messageId(status fmt.Stringer) string {
	if status == nil {
		return "<nil>"
	}
	if withId, ok := status.(interface{ MessageID() string }); ok {
		return withId.MessageID()
	}
	return status.String()
}

func sameError(a, b error) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Error() == b.Error()
}
