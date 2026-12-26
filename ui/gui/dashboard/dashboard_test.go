// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func sample() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Id: 1, Username: "root", Host: "web", Port: 22, IsActive: true}, {Id: 2, Username: "admin", Host: "db", Port: 22}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			return []client.PublicKey{{Id: 1, Algorithm: "ssh-dss"}}, nil
		},
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return []client.Account{{Id: 2}}, nil },
		ListRules:         func(context.Context, bool) ([]client.Rule, error) { return nil, nil },
		ListAuditLogs: func(_ context.Context, after client.AuditLogId, _ int) ([]client.AuditLog, error) {
			if after > 0 {
				return nil, nil
			}
			return []client.AuditLog{{Id: 3, Action: "account.deploy", Timestamp: time.Now(),
				Details: client.AuditLogDetails{{Key: "accountId", Value: "1"}, {Key: "result", Value: "error"}}}}, nil
		},
		ListServers: func(context.Context) ([]client.Server, error) {
			return []client.Server{{"Dropbear", "2025.89", true, []client.AccountId{2}}, {"", "", false, []client.AccountId{1}}}, nil
		},
		ListAccountHealth: func(context.Context) ([]client.AccountHealth, error) {
			return []client.AccountHealth{{Account: 2, Findings: []client.Finding{{client.FindingFailing, "timeout"}}}}, nil
		},
	}))
}

func TestShowsTheOverview(t *testing.T) {
	asked := client.AuditFilter("")
	p := New(sample(), func() client.AuditFilter { asked = client.AuditAll; return asked })
	w := kittest.Window(t, nil, kittest.Page(p))
	kittest.Pump(t, w, func() bool { return p.data != nil })
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	s := kittest.Texts(w)
	for _, want := range []string{"Attention", "Keeps failing", "1/2 up to date", "need a deploy", "Dropbear 2025.89: 1", "Weak keys: 1", "Recent Activity", "root@web:22"} {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard misses %q:\n%s", want, s)
		}
	}
	if asked != client.AuditAll {
		t.Fatal("the activity filter was not asked for")
	}
	kittest.Click(t, w, ReloadID)
	kittest.Pump(t, w, func() bool { return p.gen == 2 && !p.loading })
}
