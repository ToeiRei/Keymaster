// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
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
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.set_links")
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
	var models []any
	if accounts > 0 {
		models = append(models, &as)
	}
	if keys > 0 {
		models = append(models, &ks)
	}
	for _, model := range models {
		if _, err := c.bun.NewInsert().Model(model).Exec(ctx); err != nil {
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
	return client.Link{client.AccountId(a), client.PublicKeyId(k), expires}
}

func sameLinks(a, b []client.Link) bool {
	return slices.EqualFunc(a, b, func(x, y client.Link) bool {
		return x.AccountId == y.AccountId && x.PublicKeyId == y.PublicKeyId && x.ExpiresAt.Equal(y.ExpiresAt)
	})
}

func createLinks(t *testing.T, c client.Client, links ...client.Link) {
	t.Helper()
	for _, l := range links {
		if _, err := c.CreateLink(context.Background(), l.AccountId, l.PublicKeyId, l.ExpiresAt); err != nil {
			t.Fatal(err)
		}
	}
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

func TestSetLinks(t *testing.T) {
	ctx := context.Background()
	soon := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	later := soon.Add(48 * time.Hour)
	c, _ := newLinkClient(t, 3, 4)
	createLinks(t, c, link(1, 1, time.Time{}), link(1, 2, soon), link(1, 3, soon), link(2, 1, soon))
	before := len(auditRows(t, c))

	if err := c.SetLinksForAccount(ctx, 1, map[client.PublicKeyId]time.Time{4: later, 3: soon, 2: {}}); err != nil {
		t.Fatal(err)
	}
	want := []client.Link{link(1, 2, time.Time{}), link(1, 3, soon), link(1, 4, later), link(2, 1, soon)}
	if got := linkRows(t, c); !sameLinks(got, want) {
		t.Errorf("for account: links = %v, want %v", got, want)
	}

	if err := c.SetLinksForPublicKey(ctx, 4, map[client.AccountId]time.Time{3: {}, 2: soon}); err != nil {
		t.Fatal(err)
	}
	want = []client.Link{link(1, 2, time.Time{}), link(1, 3, soon), link(2, 1, soon), link(2, 4, soon), link(3, 4, time.Time{})}
	if got := linkRows(t, c); !sameLinks(got, want) {
		t.Errorf("for key: links = %v, want %v", got, want)
	}

	wantAudit := []string{
		"link.delete accountId=1 publicKeyId=1",
		"link.update accountId=1 publicKeyId=2 expiresAt=never",
		"link.create accountId=1 publicKeyId=4 expiresAt=2031-02-05T04:05:06Z",
		"link.delete accountId=1 publicKeyId=4",
		"link.create accountId=2 publicKeyId=4 expiresAt=2031-02-03T04:05:06Z",
		"link.create accountId=3 publicKeyId=4 expiresAt=never",
	}
	if got := auditRows(t, c)[before:]; !slices.Equal(got, wantAudit) {
		t.Errorf("audit = %q, want %q", got, wantAudit)
	}
}

func TestSetLinksInTransaction(t *testing.T) {
	ctx := context.Background()
	soon := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	c, _ := newLinkClient(t, 2, 2)
	createLinks(t, c, link(1, 1, soon))
	links, audit := linkRows(t, c), auditRows(t, c)
	later := errors.New("later step")

	err := c.WithTransaction(ctx, func(ctx context.Context, tc client.Client) error {
		if err := tc.SetLinksForAccount(ctx, 1, map[client.PublicKeyId]time.Time{2: soon}); err != nil {
			return err
		}
		return later
	})
	if !errors.Is(err, later) || !sameLinks(linkRows(t, c), links) || !slices.Equal(auditRows(t, c), audit) {
		t.Fatalf("rollback after a later step: %v, links %v", err, linkRows(t, c))
	}
}

func TestSetLinksStatements(t *testing.T) {
	ctx := context.Background()
	c, rec := newLinkClient(t, 20, 2)
	later := time.Now().Add(time.Hour).Truncate(time.Second)
	accounts := func(from, to int, expires time.Time, into map[client.AccountId]time.Time) map[client.AccountId]time.Time {
		for a := from; a <= to; a++ {
			into[client.AccountId(a)] = expires
		}
		return into
	}
	if err := c.SetLinksForPublicKey(ctx, 1, accounts(1, 10, time.Time{}, map[client.AccountId]time.Time{})); err != nil {
		t.Fatal(err)
	}
	rec.take()

	// One statement per kind and one for the audit log, whatever the count.
	mixed := accounts(1, 5, later, accounts(11, 20, time.Time{}, map[client.AccountId]time.Time{}))
	if err := c.SetLinksForPublicKey(ctx, 1, mixed); err != nil {
		t.Fatal(err)
	}
	if got := verbs(rec.take()); !slices.Equal(got, []string{"BEGIN", "SELECT", "DELETE", "UPDATE", "INSERT", "INSERT", "COMMIT"}) {
		t.Errorf("statements %v", got)
	}

	// A second expiry is a second UPDATE.
	two := accounts(1, 5, time.Time{}, accounts(11, 15, later, map[client.AccountId]time.Time{}))
	err := c.WithTransaction(ctx, func(ctx context.Context, tc client.Client) error {
		return tc.SetLinksForPublicKey(ctx, 1, two)
	})
	if got := verbs(rec.take()); err != nil || !slices.Equal(got, []string{"BEGIN", "SAVEPOINT", "SELECT", "DELETE", "UPDATE", "UPDATE", "INSERT", "RELEASE", "COMMIT"}) {
		t.Errorf("in a transaction: %v, statements %v", err, got)
	}
	var want []client.Link
	for _, a := range []int{1, 2, 3, 4, 5} {
		want = append(want, link(a, 1, time.Time{}))
	}
	for _, a := range []int{11, 12, 13, 14, 15} {
		want = append(want, link(a, 1, later))
	}
	if got := linkRows(t, c); !sameLinks(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}

	// Unchanged links only read, also with the expiry in another zone.
	rec.take()
	same := accounts(1, 5, time.Time{}, accounts(11, 15, later.In(time.FixedZone("UTC+3", 3*3600)), map[client.AccountId]time.Time{}))
	if err := c.SetLinksForPublicKey(ctx, 1, same); err != nil {
		t.Fatal(err)
	}
	if got := verbs(rec.take()); !slices.Equal(got, []string{"BEGIN", "SELECT", "COMMIT"}) {
		t.Errorf("unchanged: statements %v", got)
	}

	// No links deletes all.
	if err := c.SetLinksForPublicKey(ctx, 1, nil); err != nil {
		t.Fatal(err)
	}
	if got := verbs(rec.take()); !slices.Equal(got, []string{"BEGIN", "SELECT", "DELETE", "INSERT", "COMMIT"}) {
		t.Errorf("none: statements %v", got)
	}
	if got := linkRows(t, c); len(got) != 0 {
		t.Errorf("links = %v, want none", got)
	}
}

// TestSetLinksBatches spreads more than linkBatch links of one account over
// several statements of each kind.
func TestSetLinksBatches(t *testing.T) {
	ctx := context.Background()
	n := linkBatch + 1
	c, rec := newLinkClient(t, 1, n)
	keys := make(map[client.PublicKeyId]time.Time, n)
	for k := 1; k <= n; k++ {
		keys[client.PublicKeyId(k)] = time.Time{}
	}
	if err := c.SetLinksForAccount(ctx, 1, keys); err != nil {
		t.Fatal(err)
	}
	if got := verbs(rec.take()); !slices.Equal(got, []string{"BEGIN", "SELECT", "INSERT", "INSERT", "INSERT", "INSERT", "COMMIT"}) {
		t.Errorf("statements %v", got)
	}
	if got := len(linkRows(t, c)); got != n {
		t.Errorf("%d links, want %d", got, n)
	}
	rec.take()
	if err := c.SetLinksForAccount(ctx, 1, nil); err != nil {
		t.Fatal(err)
	}
	if got := verbs(rec.take()); !slices.Equal(got, []string{"BEGIN", "SELECT", "DELETE", "DELETE", "INSERT", "INSERT", "COMMIT"}) {
		t.Errorf("delete: statements %v", got)
	}
	if got := len(auditRows(t, c)); got != 2*n {
		t.Errorf("%d audit entries, want %d", got, 2*n)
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
