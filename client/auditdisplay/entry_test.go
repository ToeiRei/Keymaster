// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditdisplay

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
)

// logOf serves n entries, newest first, and records the windows asked for.
func logOf(n int, asked *[]string) client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAuditLogs: func(_ context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
			*asked = append(*asked, fmt.Sprintf("%d+%d", after, limit))
			top := n
			if after > 0 {
				top = int(after) - 1
			}
			var logs []client.AuditLog
			for id := top; id > 0 && len(logs) < limit; id-- {
				logs = append(logs, client.AuditLog{Id: client.AuditLogId(id)})
			}
			return logs, nil
		},
	}))
}

func TestWindows(t *testing.T) {
	ctx := context.Background()
	var asked []string
	cl := logOf(2*Window+10, &asked)
	logs, complete, err := Newest(ctx, cl, 0)
	if err != nil || complete || len(logs) != Window {
		t.Fatalf("newest: %d, %v, %v", len(logs), complete, err)
	}
	older, complete, _ := Older(ctx, cl, logs[len(logs)-1].Id)
	if complete || len(older) != Window || older[0].Id != logs[len(logs)-1].Id-1 {
		t.Fatalf("older: %d, %v", len(older), complete)
	}
	asked = nil
	logs, complete, _ = Newest(ctx, cl, older[len(older)-1].Id)
	if len(logs) != 2*Window || complete {
		t.Fatalf("down to reach: %d, %v", len(logs), complete)
	}
	if want := []string{"0+500", "511+500"}; !slices.Equal(asked, want) {
		t.Fatalf("asked %v, want %v", asked, want)
	}
	if logs, complete, _ = Newest(ctx, logOf(3, &asked), 0); !complete || len(logs) != 3 {
		t.Fatalf("short log: %d, %v", len(logs), complete)
	}
}

func TestEntry(t *testing.T) {
	i18n.SetLang("en")
	l := client.AuditLog{Id: 9, Action: "account.deploy", Details: client.AuditLogDetails{{"result", "success"}},
		Changes: []client.AuditChange{{Record: client.Record{Kind: client.AccountRecord, Id: 3}, Field: "host", Before: "old", After: "new"},
			{Record: client.Record{Kind: client.AccountRecord, Id: 3}, Field: "secret", Secret: true}}}
	gs := Entry(l, New(nil, nil).Sections(l))
	if len(gs) != 6 || gs[0].Heading != "" || gs[2].Rows[0].Value != "success" || gs[5].Rows[0].Key != "result" {
		t.Fatalf("groups %+v", gs)
	}
	if c := gs[4].Rows; len(c) != 2 || c[0].Value != "old → new" || c[1].Value != "changed (secret)" {
		t.Fatalf("changes %+v", c)
	}
	if id := gs[0].Rows[len(gs[0].Rows)-1]; id.Value != "9" {
		t.Fatalf("id row %+v", id)
	}
}
