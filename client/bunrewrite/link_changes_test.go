// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"errors"
	"log"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
)

// statements records every statement bun runs, BEGIN and COMMIT included.
type statements struct {
	mu   sync.Mutex
	list []string
}

func (s *statements) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context { return ctx }

func (s *statements) AfterQuery(_ context.Context, e *bun.QueryEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, e.Query)
}

// take returns the statements so far and starts over.
func (s *statements) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.list
	s.list = nil
	return list
}

// newLinkClient is an in-memory client with accounts 1..accounts and public
// keys 1..keys, and a recorder of its statements.
func newLinkClient(t *testing.T, accounts, keys int) (*Client, *statements) {
	t.Helper()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.link_changes")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	seedLinkTargets(t, c, accounts, keys)
	rec := &statements{}
	c.bun = c.bun.(*bun.DB).WithQueryHook(rec)
	return c, rec
}

// seedLinkTargets inserts accounts and public keys with ids from 1.
func seedLinkTargets(t *testing.T, c *Client, accounts, keys int) {
	t.Helper()
	ctx := context.Background()
	as := make([]db.AccountModel, accounts)
	for i := range as {
		as[i] = db.AccountModel{ID: i + 1, Username: "user", Host: "host" + strconv.Itoa(i+1), Port: 22, IsActive: true, Connector: "mock"}
	}
	ks := make([]db.PublicKeyModel, keys)
	for i := range ks {
		ks[i] = db.PublicKeyModel{ID: i + 1, Algorithm: "ssh-ed25519", Data: "AAAA" + strconv.Itoa(i+1), Comment: "key" + strconv.Itoa(i+1)}
	}
	for _, models := range []any{&as, &ks} {
		if reflect.ValueOf(models).Elem().Len() == 0 {
			continue
		}
		if _, err := c.bun.NewInsert().Model(models).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// linkRows is the links table, ordered by pair.
func linkRows(t *testing.T, c *Client) []client.Link {
	t.Helper()
	var models []db.LinkModel
	if err := c.bun.NewSelect().Model(&models).Order("account_id", "public_key_id").Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	links := make([]client.Link, len(models))
	for i, m := range models {
		links[i] = modelToClientLink(m)
	}
	return links
}

// auditRows are the action and details of the audit log, oldest first.
func auditRows(t *testing.T, c *Client) []string {
	t.Helper()
	logs, err := c.ListAuditLogs(context.Background(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows := make([]string, len(logs))
	for i, l := range logs {
		rows[len(logs)-1-i] = l.Action + " " + l.Details.String()
	}
	return rows
}

func link(a, k int, expires time.Time) client.Link {
	return client.Link{AccountId: client.AccountId(a), PublicKeyId: client.PublicKeyId(k), ExpiresAt: expires}
}

func change(kind client.LinkChangeKind, a, k int, expires time.Time) client.LinkChange {
	return client.LinkChange{Kind: kind, AccountId: client.AccountId(a), PublicKeyId: client.PublicKeyId(k), ExpiresAt: expires}
}

func sameLinks(a, b []client.Link) bool {
	return slices.EqualFunc(a, b, func(x, y client.Link) bool {
		return x.AccountId == y.AccountId && x.PublicKeyId == y.PublicKeyId && x.ExpiresAt.Equal(y.ExpiresAt)
	})
}

func TestListLinks(t *testing.T) {
	ctx := context.Background()
	c, rec := newLinkClient(t, 33, 1)

	got, err := c.ListLinks(ctx, true)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty ListLinks = %v, %v", got, err)
	}
	if queries := rec.take(); len(queries) != 1 {
		t.Fatalf("empty ListLinks ran %d queries: %v", len(queries), queries)
	}

	now := time.Now().UTC().Truncate(time.Second)
	want := make([]client.Link, 33)
	for i := range want {
		expires := time.Time{}
		switch i {
		case 0:
			expires = now.Add(-time.Hour)
		case 1:
			expires = now.Add(time.Hour)
		}
		want[i] = link(i+1, 1, expires)
		if _, err := c.CreateLink(ctx, want[i].AccountId, want[i].PublicKeyId, expires); err != nil {
			t.Fatal(err)
		}
	}
	rec.take()

	for _, expired := range []bool{false, true} {
		expected := want
		if !expired {
			expected = want[1:]
		}
		got, err := c.ListLinks(ctx, expired)
		if err != nil {
			t.Fatal(err)
		}
		if queries := rec.take(); len(queries) != 1 {
			t.Fatalf("ListLinks(%v) ran %d queries: %v", expired, len(queries), queries)
		}
		if len(got) != len(expected) {
			t.Fatalf("ListLinks(%v) returned %d links, want %d", expired, len(got), len(expected))
		}
		for _, expectedLink := range expected {
			if !slices.ContainsFunc(got, func(l client.Link) bool {
				return sameLinks([]client.Link{l}, []client.Link{expectedLink})
			}) {
				t.Errorf("ListLinks(%v) missing link %+v", expired, expectedLink)
			}
		}
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.ListLinks(cancelled, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("ListLinks with canceled context: got %v, want context.Canceled", err)
	}
}

func TestChangeLinks(t *testing.T) {
	ctx := context.Background()
	soon := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	later := soon.Add(48 * time.Hour)
	c, _ := newLinkClient(t, 3, 3)
	for _, l := range []client.Link{link(1, 1, time.Time{}), link(1, 2, soon), link(2, 1, soon)} {
		if _, err := c.CreateLink(ctx, l.AccountId, l.PublicKeyId, l.ExpiresAt); err != nil {
			t.Fatal(err)
		}
	}
	before := len(auditRows(t, c))

	err := c.ChangeLinks(ctx,
		change(client.LinkDelete, 1, 1, time.Time{}),
		change(client.LinkCreate, 3, 3, later),
		change(client.LinkUpdate, 1, 2, time.Time{}),
		change(client.LinkUpdate, 2, 1, later),
		change(client.LinkCreate, 2, 2, time.Time{}),
	)
	if err != nil {
		t.Fatal(err)
	}

	want := []client.Link{link(1, 2, time.Time{}), link(2, 1, later), link(2, 2, time.Time{}), link(3, 3, later)}
	if got := linkRows(t, c); !sameLinks(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
	wantAudit := []string{
		"link.delete accountId=1 publicKeyId=1",
		"link.create accountId=3 publicKeyId=3 expiresAt=2031-02-05T04:05:06Z",
		"link.update accountId=1 publicKeyId=2 expiresAt=never",
		"link.update accountId=2 publicKeyId=1 expiresAt=2031-02-05T04:05:06Z",
		"link.create accountId=2 publicKeyId=2 expiresAt=never",
	}
	if got := auditRows(t, c)[before:]; !slices.Equal(got, wantAudit) {
		t.Errorf("audit = %q, want %q", got, wantAudit)
	}
}

func TestChangeLinksFailsWithoutWriting(t *testing.T) {
	soon := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	tests := []struct {
		name    string
		changes []client.LinkChange
		// messageID is the i18n key of the error, "" for a driver error.
		messageID string
		args      []any
	}{
		{"update missing", []client.LinkChange{change(client.LinkCreate, 2, 2, soon), change(client.LinkUpdate, 3, 3, soon), change(client.LinkDelete, 3, 2, soon)},
			"errors.client.link_not_found", []any{client.AccountId(3), client.PublicKeyId(3)}},
		{"delete missing", []client.LinkChange{change(client.LinkCreate, 2, 2, soon), change(client.LinkDelete, 3, 2, soon)},
			"errors.client.link_not_found", []any{client.AccountId(3), client.PublicKeyId(2)}},
		{"first missing named", []client.LinkChange{change(client.LinkDelete, 1, 1, soon), change(client.LinkDelete, 3, 1, soon), change(client.LinkUpdate, 2, 3, soon)},
			"errors.client.link_not_found", []any{client.AccountId(3), client.PublicKeyId(1)}},
		{"create existing", []client.LinkChange{change(client.LinkDelete, 1, 1, soon), change(client.LinkCreate, 1, 2, soon)}, "", nil},
		{"pair twice", []client.LinkChange{change(client.LinkCreate, 2, 2, soon), change(client.LinkDelete, 2, 2, soon)},
			"errors.client.link_change_duplicate", []any{client.AccountId(2), client.PublicKeyId(2)}},
		{"unknown kind", []client.LinkChange{change(0, 2, 2, soon)}, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			c, _ := newLinkClient(t, 3, 3)
			for _, l := range []client.Link{link(1, 1, time.Time{}), link(1, 2, soon)} {
				if _, err := c.CreateLink(ctx, l.AccountId, l.PublicKeyId, l.ExpiresAt); err != nil {
					t.Fatal(err)
				}
			}
			links, audit := linkRows(t, c), auditRows(t, c)

			err := c.ChangeLinks(ctx, tt.changes...)

			if err == nil {
				t.Fatal("no error")
			}
			var le *i18n.LocalizedError
			if tt.messageID != "" && (!errors.As(err, &le) || le.MessageID() != tt.messageID || err.Error() != i18n.NewError(tt.messageID, tt.args...).Error()) {
				t.Errorf("error = %v, want %s %v", err, tt.messageID, tt.args)
			}
			if got := linkRows(t, c); !sameLinks(got, links) {
				t.Errorf("links = %v, want %v", got, links)
			}
			if got := auditRows(t, c); !slices.Equal(got, audit) {
				t.Errorf("audit = %q, want %q", got, audit)
			}
		})
	}
}

func TestChangeLinksInTransaction(t *testing.T) {
	ctx := context.Background()
	soon := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	c, _ := newLinkClient(t, 2, 2)
	if _, err := c.CreateLink(ctx, 1, 1, soon); err != nil {
		t.Fatal(err)
	}
	links, audit := linkRows(t, c), auditRows(t, c)
	later := errors.New("later step")

	err := c.WithTransaction(ctx, func(ctx context.Context, tc client.Client) error {
		if err := tc.ChangeLinks(ctx, change(client.LinkCreate, 2, 2, soon), change(client.LinkDelete, 1, 1, soon)); err != nil {
			return err
		}
		return later
	})
	if !errors.Is(err, later) || !sameLinks(linkRows(t, c), links) || !slices.Equal(auditRows(t, c), audit) {
		t.Fatalf("rollback after a later step: %v, links %v", err, linkRows(t, c))
	}

	// A failed ChangeLinks leaves the surrounding transaction usable.
	err = c.WithTransaction(ctx, func(ctx context.Context, tc client.Client) error {
		if err := tc.ChangeLinks(ctx, change(client.LinkCreate, 2, 2, soon), change(client.LinkUpdate, 2, 1, soon)); err == nil {
			t.Error("update of a missing link succeeded")
		}
		_, err := tc.CreateLink(ctx, 2, 1, soon)
		return err
	})
	want := []client.Link{link(1, 1, soon), link(2, 1, soon)}
	if err != nil || !sameLinks(linkRows(t, c), want) || len(auditRows(t, c)) != len(audit)+1 {
		t.Fatalf("after failed ChangeLinks: %v, links %v", err, linkRows(t, c))
	}
}

func TestChangeLinksStatements(t *testing.T) {
	ctx := context.Background()
	c, rec := newLinkClient(t, 20, 2)
	var creates, updates, deletes []client.LinkChange
	for a := 1; a <= 20; a++ {
		creates = append(creates, change(client.LinkCreate, a, 1, time.Time{}))
		updates = append(updates, change(client.LinkUpdate, a, 1, time.Now().Add(time.Hour)))
		deletes = append(deletes, change(client.LinkDelete, a, 1, time.Time{}))
	}
	if err := c.ChangeLinks(ctx); err != nil || len(rec.take()) != 0 {
		t.Fatalf("empty input ran statements: %v", err)
	}
	if err := c.ChangeLinks(ctx, creates[:10]...); err != nil {
		t.Fatal(err)
	}
	rec.take()

	// One statement per kind and one for the audit log, whatever the count.
	mixed := slices.Concat(creates[10:], updates[:5], deletes[5:10])
	if err := c.ChangeLinks(ctx, mixed...); err != nil {
		t.Fatal(err)
	}
	if got := rec.take(); len(got) != 6 {
		t.Errorf("%d statements, want 6 (BEGIN, DELETE, UPDATE, INSERT, INSERT, COMMIT):\n%s", len(got), strings.Join(got, "\n"))
	}
	err := c.WithTransaction(ctx, func(ctx context.Context, tc client.Client) error {
		return tc.ChangeLinks(ctx, slices.Concat(updates[10:], deletes[:5])...)
	})
	if got := rec.take(); err != nil || len(got) != 2+5 {
		t.Errorf("in a transaction: %v, %d statements, want 7 (one savepoint):\n%s", err, len(got), strings.Join(got, "\n"))
	}
}

// TestLinkModelColumns guards ChangeLinks: on MySQL it updates a link by
// deleting and inserting it again, which loses any column it does not write.
// If links gets another column, make ChangeLinks carry it.
func TestLinkModelColumns(t *testing.T) {
	c, _ := newLinkClient(t, 0, 0)
	var columns []string
	for _, f := range c.bun.Dialect().Tables().Get(reflect.TypeFor[db.LinkModel]()).Fields {
		columns = append(columns, f.Name)
	}
	var table []string
	if err := c.bun.NewRaw("SELECT name FROM pragma_table_info('links') ORDER BY cid").Scan(context.Background(), &table); err != nil {
		t.Fatal(err)
	}
	want := []string{"account_id", "public_key_id", "expires_at"}
	if !slices.Equal(columns, want) || !slices.Equal(table, want) {
		t.Fatalf("links columns: model %v, table %v, want %v; see ChangeLinks", columns, table, want)
	}
}

// TestChangeLinksKeepsInputOutOfSQL checks that only numbers and timestamps
// reach the SQL: a zone name is never written, the instant is kept.
func TestChangeLinksKeepsInputOutOfSQL(t *testing.T) {
	ctx := context.Background()
	c, rec := newLinkClient(t, 1, 2)
	zone := time.FixedZone("x'); DROP TABLE links; --", 90*60)
	expires := time.Date(2031, 2, 3, 4, 5, 6, 789000, zone)
	if err := c.ChangeLinks(ctx, change(client.LinkCreate, 1, 1, expires), change(client.LinkCreate, 1, 2, expires)); err != nil {
		t.Fatal(err)
	}
	if err := c.ChangeLinks(ctx, change(client.LinkUpdate, 1, 2, expires.Add(time.Hour)), change(client.LinkDelete, 1, 1, time.Time{})); err != nil {
		t.Fatal(err)
	}
	for _, q := range rec.take() {
		if strings.Contains(q, "DROP") {
			t.Errorf("zone name in SQL: %s", q)
		}
	}
	if got, want := linkRows(t, c), []client.Link{link(1, 2, expires.Add(time.Hour))}; !sameLinks(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
	if got := auditRows(t, c); len(got) != 4 || got[2] != "link.update accountId=1 publicKeyId=2 expiresAt=2031-02-03T05:05:06+01:30" {
		t.Errorf("audit = %q", got)
	}
}
