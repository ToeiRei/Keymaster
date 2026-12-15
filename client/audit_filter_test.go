// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client_test

import (
	"context"
	"errors"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
)

func TestAuditFilterMatches(t *testing.T) {
	tests := []struct {
		name, action, result string
		notable, attention   bool
	}{
		{"verification success", "account.verify", "success", false, false},
		{"verification request", "account.verify.requested", "", false, false},
		{"verification failure", "account.verify", "error", true, true},
		{"partial operation", "account.rotate_key", "partial", true, true},
		{"account added", "account.create", "", true, false},
		{"account removed", "account.delete", "", true, false},
		{"unknown verification", "account.verify", "", true, false},
		{"unknown request result", "account.verify.requested", "unknown", true, false},
		{"unknown action", "legacy", "", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry := client.AuditLog{Action: tt.action, Details: client.AuditLogDetails{{Key: "result", Value: tt.result}}}
			if !client.AuditAll.Matches(entry) || client.AuditNotable.Matches(entry) != tt.notable || client.AuditAttention.Matches(entry) != tt.attention {
				t.Fatalf("incorrect classification for %+v", entry)
			}
		})
	}
}

func TestFilteredAuditLogsBeforePagination(t *testing.T) {
	logs := make([]client.AuditLog, 240)
	for i := range logs {
		logs[i] = client.AuditLog{Id: client.AuditLogId(240 - i), Action: "account.verify", Details: client.AuditLogDetails{{Key: "result", Value: "success"}}}
	}
	logs[109].Action = "account.create"
	logs[160].Details[0].Value = "error"
	logs[220].Action = "account.delete"
	c := &mock.Client{Overwrites: mock.ClientOverwrites{
		ListAuditLogs: func(_ context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
			start := 0
			if after > 0 {
				start = len(logs) + 1 - int(after)
			}
			end := len(logs)
			if limit > 0 && start+limit < end {
				end = start + limit
			}
			return logs[start:end], nil
		},
	}}
	page, err := client.ListFilteredAuditLogs(context.Background(), c, client.AuditNotable, logs[109].Id, 2)
	if err != nil || len(page) != 2 || page[0].Id != logs[160].Id || page[1].Id != logs[220].Id {
		t.Fatalf("filtered page = %+v, %v", page, err)
	}
	attention, err := client.ListFilteredAuditLogs(context.Background(), c, client.AuditAttention, 0, 25)
	if err != nil || len(attention) != 1 || attention[0].Id != logs[160].Id {
		t.Fatalf("attention = %+v, %v", attention, err)
	}
	if _, err := client.ListFilteredAuditLogs(context.Background(), c, "invalid", 0, 1); err == nil {
		t.Fatal("invalid filter accepted")
	}
	expected := errors.New("read failed")
	c.Overwrites.ListAuditLogs = func(context.Context, client.AuditLogId, int) ([]client.AuditLog, error) { return nil, expected }
	if _, err := client.ListFilteredAuditLogs(context.Background(), c, client.AuditNotable, 0, 1); !errors.Is(err, expected) {
		t.Fatalf("error = %v, want %v", err, expected)
	}
}
