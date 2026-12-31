// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/i18n"
)

type answer int

func (a answer) RequestText(fmt.Stringer) string                { return "" }
func (a answer) RequestChoice(fmt.Stringer, []fmt.Stringer) int { return int(a) }

// A host test during onboarding keeps the session open for OnboardAccount
// and is audited like one of an account.
func TestProbeOnboarding(t *testing.T) {
	ctx := context.Background()
	c, _ := newSeededClient(t, 0, 0)
	inspect := func() api.HostInspection {
		t.Helper()
		progress := make(chan api.ProgressAccount, 16)
		defer close(progress)
		inspection, err := c.InspectHost(ctx, nil, progress, "mock", "new.example", 22, "root", &api.BootstrapCredentials{Password: []byte("pw")})
		if err != nil {
			t.Fatal(err)
		}
		return inspection
	}
	probe := func(id api.OnboardingId, requester api.UserRequester) (api.OnboardingProbe, error) {
		progress := make(chan api.ProgressAccount, 16)
		defer close(progress)
		return c.ProbeOnboarding(ctx, requester, progress, id)
	}

	inspection := inspect()
	if !inspection.CanProbe {
		t.Fatal("the mock session can be tested")
	}
	if !slices.Equal(inspection.Doubtful, []int{1}) || len(inspection.NewKey) != 1 || inspection.NewKey[0].Value.String() != "default" {
		t.Fatalf("advice: doubtful %v, new key %v", inspection.Doubtful, inspection.NewKey)
	}
	if _, err := probe(inspection.Id, answer(-1)); err == nil {
		t.Fatal("a refused test must fail")
	}
	result, err := probe(inspection.Id, answer(0))
	if err != nil || len(result.Found) != 1 || result.Found[0].Value.String() != "tested" || len(result.NewKey) != 1 || result.NewKey[0].Value.String() != "tested" {
		t.Fatalf("ProbeOnboarding: %+v %v", result, err)
	}
	progress := make(chan api.ProgressAccount, 16)
	if _, err := c.OnboardAccount(ctx, progress, inspection.Id, "", nil, nil); err != nil {
		t.Fatalf("OnboardAccount after the test: %v", err)
	}
	close(progress)
	if _, err := probe(inspection.Id, answer(0)); err == nil {
		t.Fatal("an onboarded session cannot be tested any more")
	}

	logs, err := c.ListAuditLogs(ctx, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	probes := 0
	for _, l := range logs {
		if l.Action == "account.probe" {
			probes++
		}
	}
	if probes != 2 {
		t.Fatalf("%d account.probe entries, want 2", probes)
	}
}

func connectorCache(t *testing.T, c *Core, id api.AccountId) string {
	t.Helper()
	stored, err := c.accountConnectorState(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return stored.ConnectorCache
}

// A host test is audited before and after, keeps the account as dirty or
// clean as it was, and stores nothing when it fails.
func TestProbeAccount(t *testing.T) {
	ctx := context.Background()
	c, _ := newSeededClient(t, 2, 0)
	if _, err := c.bun.ExecContext(ctx, `UPDATE accounts SET connector_secret = ? WHERE id = 1`, `{"succeed":true}`); err != nil {
		t.Fatal(err)
	}
	deployed := make(chan api.DeployProgressAccount, 16)
	if err := c.DeployAccount(ctx, nil, deployed, 1); err != nil {
		t.Fatal(err)
	}
	close(deployed)
	cacheBefore := connectorCache(t, c, 1)

	probe := func(id api.AccountId, requester api.UserRequester) error {
		progress := make(chan api.ProgressAccount, 16)
		_, err := c.ProbeAccount(ctx, requester, progress, id)
		close(progress)
		return err
	}
	results := func() []string {
		t.Helper()
		logs, err := c.ListAuditLogs(ctx, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range slices.Backward(logs) {
			if l.Action == "account.probe.requested" || l.Action == "account.probe" {
				entry := l.Action
				for _, d := range l.Details {
					if d.Key == "result" {
						entry += " " + d.Value
					}
				}
				got = append(got, entry)
			}
		}
		return got
	}

	if err := probe(1, answer(0)); err != nil {
		t.Fatalf("ProbeAccount: %v", err)
	}
	if after := connectorCache(t, c, 1); after != cacheBefore {
		t.Fatalf("cache %q, want it unchanged %q", after, cacheBefore)
	}
	if dirty, err := c.ListAccountsDirty(ctx); err != nil || slices.ContainsFunc(dirty, func(a api.Account) bool { return a.Id == 1 }) {
		t.Fatalf("the test made the account dirty: %v %v", dirty, err)
	}

	err := probe(1, nil)
	var localized *i18n.LocalizedError
	if !errors.As(err, &localized) || localized.MessageID() != "errors.connector.probe_unattended" {
		t.Fatalf("unattended: %v", err)
	}
	if err := probe(2, answer(0)); err == nil {
		t.Fatal("a host that cannot be reached must fail the test")
	}
	if after := connectorCache(t, c, 2); after != "" {
		t.Fatalf("a failed test stored %q", after)
	}

	want := []string{
		"account.probe.requested", "account.probe success",
		"account.probe.requested", "account.probe error",
		"account.probe.requested", "account.probe error",
	}
	if got := results(); !slices.Equal(got, want) {
		t.Fatalf("audit %q\nwant  %q", got, want)
	}
}
