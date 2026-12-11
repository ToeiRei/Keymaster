// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"strings"
	"testing"

	"github.com/toeirei/keymaster/client"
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
	if !strings.Contains(rows[0].Details, "Alex Server (Sargnagel/ACX)") || !strings.Contains(rows[1].Details, "accounts=9") {
		t.Fatalf("unexpected details: %+v", rows)
	}
	m := Model{data: Data{AuditLogs: logs, AuditFormatter: formatter}, size: util.Size{Width: 140, Height: 24}}
	if view := m.View(); !strings.Contains(view, "Alex Server (Sargnagel/ACX)") || !strings.Contains(view, "result=success") || !strings.Contains(view, "Verify Account") {
		t.Fatalf("account, action and result should be visible at width 140: %q", view)
	}
}
