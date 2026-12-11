// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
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

	func TestFilterChangeResetsPageAndRejectsStaleResults(t *testing.T) {
		c := &mock.Client{Overwrites: mock.ClientOverwrites{
			ListAuditLogs: func(context.Context, int, int) ([]client.AuditLog, error) {
				return []client.AuditLog{
					{Id: 2, Action: "account.verify", Details: client.AuditLogDetails{{Key: "result", Value: "success"}}},
					{Id: 1, Action: "account.verify", Details: client.AuditLogDetails{{Key: "result", Value: "error"}}},
				}, nil
			},
			ListAccounts:   func(context.Context) ([]client.Account, error) { return nil, nil },
			ListPublicKeys: func(context.Context) ([]client.PublicKey, error) { return nil, nil },
		}}
		m := New(c, router.Controll{})
		m.focussed = true
		stale := m.loadWindow(0, 3)().(msgPageLoaded)
		m.selectedGlobal = 10
		m.cache[10] = client.AuditLog{Id: 100}
		cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
		if cmd == nil || m.filter != client.AuditNotable || m.selectedGlobal != 0 || len(m.cache) != 0 {
			t.Fatal("filter change did not reset the view")
		}
		m.handleLoaded(stale)
		if len(m.cache) != 0 {
			t.Fatal("stale page populated the new filter")
		}
		m.handleLoaded(cmd().(msgPageLoaded))
		if len(m.cache) != 1 || m.cache[0].Id != 1 {
			t.Fatalf("unexpected filtered entries: %+v", m.cache)
		}
	}

	c.Overwrites.ListAccounts = func(context.Context) ([]client.Account, error) { return nil, lookupErr }
	msg = m.loadWindow(0, 3)().(msgPageLoaded)
	m.handleLoaded(msg)
	if !errors.Is(m.err, lookupErr) {
		t.Fatalf("error = %v, want %v", m.err, lookupErr)
	}
}
