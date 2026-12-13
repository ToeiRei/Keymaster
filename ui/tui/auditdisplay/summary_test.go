// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditdisplay

import (
	"testing"

	"github.com/toeirei/keymaster/v2/client"
)

func TestSummarize(t *testing.T) {
	f := New(
		[]client.Account{
			{Id: 1, Username: "new", Host: "example.com", Port: 22, Description: "Web server"},
			{Id: 4, Username: "root", Host: "host.example", Port: 2222},
		},
		[]client.PublicKey{{Id: 2, Comment: "workstation"}, {Id: 3, Algorithm: "ssh-ed25519"}},
	)
	d := func(kv ...string) client.AuditLogDetails {
		var out client.AuditLogDetails
		for i := 0; i < len(kv); i += 2 {
			out = append(out, client.AuditLogDetail{Key: kv[i], Value: kv[i+1]})
		}
		return out
	}
	tests := []struct {
		name   string
		action string
		fields client.AuditLogDetails
		want   Summary
	}{
		{"current description for matching snapshot", "account.verify",
			d("accountId", "1", "connection", "new@example.com:22", "result", "success", "keyCount", "6"),
			Summary{"Web server", Succeeded, "6 keys"}},
		{"recorded snapshot beats current account", "account.deploy",
			d("accountId", "1", "connection", "old@example.com:22", "result", "success", "keyCount", "1"),
			Summary{"old@example.com:22", Succeeded, "1 key"}},
		{"recorded description beats current", "account.update",
			d("id", "1", "username", "new", "host", "example.com", "port", "22", "description", "Old web server"),
			Summary{"Old web server", Succeeded, ""}},
		{"recorded blank description keeps snapshot", "account.update",
			d("id", "1", "username", "new", "host", "example.com", "port", "22", "description", ""),
			Summary{"new@example.com:22", Succeeded, ""}},
		{"current connection without description", "account.set_active",
			d("id", "4", "active", "false"),
			Summary{"root@host.example:2222", Succeeded, "deactivated"}},
		{"missing account keeps its id", "account.set_active",
			d("id", "42", "active", "true"),
			Summary{"#42", Succeeded, "activated"}},
		{"batch request", "account.deploy.requested",
			d("accountIds", "1, 8"),
			Summary{"2 accounts", Requested, ""}},
		{"first error line", "account.deploy",
			d("accountId", "1", "connection", "new@example.com:22", "result", "error", "error", "host key mismatch\nmore"),
			Summary{"Web server", Failed, "host key mismatch"}},
		{"link names key and account", "link.create",
			d("accountId", "4", "publicKeyId", "2"),
			Summary{"workstation → root@host.example:2222", Succeeded, ""}},
		{"recorded key comment beats current", "public_key.update",
			d("id", "2", "comment", "old key"),
			Summary{"old key", Succeeded, ""}},
		{"unnamed current key", "public_key.update",
			d("id", "3"),
			Summary{"ssh-ed25519", Succeeded, ""}},
		{"deleted keys are counted", "public_key.delete",
			d("ids", "2, 3, 9"),
			Summary{"3 keys", Succeeded, ""}},
		{"onboarding counts imported keys", "account.onboard",
			d("id", "4", "importedKeys", "3, 9"),
			Summary{"root@host.example:2222", Succeeded, "2 keys"}},
		{"forced decommission", "account.decommission",
			d("accountId", "1", "connection", "new@example.com:22", "force", "true", "result", "success"),
			Summary{"Web server", Succeeded, "forced"}},
		{"partial rotation", "system_key.rotate",
			d("result", "partial", "error", "1 host failed"),
			Summary{"", Partial, "1 host failed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := f.Summarize(client.AuditLog{Action: tt.action, Details: tt.fields})
			if got != tt.want {
				t.Errorf("Summarize() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestSummaryResult(t *testing.T) {
	if got := (Summary{"x", Failed, "boom"}).Result(); got != "✗ boom" {
		t.Errorf("Result() = %q", got)
	}
	if got := (Summary{"x", Succeeded, ""}).Result(); got != "✓" {
		t.Errorf("Result() = %q", got)
	}
}
