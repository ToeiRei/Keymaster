// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditdisplay

import (
	"reflect"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
)

func TestDetails(t *testing.T) {
	f := New(
		[]client.Account{
			{Id: 1, Username: "new", Host: "example.com", Port: 22, Description: "Web server"},
			{Id: 4, Username: "root", Host: "host.example", Port: 2222},
		},
		[]client.PublicKey{{Id: 2, Comment: "workstation"}, {Id: 3, Algorithm: "ssh-ed25519"}},
	)
	tests := []struct {
		name   string
		log    client.AuditLog
		want   []string
		absent []string
	}{
		{
			name: "recorded account takes precedence",
			log: client.AuditLog{Action: "account.deploy", Details: client.AuditLogDetails{
				{Key: "accountId", Value: "1"}, {Key: "connection", Value: "old@example.com:22"}, {Key: "result", Value: "success"},
			}},
			want: []string{"account=old@example.com:22", "result=success"}, absent: []string{"new@example.com", "Web server", "connection="},
		},
		{
			name: "description and recorded connection appear once",
			log: client.AuditLog{Action: "account.verify", Details: client.AuditLogDetails{
				{Key: "accountId", Value: "1"}, {Key: "connection", Value: "new@example.com:22"},
				{Key: "connector", Value: "ssh"}, {Key: "result", Value: "success"}, {Key: "keyCount", Value: "6"},
			}},
			want:   []string{`account="Web server (current)"`, "result=success keyCount=6", "connection=new@example.com:22", "connector=ssh"},
			absent: []string{"accountId=", "#1"},
		},
		{
			name: "recorded description beats current",
			log: client.AuditLog{Action: "account.update", Details: client.AuditLogDetails{
				{Key: "host", Value: "example.com"}, {Key: "id", Value: "1"},
				{Key: "username", Value: "new"}, {Key: "port", Value: "22"}, {Key: "description", Value: "Old web server"},
			}},
			want:   []string{`account="Old web server"`, "connection=new@example.com:22"},
			absent: []string{"Web server", "username=", "host=", "port=", "description="},
		},
		{
			name: "recorded blank description stays blank",
			log: client.AuditLog{Action: "account.update", Details: client.AuditLogDetails{
				{Key: "id", Value: "1"}, {Key: "username", Value: "new"}, {Key: "host", Value: "example.com"}, {Key: "port", Value: "22"}, {Key: "description", Value: ""},
			}},
			want:   []string{"account=new@example.com:22", "description="},
			absent: []string{"Web server", "connection="},
		},
		{
			name: "current names and missing ids in a list",
			log:  client.AuditLog{Action: "account.deploy.requested", Details: client.AuditLogDetails{{Key: "accountIds", Value: "1, 8"}}},
			want: []string{"Web server (current)", ", 8"},
		},
		{
			name:   "current connection when description missing",
			log:    client.AuditLog{Action: "link.create", Details: client.AuditLogDetails{{Key: "accountId", Value: "4"}}},
			want:   []string{`account="root@host.example:2222 (current)"`},
			absent: []string{"#4"},
		},
		{
			name: "missing account retains id",
			log:  client.AuditLog{Action: "account.set_active", Details: client.AuditLogDetails{{Key: "id", Value: "42"}}},
			want: []string{"account=42"},
		},
		{
			name: "link resolves account and key",
			log: client.AuditLog{Action: "link.create", Details: client.AuditLogDetails{
				{Key: "accountId", Value: "1"}, {Key: "publicKeyId", Value: "2"},
			}},
			want: []string{"Web server (current)", "workstation (#2, current)"},
		},
		{
			name: "recorded key comment beats current",
			log: client.AuditLog{Action: "public_key.update", Details: client.AuditLogDetails{
				{Key: "id", Value: "2"}, {Key: "comment", Value: "old key"},
			}},
			want: []string{"old key (#2)"}, absent: []string{"workstation"},
		},
		{
			name: "unnamed keys and legacy details",
			log: client.AuditLog{Action: "account.onboard", Details: client.AuditLogDetails{
				{Key: "importedKeys", Value: "3, 9"}, {Key: "legacy", Value: "line one\nline two"},
			}},
			want: []string{"ssh-ed25519 (#3, current)", ", 9", "line one line two"},
		},
		{
			name: "unknown action ids stay unchanged",
			log:  client.AuditLog{Action: "unknown", Details: client.AuditLogDetails{{Key: "id", Value: "1"}}},
			want: []string{"id=1"}, absent: []string{"new@example.com"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := f.Details(tt.log)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("Details() = %q, missing %q", got, want)
				}
			}
			for _, unwanted := range tt.absent {
				if strings.Contains(got, unwanted) {
					t.Errorf("Details() = %q, unexpectedly contains %q", got, unwanted)
				}
			}
			if strings.Count(got, "new@example.com:22") > 1 {
				t.Errorf("connection duplicated: %q", got)
			}
		})
	}
}

func TestDetailsPrioritizesOutcomeOverKeyData(t *testing.T) {
	got := New(nil, nil).Details(client.AuditLog{Details: client.AuditLogDetails{
		{Key: "data", Value: "long-key-data"}, {Key: "result", Value: "error"}, {Key: "error", Value: "failed"},
	}})
	if strings.Index(got, "result=error") > strings.Index(got, "data=long-key-data") ||
		strings.Index(got, "error=failed") > strings.Index(got, "data=long-key-data") {
		t.Fatalf("outcome should precede key data: %q", got)
	}
}

func TestVerifyDetailsUsesDescriptionWithoutDuplicatingConnection(t *testing.T) {
	f := New([]client.Account{{
		Id: 16, Username: "root", Host: "192.0.2.1", Port: 22, Description: "Alex Server (Sargnagel/ACX)",
	}}, nil)
	entry := client.AuditLog{Action: "account.verify", Details: client.AuditLogDetails{
		{Key: "accountId", Value: "16"}, {Key: "connection", Value: "root@192.0.2.1:22"},
		{Key: "connector", Value: "ssh"}, {Key: "result", Value: "success"}, {Key: "keyCount", Value: "6"},
	}}
	want := `account="Alex Server (Sargnagel/ACX) (current)" result=success keyCount=6 connection=root@192.0.2.1:22 connector=ssh`
	if got := f.Details(entry); got != want {
		t.Fatalf("Details() = %q, want %q", got, want)
	}
}

func TestSectionsGroupDetails(t *testing.T) {
	f := New([]client.Account{{Id: 4, Username: "root", Host: "host.example", Port: 2222}}, nil)
	s := f.Sections(client.AuditLog{Action: "account.update", Details: client.AuditLogDetails{
		{"connector", "ssh"}, {"data", "{}"}, {"result", "success"}, {"accountId", "4"},
	}})
	want := Sections{
		[]client.AuditLogDetail{{"account", "root@host.example:2222 (current)"}},
		[]client.AuditLogDetail{{"result", "success"}},
		[]client.AuditLogDetail{{"connector", "ssh"}, {"data", "{}"}},
	}
	if !reflect.DeepEqual(s, want) {
		t.Fatalf("sections %+v, want %+v", s, want)
	}
	if got := f.Details(client.AuditLog{Action: "account.update", Details: client.AuditLogDetails{{"result", "success"}, {"accountId", "4"}}}); !strings.HasPrefix(got, "account=") {
		t.Fatalf("details start with the subject: %q", got)
	}
}
