// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stats

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
)

var now = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func sample() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{
				{Id: 1, Username: "root", Host: "web", Port: 22, IsActive: true},
				{Id: 2, Username: "admin", Host: "router", Port: 22, IsActive: true},
				{Id: 3, Username: "root", Host: "db", Port: 22},
			}, nil
		},
		ListRules:         func(context.Context, bool) ([]client.Rule, error) { return nil, nil },
		ListAuditLogs:     func(context.Context, client.AuditLogId, int) ([]client.AuditLog, error) { return nil, nil },
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return []client.Account{{Id: 2}}, nil },
		ListAccountHealth: func(context.Context) ([]client.AccountHealth, error) {
			return []client.AccountHealth{
				{Account: 1, Server: "OpenSSH", Version: "10.0p2", SystemKeyType: "ed25519"},
				{Account: 2, Server: "Dropbear", Version: "2025.89", Unusual: true, SystemKeyType: "rsa",
					Findings: []client.Finding{{"unusual_server", "dropbear"}}},
				{Account: 3, SystemKeyType: "rsa", Findings: []client.Finding{{client.FindingFailing, "timeout"}}},
			}, nil
		},
		ListServers: func(context.Context) ([]client.Server, error) {
			return []client.Server{
				{"OpenSSH", "10.0p2", false, []client.AccountId{1}},
				{"Dropbear", "2025.89", true, []client.AccountId{2}},
				{"", "", false, []client.AccountId{3}},
			}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			return []client.PublicKey{
				{Id: 1, Algorithm: "ssh-ed25519", Comment: "alice"},
				{Id: 2, Algorithm: "ssh-dss", Comment: "museum", ExpiresAt: now.Add(-time.Hour)},
				{Id: 3, Algorithm: "ssh-ed25519", Comment: "bob", ExpiresAt: now.Add(24 * time.Hour)},
			}, nil
		},
	}))
}

func TestSections(t *testing.T) {
	i18n.SetLang("en")
	cl := sample()
	ss, err := LoadSections(context.Background(), cl, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 5 {
		t.Fatalf("%d sections", len(ss))
	}
	failing := ss[0].Entries[0]
	if failing.Tone != Bad || failing.Count != 1 || failing.Accounts == nil || !failing.Detail {
		t.Fatalf("first attention row %+v", failing)
	}
	rows, err := Accounts(context.Background(), cl, failing.Accounts)
	if err != nil || len(rows) != 1 || rows[0].Account.Host != "db" || rows[0].Detail != "timeout" {
		t.Fatalf("failing accounts %+v, %v", rows, err)
	}
	dropbear := ss[1].Entries[1]
	if dropbear.Label != "Dropbear 2025.89" || dropbear.Tone != Warn {
		t.Fatalf("server row %+v", dropbear)
	}
	rows, _ = Accounts(context.Background(), cl, dropbear.Accounts)
	if len(rows) != 1 || !rows[0].Dirty {
		t.Fatalf("dropbear accounts %+v", rows)
	}
	if rsa := ss[2].Entries[0]; rsa.Label != "rsa" || rsa.Count != 2 {
		t.Fatalf("most used system key first: %+v", rsa)
	}
	users := ss[3].Entries
	if users[0].Label != "ssh-ed25519" || users[0].Count != 2 || users[1].Weak != 1 || users[1].Tone != Warn {
		t.Fatalf("user keys %+v", users)
	}
	soon := ss[4].Entries[1]
	keys, _ := Keys(context.Background(), cl, soon.Keys)
	if soon.Count != 1 || len(keys) != 1 || keys[0].Comment != "bob" {
		t.Fatalf("soon expiring %+v: %+v", soon, keys)
	}
	if later := ss[4].Entries[2]; later.Tone != Muted || later.Keys != nil {
		t.Fatalf("an empty group lists nothing: %+v", later)
	}
}

func TestEmptySections(t *testing.T) {
	i18n.SetLang("en")
	ss := Sections(nil, nil, nil, now)
	if e := ss[0].Entries[0]; e.Tone != Good || e.Accounts != nil {
		t.Fatalf("all good row %+v", e)
	}
	for _, s := range ss[1:4] {
		if len(s.Entries) != 1 || s.Entries[0].Tone != Muted {
			t.Fatalf("%s: %+v", s.Title, s.Entries)
		}
	}
}

func TestOverview(t *testing.T) {
	o, err := LoadOverview(context.Background(), sample(), client.AuditAll)
	if err != nil {
		t.Fatal(err)
	}
	if o.Accounts != 3 || o.ActiveAccounts != 2 || o.Outdated != 1 || o.UpToDate != 2 ||
		o.PublicKeys != 3 || o.WeakKeys != 1 || o.UnknownServers != 1 || len(o.Releases) != 2 {
		t.Fatalf("overview %+v", o)
	}
}

func TestCountFindings(t *testing.T) {
	health := []client.AccountHealth{
		{Findings: []client.Finding{{"unusual_server", ""}, {client.FindingFailing, ""}}},
		{Findings: []client.Finding{{"unusual_server", ""}}},
		{},
	}
	want := []Count{{client.FindingFailing, 1}, {"unusual_server", 2}}
	if got := CountFindings(health); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("CountFindings() = %v, want %v", got, want)
	}
	if !Serious(client.FindingFailing) || Serious("unusual_server") {
		t.Error("Serious")
	}
}

// Recent shows the newest entries, oldest of them first.
func TestRecent(t *testing.T) {
	logs := []client.AuditLog{{Action: "c"}, {Action: "b"}, {Action: "a"}}
	if got := fmt.Sprint(Recent(logs, 2)); got != fmt.Sprint([]client.AuditLog{{Action: "b"}, {Action: "c"}}) {
		t.Errorf("Recent() = %v", got)
	}
}
