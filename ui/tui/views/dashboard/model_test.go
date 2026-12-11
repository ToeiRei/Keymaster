// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"context"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/client"
	"github.com/toeirei/keymaster/client/mock"
	"github.com/toeirei/keymaster/ui/tui/helpers/auditdisplay"
	"github.com/toeirei/keymaster/ui/tui/util"
)

func TestRecentActivityKeepsNewestFirstAndResolvesNames(t *testing.T) {
	logs := []client.AuditLog{
		{Action: "account.verify", Details: client.AuditLogDetails{
			{Key: "accountId", Value: "1"}, {Key: "connection", Value: "root@example.org:22"},
			{Key: "result", Value: "success"}, {Key: "keyCount", Value: "6"},
		}},
		{Action: "account.delete", Details: client.AuditLogDetails{{Key: "ids", Value: "9"}}},
	}

	formatter := auditdisplay.New([]client.Account{{Id: 1, Username: "root", Host: "example.org", Port: 22, Description: "Alex Server (Sargnagel/ACX)"}}, nil)
	rows := recentActivityTableRows(logs, formatter)
	if len(rows) != 2 || rows[0].Action != "Verify Account" || rows[1].Action != "Delete Account" {
		t.Fatalf("unexpected order or action labels: %+v", rows)
	}

	func TestDashboardFilterLoadsOlderNotableActivity(t *testing.T) {
		logs := make([]client.AuditLog, 31)
		for i := range logs {
			logs[i] = client.AuditLog{Action: "account.verify", Details: client.AuditLogDetails{{Key: "result", Value: "success"}}}
		}
		logs[30] = client.AuditLog{Action: "account.verify", Details: client.AuditLogDetails{{Key: "result", Value: "error"}}}
		c := &mock.Client{Overwrites: mock.ClientOverwrites{
			ListAccounts:      func(context.Context) ([]client.Account, error) { return nil, nil },
			ListAccountsDirty: func(context.Context) ([]client.Account, error) { return nil, nil },
			ListPublicKeys:    func(context.Context) ([]client.PublicKey, error) { return nil, nil },
			ListAuditLogs: func(_ context.Context, offset, limit int) ([]client.AuditLog, error) {
				if offset >= len(logs) {
					return nil, nil
				}
				end := min(len(logs), offset+limit)
				return logs[offset:end], nil
			},
		}}
		filter := client.AuditNotable
		m := New(c, &filter)
		stale := m.reload()().(msgReloadResult)
		filter = client.AuditAll
		current := m.Update(MsgActivityFilterChanged{})().(msgReloadResult)
		m.Update(current)
		m.Update(stale)
		if m.err != nil || len(m.data.AuditLogs) != 25 || m.data.AuditLogs[0].Details[0].Value != "success" {
			t.Fatalf("dashboard did not retain the current filter: %+v, %v", m.data.AuditLogs, m.err)
		}
		filter = client.AuditNotable
		m.Update(m.Update(MsgActivityFilterChanged{})())
		if len(m.data.AuditLogs) != 1 || m.data.AuditLogs[0].Details[0].Value != "error" {
			t.Fatalf("dashboard missed older failure: %+v", m.data.AuditLogs)
		}
	}
	if !strings.Contains(rows[0].Details, "Alex Server (Sargnagel/ACX)") || !strings.Contains(rows[1].Details, "accounts=9") {
		t.Fatalf("unexpected details: %+v", rows)
	}
	m := Model{data: Data{AuditLogs: logs, AuditFormatter: formatter}, size: util.Size{Width: 140, Height: 24}}
	if view := m.View(); !strings.Contains(view, "Alex Server (Sargnagel/ACX)") || !strings.Contains(view, "result=success") || !strings.Contains(view, "Verify Account") {
		t.Fatalf("account, action and result should be visible at width 140: %q", view)
	}
}
