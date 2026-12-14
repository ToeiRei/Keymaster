// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"testing"
	"time"
)

// TestLinksToRules checks that links become rules with their expiry and back.
func TestLinksToRules(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateAll(t, db)
	if tableExists(t, db, "links") {
		t.Fatal("links survived the migration")
	}
	// back to links, with a rule for a tag that must stay a rule
	if err := linksToRulesDown(ctx, db); err != nil {
		t.Fatalf("down: %v", err)
	}
	expires := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	exec(t, db, `INSERT INTO links (account_id, public_key_id, expires_at) VALUES (1, 2, NULL), (3, 4, ?)`, expires)
	exec(t, db, `INSERT INTO rules (public_key_tag, account_id) VALUES ('mine', 1)`)

	if err := linksToRulesUp(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	if tableExists(t, db, "links") {
		t.Fatal("links survived")
	}
	var rules []tagsRule
	if err := db.NewSelect().Model(&rules).Where("public_key_id IS NOT NULL").Order("id").Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 ||
		rules[0].PublicKeyID.Int64 != 2 || rules[0].AccountID.Int64 != 1 || rules[0].ExpiresAt.Valid ||
		rules[1].PublicKeyID.Int64 != 4 || rules[1].AccountID.Int64 != 3 || !rules[1].ExpiresAt.Time.Equal(expires) {
		t.Fatalf("rules = %+v, want one per link with its expiry", rules)
	}

	exec(t, db, `INSERT INTO rules (public_key_tag, account_tag) VALUES ('', 'lab')`) // all keys: gone on rollback
	if err := linksToRulesDown(ctx, db); err != nil {
		t.Fatalf("down again: %v", err)
	}
	var links []linksLink
	if err := db.NewSelect().Model(&links).Order("account_id").Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(links) != 2 || links[1].AccountID != 3 || !links[1].ExpiresAt.Time.Equal(expires) {
		t.Fatalf("links after rollback = %+v", links)
	}
	var left []tagsRule
	if err := db.NewSelect().Model(&left).Scan(ctx); err != nil || len(left) != 1 || left[0].PublicKeyTag != "mine" {
		t.Fatalf("rules after rollback = %+v, %v; want only the tag rule", left, err)
	}
}
