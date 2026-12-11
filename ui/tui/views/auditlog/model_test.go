// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/client"
	"github.com/toeirei/keymaster/client/mock"
	"github.com/toeirei/keymaster/ui/tui/components/router"
)

func TestLoadWindowResolvesNamesAndSurfacesLookupErrors(t *testing.T) {
	lookupErr := errors.New("account lookup failed")
	c := &mock.Client{Overwrites: mock.ClientOverwrites{
		ListAuditLogs: func(context.Context, int, int) ([]client.AuditLog, error) {
			return []client.AuditLog{{Action: "account.verify", Details: client.AuditLogDetails{
				{Key: "accountId", Value: "1"}, {Key: "connection", Value: "root@example.org:22"},
				{Key: "result", Value: "success"}, {Key: "keyCount", Value: "6"},
			}}}, nil
		},
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Id: 1, Username: "root", Host: "example.org", Port: 22, Description: "Alex Server (Sargnagel/ACX)"}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			return []client.PublicKey{{Id: 2, Comment: "laptop"}}, nil
		},
	}}
	m := New(c, router.Controll{})
	m.size.Width = 140
	msg := m.loadWindow(0, 3)().(msgPageLoaded)
	m.handleLoaded(msg)
	row := toRow(m.cache[0], m.formatter)
	if !strings.Contains(row.Detail, "Alex Server (Sargnagel/ACX)") || strings.Count(row.Detail, "root@example.org:22") != 1 {
		t.Fatalf("unresolved details: %q", row.Detail)
	}
	if view := m.View(); !strings.Contains(view, "Alex Server (Sargnagel/ACX)") || !strings.Contains(view, "result=success") || !strings.Contains(view, "Verify Account") {
		t.Fatalf("account, action and result should be visible at width 140: %q", view)
	}

	c.Overwrites.ListAccounts = func(context.Context) ([]client.Account, error) { return nil, lookupErr }
	msg = m.loadWindow(0, 3)().(msgPageLoaded)
	m.handleLoaded(msg)
	if !errors.Is(m.err, lookupErr) {
		t.Fatalf("error = %v, want %v", m.err, lookupErr)
	}
}
