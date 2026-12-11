// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"fmt"
	"log"
	"testing"
)

func TestListAuditLogs_NewestFirst(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.auditlog.order")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()

	// many entries within the same millisecond: ties and trimmed fractions
	for i := range 50 {
		if _, err := c.CreateAccount(ctx, "root", fmt.Sprintf("host%d.example", i), 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
	}

	logs, err := c.ListAuditLogs(ctx, 0, 0)
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}
	if len(logs) != 50 {
		t.Fatalf("got %d audit logs, want 50", len(logs))
	}
	for i := 1; i < len(logs); i++ {
		if logs[i].Id >= logs[i-1].Id {
			t.Fatalf("audit logs out of order at %d: id %d after id %d", i, logs[i].Id, logs[i-1].Id)
		}
	}

	page, err := c.ListAuditLogs(ctx, 10, 5)
	if err != nil || len(page) != 5 || page[0].Id != logs[10].Id {
		t.Fatalf("page = %+v err=%v, want 5 entries starting at id %d", page, err, logs[10].Id)
	}
}
