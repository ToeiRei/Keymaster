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
		// messageID is the i18n key of the error.
		messageID string
		args      []any
	}{
		{"update missing", []client.LinkChange{change(client.LinkCreate, 2, 2, soon), change(client.LinkUpdate, 3, 3, soon), change(client.LinkDelete, 3, 2, soon)},
			"errors.client.link_not_found", []any{client.AccountId(3), client.PublicKeyId(3)}},
		{"delete missing", []client.LinkChange{change(client.LinkCreate, 2, 2, soon), change(client.LinkDelete, 3, 2, soon)},
			"errors.client.link_not_found", []any{client.AccountId(3), client.PublicKeyId(2)}},
		{"first missing named", []client.LinkChange{change(client.LinkDelete, 1, 1, soon), change(client.LinkDelete, 3, 1, soon), change(client.LinkUpdate, 2, 3, soon)},
			"errors.client.link_not_found", []any{client.AccountId(3), client.PublicKeyId(1)}},
		{"create existing", []client.LinkChange{change(client.LinkDelete, 1, 1, soon), change(client.LinkCreate, 1, 2, soon)},
			"errors.client.link_exists", []any{client.AccountId(1), client.PublicKeyId(2)}},
		{"create existing named before later missing", []client.LinkChange{change(client.LinkCreate, 1, 1, soon), change(client.LinkDelete, 3, 3, soon)},
			"errors.client.link_exists", []any{client.AccountId(1), client.PublicKeyId(1)}},
		{"pair twice", []client.LinkChange{change(client.LinkCreate, 2, 2, soon), change(client.LinkDelete, 2, 2, soon)},
			"errors.client.link_change_duplicate", []any{client.AccountId(2), client.PublicKeyId(2)}},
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
			if !errors.As(err, &le) || le.MessageID() != tt.messageID || err.Error() != i18n.NewError(tt.messageID, tt.args...).Error() {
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
	later := time.Now().Add(time.Hour).Truncate(time.Second)
	var creates, updates, deletes []client.LinkChange
	for a := 1; a <= 20; a++ {
		creates = append(creates, change(client.LinkCreate, a, 1, time.Time{}))
		updates = append(updates, change(client.LinkUpdate, a, 1, later))
		deletes = append(deletes, change(client.LinkDelete, a, 1, time.Time{}))
	}
	if err := c.ChangeLinks(ctx); err != nil || len(rec.take()) != 0 {
		t.Fatalf("empty input ran statements: %v", err)
	}
	if err := c.ChangeLinks(ctx, creates[:10]...); err != nil {
		t.Fatal(err)
	}
	rec.take()

	// The changes share key 1, so they are one group: one statement per kind
	// and one for the audit log, whatever the count.
	mixed := slices.Concat(creates[10:], updates[:5], deletes[5:10])
	if err := c.ChangeLinks(ctx, mixed...); err != nil {
		t.Fatal(err)
	}
	if got := verbs(rec.take()); !slices.Equal(got, []string{"BEGIN", "SELECT", "DELETE", "UPDATE", "INSERT", "INSERT", "COMMIT"}) {
		t.Errorf("statements %v", got)
	}
	// A second expiry is a second UPDATE.
	err := c.WithTransaction(ctx, func(ctx context.Context, tc client.Client) error {
		return tc.ChangeLinks(ctx, slices.Concat(updates[10:15], []client.LinkChange{change(client.LinkUpdate, 16, 1, time.Time{})}, deletes[:5])...)
	})
	if got := verbs(rec.take()); err != nil || !slices.Equal(got, []string{"BEGIN", "SAVEPOINT", "SELECT", "DELETE", "UPDATE", "UPDATE", "INSERT", "RELEASE", "COMMIT"}) {
		t.Errorf("in a transaction: %v, statements %v", err, got)
	}
	var want []client.Link
	for a := 11; a <= 20; a++ {
		expires := time.Time{}
		if a <= 15 {
			expires = later
		}
		want = append(want, link(a, 1, expires))
	}
	if got := linkRows(t, c); !sameLinks(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}

// TestChangeLinksBatches spreads more than linkBatch links of one account over
// several statements of each kind.
func TestChangeLinksBatches(t *testing.T) {
	ctx := context.Background()
	n := linkBatch + 1
	c, rec := newLinkClient(t, 1, n)
	creates := make([]client.LinkChange, n)
	for k := range creates {
		creates[k] = change(client.LinkCreate, 1, k+1, time.Time{})
	}
	if err := c.ChangeLinks(ctx, creates...); err != nil {
		t.Fatal(err)
	}
	if got := verbs(rec.take()); !slices.Equal(got, []string{"BEGIN", "SELECT", "SELECT", "INSERT", "INSERT", "INSERT", "INSERT", "COMMIT"}) {
		t.Errorf("statements %v", got)
	}
	if got := len(linkRows(t, c)); got != n {
		t.Errorf("%d links, want %d", got, n)
	}
	if got := len(auditRows(t, c)); got != n {
		t.Errorf("%d audit entries, want %d", got, n)
	}
}

// verbs is the first word of each statement.
func verbs(statements []string) []string {
	verbs := make([]string, len(statements))
	for i, q := range statements {
		verbs[i], _, _ = strings.Cut(strings.TrimSpace(q), " ")
	}
	return verbs
}
