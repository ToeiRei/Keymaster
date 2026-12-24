// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditdisplay

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

func TestDetails(t *testing.T) {
	i18n.SetLang("en")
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
			want: []string{"old@example.com:22", "success"}, absent: []string{"new@example.com", "Web server"},
		},
		{
			name: "description and recorded connection appear once",
			log: client.AuditLog{Action: "account.verify", Details: client.AuditLogDetails{
				{Key: "accountId", Value: "1"}, {Key: "connection", Value: "new@example.com:22"},
				{Key: "connector", Value: "ssh"}, {Key: "result", Value: "success"}, {Key: "keyCount", Value: "6"},
			}},
			want:   []string{"Web server · new@example.com:22 · success · keys 6 · connector ssh"},
			absent: []string{"accountId", "#1", "current"},
		},
		{
			name: "recorded description beats current",
			log: client.AuditLog{Action: "account.update", Details: client.AuditLogDetails{
				{Key: "host", Value: "example.com"}, {Key: "id", Value: "1"},
				{Key: "username", Value: "new"}, {Key: "port", Value: "22"}, {Key: "description", Value: "Old web server"},
			}},
			want:   []string{"Old web server · new@example.com:22"},
			absent: []string{"Web server", "username", "host ", "port", "description"},
		},
		{
			name: "recorded blank description stays blank",
			log: client.AuditLog{Action: "account.update", Details: client.AuditLogDetails{
				{Key: "id", Value: "1"}, {Key: "username", Value: "new"}, {Key: "host", Value: "example.com"}, {Key: "port", Value: "22"}, {Key: "description", Value: ""},
			}},
			want:   []string{"new@example.com:22"},
			absent: []string{"Web server", "description"},
		},
		{
			name: "current names and missing ids in a list",
			log:  client.AuditLog{Action: "account.deploy.requested", Details: client.AuditLogDetails{{Key: "accountIds", Value: "1, 8"}}},
			want: []string{"Web server, 8"}, absent: []string{"current"},
		},
		{
			name:   "current connection when description missing",
			log:    client.AuditLog{Action: "link.create", Details: client.AuditLogDetails{{Key: "accountId", Value: "4"}}},
			want:   []string{"root@host.example:2222"},
			absent: []string{"#4", "current"},
		},
		{
			name: "missing account retains id",
			log:  client.AuditLog{Action: "account.set_active", Details: client.AuditLogDetails{{Key: "id", Value: "42"}}},
			want: []string{"42"},
		},
		{
			name: "link resolves account and key",
			log: client.AuditLog{Action: "link.create", Details: client.AuditLogDetails{
				{Key: "accountId", Value: "1"}, {Key: "publicKeyId", Value: "2"},
			}},
			want: []string{"Web server · workstation (#2)"}, absent: []string{"current"},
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
			want: []string{"ssh-ed25519 (#3), 9", "legacy line one line two"},
		},
		{
			name: "unknown action ids stay unchanged",
			log:  client.AuditLog{Action: "unknown", Details: client.AuditLogDetails{{Key: "id", Value: "1"}}},
			want: []string{"id 1"}, absent: []string{"new@example.com"},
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
			if strings.ContainsAny(got, "=\"") {
				t.Errorf("Details() = %q: no key=value and no quotes", got)
			}
			if strings.Count(got, "new@example.com:22") > 1 {
				t.Errorf("connection duplicated: %q", got)
			}
		})
	}
}

func TestDetailsLeavesBulkyDataOut(t *testing.T) {
	i18n.SetLang("en")
	got := New(nil, nil).Details(client.AuditLog{Details: client.AuditLogDetails{
		{Key: "data", Value: "long-key-data"}, {Key: "result", Value: "error"}, {Key: "error", Value: "failed"},
		{Key: "force", Value: "true"}, {Key: "comment", Value: ""},
	}})
	if want := "error · failed · force yes"; got != want {
		t.Fatalf("Details() = %q, want %q", got, want)
	}
}

func TestDetailsShowTimesLocally(t *testing.T) {
	i18n.SetLang("en")
	at := time.Date(2026, 12, 25, 23, 33, 38, 0, time.UTC)
	got := New(nil, nil).Details(client.AuditLog{Details: client.AuditLogDetails{
		{Key: "expiresAt", Value: at.Format(time.RFC3339)}, {Key: "note", Value: "2026"},
	}})
	if want := "expires " + at.Local().Format("2006-01-02 15:04") + " · note 2026"; got != want {
		t.Fatalf("Details() = %q, want %q", got, want)
	}
}

func TestVerifyDetailsUsesDescriptionWithoutDuplicatingConnection(t *testing.T) {
	i18n.SetLang("en")
	f := New([]client.Account{{
		Id: 16, Username: "root", Host: "192.0.2.1", Port: 22, Description: "Alex Server (Sargnagel/ACX)",
	}}, nil)
	entry := client.AuditLog{Action: "account.verify", Details: client.AuditLogDetails{
		{Key: "accountId", Value: "16"}, {Key: "connection", Value: "root@192.0.2.1:22"},
		{Key: "connector", Value: "ssh"}, {Key: "result", Value: "success"}, {Key: "keyCount", Value: "6"},
	}}
	want := "Alex Server (Sargnagel/ACX) · root@192.0.2.1:22 · success · keys 6 · connector ssh"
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
	if got := f.Details(client.AuditLog{Action: "account.update", Details: client.AuditLogDetails{{"result", "success"}, {"accountId", "4"}}}); !strings.HasPrefix(got, "root@host.example:2222 · ") {
		t.Fatalf("details start with the subject: %q", got)
	}
}
