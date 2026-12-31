// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/core/db"
)

// Failures count up until a contact works again; cancelling counts as nothing.
func TestContactsAreCounted(t *testing.T) {
	ctx := context.Background()
	c, _ := newSeededClient(t, 1, 0)
	id := api.AccountId(1)
	state := func() db.AccountModel {
		t.Helper()
		var m db.AccountModel
		if err := c.bun.NewSelect().Model(&m).Where("id = ?", int(id)).Scan(ctx); err != nil {
			t.Fatal(err)
		}
		return m
	}

	if m := state(); m.ContactFailures != 0 || m.LastContactAt.Valid || m.LastFailureAt.Valid {
		t.Fatalf("new account: %d failures, contact %v, failure %v", m.ContactFailures, m.LastContactAt, m.LastFailureAt)
	}

	c.recordContact(ctx, id, errors.New("refused"))
	c.recordContact(ctx, id, fmt.Errorf("deploy: %w", context.DeadlineExceeded))
	c.recordContact(ctx, id, context.Canceled)
	m := state()
	if m.ContactFailures != 2 || !m.LastFailureAt.Valid || m.LastFailureCategory != "timeout" || m.LastContactAt.Valid {
		t.Fatalf("after two failures and a cancel: %d failures, category %q, failure %v, contact %v",
			m.ContactFailures, m.LastFailureCategory, m.LastFailureAt, m.LastContactAt)
	}

	// the seeded account's mock secret makes every deploy fail
	progress := make(chan api.ProgressAccount)
	go func() {
		for range progress {
		}
	}()
	err := c.DeployAccount(ctx, nil, progress, id)
	close(progress)
	if err == nil {
		t.Fatal("deploy worked; the test needs a failing one")
	}
	if m := state(); m.ContactFailures != 3 || m.LastFailureCategory != "other" {
		t.Fatalf("after a failed deploy: %d failures, category %q", m.ContactFailures, m.LastFailureCategory)
	}

	c.recordContact(ctx, id, nil)
	m = state()
	if m.ContactFailures != 0 || !m.LastContactAt.Valid || !m.LastFailureAt.Valid {
		t.Fatalf("after a contact: %d failures, contact %v, failure %v (the last failure stays)", m.ContactFailures, m.LastContactAt, m.LastFailureAt)
	}
}

// Cancelling must not hide what was started on a host.
func TestCancelledOperationsAreAudited(t *testing.T) {
	c, _ := newSeededClient(t, 1, 0)
	ctx, cancel := context.WithCancel(t.Context())
	progress := make(chan api.ProgressAccount)
	done := make(chan error, 1)
	go func() { done <- c.DeployAccount(ctx, nil, progress, 1); close(progress) }()
	<-progress
	cancel()
	for range progress {
	}
	err := <-done
	logs, listErr := c.ListAuditLogs(t.Context(), 0, 1)
	if listErr != nil || len(logs) != 1 || logs[0].Action != "account.deploy" {
		t.Fatalf("deploy ended with %v, but the last entry is %+v (%v)", err, logs, listErr)
	}
}
