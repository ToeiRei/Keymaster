// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/uptrace/bun"
)

// failAt fails the nth statement from now on, as if the caller had cancelled.
type failAt struct {
	n      int
	failed string
}

func (f *failAt) BeforeQuery(ctx context.Context, e *bun.QueryEvent) context.Context {
	// a commit takes no context
	if f.n == 0 || e.Query == "COMMIT" || e.Query == "ROLLBACK" {
		return ctx
	}
	if f.n--; f.n > 0 {
		return ctx
	}
	f.failed = e.Query
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	return ctx
}

func (f *failAt) AfterQuery(context.Context, *bun.QueryEvent) {}

// dump is every row of every table.
func dump(t *testing.T, c *Core) string {
	t.Helper()
	ctx := context.Background()
	var tables []string
	if err := c.bun.NewRaw("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name").Scan(ctx, &tables); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, table := range tables {
		var rows []map[string]any
		if err := c.bun.NewRaw("SELECT * FROM ?", bun.Ident(table)).Scan(ctx, &rows); err != nil {
			t.Fatal(err)
		}
		lines := make([]string, len(rows))
		for i, r := range rows {
			lines[i] = fmt.Sprint(r)
		}
		slices.Sort(lines)
		fmt.Fprintf(&b, "%s\n%s\n", table, strings.Join(lines, "\n"))
	}
	return b.String()
}

// Whatever statement of a change fails, the change fails as a whole and says
// so.
func TestAChangeIsAllOrNothing(t *testing.T) {
	secret := map[string]string{"succeed": "true"}
	later := time.Now().Add(48 * time.Hour)
	var backup []byte
	var digest string
	changes := map[string]func(ctx context.Context, s *story) error{
		"CreatePublicKey": func(ctx context.Context, s *story) error {
			_, err := s.CreatePublicKey(ctx, key3, "c", "", later)
			return err
		},
		"AddPublicKey": func(ctx context.Context, s *story) error {
			_, err := s.AddPublicKey(ctx, api.NewPublicKey{"ssh-ed25519", strings.Fields(key3)[1], "c", "", later, []string{"x", "prod"}, false})
			return err
		},
		"UpdatePublicKey": func(ctx context.Context, s *story) error {
			_, err := s.UpdatePublicKey(ctx, 1, "c", "d", later)
			return err
		},
		"EditPublicKey": func(ctx context.Context, s *story) error {
			_, err := s.EditPublicKey(ctx, 1, "c", "d", later, []string{"y"})
			return err
		},
		"DeletePublicKeys": func(ctx context.Context, s *story) error { return s.DeletePublicKeys(ctx, 1, 2) },
		"SetPublicKeyTags": func(ctx context.Context, s *story) error { return s.SetPublicKeyTags(ctx, 1, []string{"y"}) },
		"ChangeKeyTags": func(ctx context.Context, s *story) error {
			return s.ChangeKeyTags(ctx, []api.PublicKeyId{1, 2}, []string{"z"}, []string{"admins"})
		},
		"CreateAccount": func(ctx context.Context, s *story) error {
			_, err := s.CreateAccount(ctx, "root", "new", 22, "", "mock", secret)
			return err
		},
		"AddAccount": func(ctx context.Context, s *story) error {
			_, err := s.AddAccount(ctx, api.AccountData{"root", "new", 22, "", "mock", secret, []string{"a"}, nil})
			return err
		},
		"UpdateAccount": func(ctx context.Context, s *story) error {
			_, err := s.UpdateAccount(ctx, 1, "root", "moved", 22, "", "mock", secret)
			return err
		},
		"EditAccount": func(ctx context.Context, s *story) error {
			_, err := s.EditAccount(ctx, 1, api.AccountData{"root", "moved", 22, "", "mock", secret, []string{"a"}, nil})
			return err
		},
		"SetAccountActive":  func(ctx context.Context, s *story) error { _, err := s.SetAccountActive(ctx, 1, false); return err },
		"SetAccountsActive": func(ctx context.Context, s *story) error { return s.SetAccountsActive(ctx, false, 1, 2) },
		"DeleteAccounts":    func(ctx context.Context, s *story) error { return s.DeleteAccounts(ctx, 1, 2) },
		"SetAccountTags":    func(ctx context.Context, s *story) error { return s.SetAccountTags(ctx, 1, []string{"a"}) },
		"ChangeAccountTags": func(ctx context.Context, s *story) error {
			return s.ChangeAccountTags(ctx, []api.AccountId{1, 2}, []string{"z"}, []string{"prod"})
		},
		"UpdateTag": func(ctx context.Context, s *story) error { return s.UpdateTag(ctx, "prod", "blue", "x") },
		"RenameTag": func(ctx context.Context, s *story) error { return s.RenameTag(ctx, "prod", "mx") },
		"EditTag": func(ctx context.Context, s *story) error {
			return s.EditTag(ctx, "prod", api.Tag{Name: "mx", Color: "blue"})
		},
		"MergeTags":  func(ctx context.Context, s *story) error { return s.MergeTags(ctx, []string{"mx", "admins"}, "prod") },
		"DeleteTags": func(ctx context.Context, s *story) error { return s.DeleteTags(ctx, "prod", "mx") },
		"CreateRule": func(ctx context.Context, s *story) error {
			_, err := s.CreateRule(ctx, api.Rule{PublicKeyId: 2, AccountId: 2})
			return err
		},
		"UpdateRule": func(ctx context.Context, s *story) error { _, err := s.UpdateRule(ctx, 1, later); return err },
		"DeleteRule": func(ctx context.Context, s *story) error { return s.DeleteRule(ctx, 1) },
		"ChangeRules": func(ctx context.Context, s *story) error {
			return s.ChangeRules(ctx, []api.Rule{{PublicKeyId: 2, AccountId: 2}}, []api.RuleId{1, 2})
		},
		"AddDevice":         func(ctx context.Context, s *story) error { _, err := s.AddDevice(ctx, "tablet", key1); return err },
		"LockDevice":        func(ctx context.Context, s *story) error { return s.LockDevice(ctx, s.id) },
		"RemoveDevice":      func(ctx context.Context, s *story) error { return s.RemoveDevice(ctx, s.id) },
		"SetServerPassword": func(ctx context.Context, s *story) error { return s.SetServerPassword(ctx, "correct horse") },
		"RollbackDevice": func(ctx context.Context, s *story) error {
			_, err := s.RollbackDevice(ctx, s.id, time.Now().Add(-time.Hour), digest)
			return err
		},
		"ImportData": func(ctx context.Context, s *story) error { return s.ImportData(ctx, bytes.NewReader(backup)) },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStory(t)
			ctx := t.Context()
			must(s.CreatePublicKey(ctx, key1, "a", "", time.Time{}))(s)
			must(s.CreatePublicKey(ctx, key2, "b", "", time.Time{}))(s)
			for _, host := range []string{"web", "mail"} {
				must(s.AddAccount(ctx, api.AccountData{"root", host, 22, "", "mock", secret, []string{"prod", "mx"}, nil}))(s)
			}
			s.ok(s.SetPublicKeyTags(ctx, 1, []string{"admins", "prod"}))
			for _, r := range []api.Rule{{PublicKeyTag: "admins", AccountTag: "prod"}, {PublicKeyTag: "admins", AccountTag: "mx", ExpiresAt: later}, {PublicKeyId: 1, AccountId: 1}} {
				must(s.CreateRule(ctx, r))(s)
			}
			s.ok(s.UpdateTag(ctx, "prod", "red", "live"))
			var saved bytes.Buffer
			s.ok(s.ExportData(ctx, &saved, api.ExportOptions{Audit: true}))
			must(s.UpdatePublicKey(s.phone, 1, "evil", "", later))(s)
			s.ok(s.SetAccountTags(s.phone, 2, []string{"prod", "mx", "evil"}))
			must(s.AddAccount(s.phone, api.AccountData{"root", "evil", 22, "", "mock", secret, []string{"evil"}, nil}))(s)
			s.ok(s.DeleteRules(s.phone, 3))
			if name == "ImportData" {
				backup = saved.Bytes()
			}
			if name == "RollbackDevice" {
				digest = must(s.PreviewRollback(ctx, s.id, time.Now().Add(-time.Hour)))(s).Digest
			}

			hook := &failAt{}
			s.bun = s.bun.(*bun.DB).WithQueryHook(hook)
			before := dump(t, s.Core)
			for n := 1; ; n++ {
				if n > 500 {
					t.Fatal("never succeeds")
				}
				hook.n, hook.failed = n, ""
				err := change(ctx, s)
				hook.n = 0
				if hook.failed == "" {
					s.ok(err)
					if dump(t, s.Core) == before {
						t.Error("the change does nothing, so this tests nothing")
					}
					t.Logf("%d statements", n-1)
					return
				}
				if !errors.Is(err, context.Canceled) {
					t.Errorf("statement %d failed, but the change returned %v: %.200s", n, err, hook.failed)
				}
				if after := dump(t, s.Core); after != before {
					old := strings.Split(before, "\n")
					left := slices.DeleteFunc(strings.Split(after, "\n"), func(l string) bool { return slices.Contains(old, l) })
					t.Fatalf("statement %d failed (%.100s) and left\n%.700s", n, hook.failed, strings.Join(left, "\n"))
				}
			}
		})
	}
}
