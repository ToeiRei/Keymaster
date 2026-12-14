// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/migrate"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db/migrations"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/connector"
)

// newTagClient opens a fresh client on an in-memory database.
func newTagClient(t *testing.T, name string) *Client {
	t.Helper()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.tags."+name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

// TestUpgrade_GlobalKeysKeepDeployRecords seeds a database at the migration
// before tags with global keys, upgrades it and checks the records a deploy
// writes are those the old code wrote (global keys first, then linked keys,
// each by id; a global key's expiry is its own), so no host turns dirty.
func TestUpgrade_GlobalKeysKeepDeployRecords(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")

	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	old := bun.NewDB(conn, sqlitedialect.New())
	before := migrate.NewMigrations()
	for _, m := range migrations.Migrations.Sorted() {
		if m.Name >= "00000000000010" {
			break
		}
		before.Add(m)
	}
	migrator := migrate.NewMigrator(old, before)
	if err := migrator.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(240 * time.Hour).UTC().Truncate(time.Second)
	past := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO accounts (id, username, host, connector, connector_secret) VALUES (1, 'root', 'a.example', 'mock', '{"succeed":true}')`, nil},
		{`INSERT INTO public_keys (id, algorithm, data, comment, is_global, expires_at) VALUES
			(1, 'ssh-ed25519', 'linked', 'linked', false, NULL),
			(2, 'ssh-ed25519', 'global', 'global', true, NULL),
			(3, 'ssh-ed25519', 'expiring', 'global expiring', true, ?),
			(4, 'ssh-ed25519', 'expired', 'global expired', true, ?),
			(5, 'ssh-ed25519', 'unlinked', 'unlinked', false, NULL)`, []any{future, past}},
		{`INSERT INTO links (account_id, public_key_id, expires_at) VALUES (1, 1, ?)`, []any{future}},
	} {
		if _, err := old.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	c, err := NewBunClient(config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: path}}, log.Default(), "test.keymaster.tags.upgrade")
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })

	account, err := c.GetAccount(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	con, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.accountDeployData(ctx, con, account)
	if err != nil {
		t.Fatal(err)
	}
	want := []connector.DeployRecord{
		{Algorithm: "ssh-ed25519", Data: "global", Comment: "global", IsGlobal: true},
		{Algorithm: "ssh-ed25519", Data: "expiring", Comment: "global expiring", IsGlobal: true, ExpiresAt: future},
		{Algorithm: "ssh-ed25519", Data: "linked", Comment: "linked", ExpiresAt: future},
	}
	if len(data.Records) != len(want) {
		t.Fatalf("records = %+v, want %+v", data.Records, want)
	}
	for i := range want {
		got := data.Records[i]
		if got.Algorithm != want[i].Algorithm || got.Data != want[i].Data || got.Comment != want[i].Comment ||
			got.IsGlobal != want[i].IsGlobal || !got.ExpiresAt.Equal(want[i].ExpiresAt) {
			t.Errorf("record %d = %+v, want %+v", i, got, want[i])
		}
	}

	keys, err := c.ListPublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := c.ListRules(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		if wantAll := k.Id >= 2 && k.Id <= 4; ruleset.AllAccounts(rules, k, time.Now()) != wantAll {
			t.Errorf("key %d (%s): for all accounts = %v", k.Id, k.Comment, !wantAll)
		}
	}
}

// TestTagsMakeAccountsDirty checks that a rule by tags reaches an account
// once it is tagged, which shows as dirty, and leaves again on untagging.
func TestTagsMakeAccountsDirty(t *testing.T) {
	ctx := context.Background()
	c := newTagClient(t, "dirty")
	account, err := c.CreateAccount(ctx, "root", "a.example", 22, "", "mock", map[string]string{"succeed": "true"})
	if err != nil {
		t.Fatal(err)
	}
	key, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8 ansible", "ansible", "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	progress := make(chan client.ProgressAccounts, 16)
	go func() {
		for range progress {
		}
	}()
	t.Cleanup(func() { close(progress) })
	deploy := func() {
		t.Helper()
		if err := c.DeployAccounts(ctx, nil, progress, account.Id); err != nil {
			t.Fatalf("deploy: %v", err)
		}
	}
	dirty := func() bool {
		t.Helper()
		account, err := c.GetAccount(ctx, account.Id)
		if err != nil {
			t.Fatal(err)
		}
		d, err := c.IsAccountDirty(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	deploy()
	if dirty() {
		t.Fatal("clean after deploy")
	}

	if err := c.SetPublicKeyTags(ctx, key.Id, []string{"Ansible"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateRule(ctx, client.Rule{PublicKeyTag: "ansible", AccountTag: "os:debian"}); err != nil {
		t.Fatal(err)
	}
	if dirty() {
		t.Fatal("a rule for a tag nobody has changes nothing")
	}
	if err := c.SetAccountTags(ctx, account.Id, []string{"os:debian", "site:berlin"}); err != nil {
		t.Fatal(err)
	}
	if !dirty() {
		t.Fatal("tagging the account must bring the key")
	}
	access, err := c.ListAccountAccess(ctx, account.Id)
	if err != nil || len(access) != 1 || access[0].PublicKey.Id != key.Id || len(access[0].Via) != 1 || access[0].Via[0].Rule == 0 {
		t.Fatalf("access = %+v, %v", access, err)
	}
	dirtyList, err := c.ListAccountsDirty(ctx)
	if err != nil || len(dirtyList) != 1 {
		t.Fatalf("ListAccountsDirty = %v, %v", dirtyList, err)
	}
	deploy()
	if dirty() {
		t.Fatal("clean after deploying the rule")
	}
	if err := c.SetAccountTags(ctx, account.Id, []string{"site:berlin"}); err != nil {
		t.Fatal(err)
	}
	if !dirty() {
		t.Fatal("untagging the account must take the key away")
	}
}

func TestTagsAndRulesCRUD(t *testing.T) {
	ctx := context.Background()
	c := newTagClient(t, "crud")
	account, err := c.CreateAccount(ctx, "root", "a.example", 22, "", "mock", map[string]string{"succeed": "true"})
	if err != nil {
		t.Fatal(err)
	}
	key, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8 me", "me", "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}

	if err := c.SetPublicKeyTags(ctx, key.Id, []string{"Mine", "nitrokey", "mine"}); err != nil {
		t.Fatal(err)
	}
	if k, err := c.GetPublicKey(ctx, key.Id); err != nil || !slices.Equal(k.Tags, []string{"mine", "nitrokey"}) {
		t.Fatalf("key tags = %v, %v", k.Tags, err)
	}
	if err := c.SetPublicKeyTags(ctx, key.Id, []string{"bad tag"}); err == nil {
		t.Fatal("an invalid tag must be rejected")
	}
	if err := c.SetPublicKeyTags(ctx, key.Id+100, []string{"x"}); err == nil {
		t.Fatal("tagging an unknown key must fail")
	}
	if err := c.SetAccountTags(ctx, account.Id, []string{"os:debian"}); err != nil {
		t.Fatal(err)
	}
	if a, err := c.GetAccount(ctx, account.Id); err != nil || !slices.Equal(a.Tags, []string{"os:debian"}) {
		t.Fatalf("account tags = %v, %v", a.Tags, err)
	}

	rule, err := c.CreateRule(ctx, client.Rule{PublicKeyTag: "MINE", AccountTag: "os:debian"})
	if err != nil || rule.Id == 0 || rule.PublicKeyTag != "mine" {
		t.Fatalf("CreateRule = %+v, %v", rule, err)
	}
	if _, err := c.CreateRule(ctx, client.Rule{PublicKeyTag: "mine", AccountTag: "os:debian"}); err == nil {
		t.Fatal("a duplicate rule must be rejected")
	}
	if _, err := c.CreateRule(ctx, client.Rule{}); err == nil {
		t.Fatal("all keys for all accounts must be rejected")
	}
	if _, err := c.CreateRule(ctx, client.Rule{PublicKeyId: key.Id + 100}); err == nil {
		t.Fatal("a rule for an unknown key must be rejected")
	}
	past := time.Now().Add(-time.Hour)
	if rule, err = c.UpdateRule(ctx, rule.Id, past); err != nil || rule.ExpiresAt.IsZero() {
		t.Fatalf("UpdateRule = %+v, %v", rule, err)
	}
	if rules, err := c.ListRules(ctx, false); err != nil || len(rules) != 0 {
		t.Fatalf("expired rules are left out: %v, %v", rules, err)
	}
	if rules, err := c.ListRules(ctx, true); err != nil || len(rules) != 1 {
		t.Fatalf("expired rules are listed on request: %v, %v", rules, err)
	}

	if err := c.UpdateTag(ctx, "Mine", "", "my own keys, all of them"); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateTag(ctx, "os:debian", "#ABC", ""); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateTag(ctx, "os:debian", "purple", ""); err == nil {
		t.Fatal("an unknown color must be rejected")
	}
	tags, err := c.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]client.Tag{}
	for _, tag := range tags {
		byName[tag.Name] = tag
	}
	if got := byName["mine"]; got.PublicKeys != 1 || got.Rules != 1 || got.Color != "" || got.Description != "my own keys, all of them" {
		t.Errorf("mine = %+v", got)
	}
	if got := byName["os:debian"]; got.Accounts != 1 || got.Rules != 1 || got.Color != "#aabbcc" {
		t.Errorf("os:debian = %+v", got)
	}
	if got := byName["nitrokey"]; got.PublicKeys != 1 || got.Rules != 0 {
		t.Errorf("nitrokey = %+v", got)
	}

	// renaming onto a tag in use merges: rows, rules and metadata
	if _, err := c.CreateRule(ctx, client.Rule{PublicKeyTag: "nitrokey", AccountTag: "os:debian"}); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateTag(ctx, "nitrokey", "red", "hardware"); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameTag(ctx, "Mine", "nitrokey"); err != nil {
		t.Fatal(err)
	}
	if k, err := c.GetPublicKey(ctx, key.Id); err != nil || !slices.Equal(k.Tags, []string{"nitrokey"}) {
		t.Fatalf("key tags after rename = %v, %v", k.Tags, err)
	}
	rules, err := c.ListRules(ctx, true)
	if err != nil || len(rules) != 1 || rules[0].PublicKeyTag != "nitrokey" || !rules[0].ExpiresAt.IsZero() {
		t.Fatalf("merged rules = %+v, %v; want one, never expiring", rules, err)
	}
	tags, err = c.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(tags, func(tag client.Tag) bool { return tag.Name == "mine" }); i >= 0 {
		t.Errorf("old tag survived: %+v", tags[i])
	}
	if i := slices.IndexFunc(tags, func(tag client.Tag) bool { return tag.Name == "nitrokey" }); i < 0 || tags[i].Color != "red" || tags[i].Description != "hardware" {
		t.Errorf("the target's metadata must win: %+v", tags)
	}
	if err := c.RenameTag(ctx, "nobody", "x"); err == nil {
		t.Fatal("renaming an unused tag must fail")
	}

	// clearing both fields drops the metadata, the tag stays while in use
	if err := c.UpdateTag(ctx, "nitrokey", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateRule(ctx, client.Rule{PublicKeyId: key.Id}); err != nil {
		t.Fatal(err)
	}

	// deleting key and account removes their tags and rules
	if err := c.DeletePublicKeys(ctx, key.Id); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteAccounts(ctx, account.Id); err != nil {
		t.Fatal(err)
	}
	rules, err = c.ListRules(ctx, true)
	if err != nil || len(rules) != 1 {
		t.Fatalf("only the rule by tags is left: %+v, %v", rules, err)
	}
	tags, err = c.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range tags {
		if tag.PublicKeys != 0 || tag.Accounts != 0 {
			t.Errorf("tag rows of deleted records survived: %+v", tag)
		}
	}

	var actions []string
	logs, err := c.ListAuditLogs(ctx, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		actions = append(actions, l.Action)
		if l.Action == "public_key.delete" && !strings.Contains(l.Details.String(), "rules=") {
			t.Errorf("the delete entry must list the removed rules: %s", l.Details)
		}
	}
	for _, want := range []string{"public_key.tags", "account.tags", "rule.create", "rule.update", "tag.update", "tag.rename"} {
		if !slices.Contains(actions, want) {
			t.Errorf("no %s audit entry in %v", want, actions)
		}
	}
}

// TestExportImportTagsAndRules round-trips tags, rules and tag metadata
// through full and merge restores, and restores a snapshot taken before
// tags with its global key as a rule for all accounts.
func TestExportImportTagsAndRules(t *testing.T) {
	ctx := context.Background()
	src := newTagClient(t, "export")
	account, err := src.CreateAccount(ctx, "root", "a.example", 22, "", "mock", map[string]string{"succeed": "true"})
	if err != nil {
		t.Fatal(err)
	}
	key, err := src.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8 me", "me", "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	for _, err := range []error{
		src.SetPublicKeyTags(ctx, key.Id, []string{"mine"}),
		src.SetAccountTags(ctx, account.Id, []string{"os:debian"}),
		createRule(ctx, src, client.Rule{PublicKeyId: key.Id}),
		src.UpdateTag(ctx, "mine", "green", "my keys"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := src.CreateRule(ctx, client.Rule{PublicKeyTag: "mine", AccountTag: "os:debian", ExpiresAt: expires}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := src.ExportData(ctx, &buf, client.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	backup := buf.Bytes()

	check := func(label string, dst *Client) {
		t.Helper()
		keys, err := dst.ListPublicKeys(ctx)
		live, _ := dst.ListRules(ctx, false)
		if err != nil || len(keys) != 1 || !slices.Equal(keys[0].Tags, []string{"mine"}) || !ruleset.AllAccounts(live, keys[0], time.Now()) {
			t.Fatalf("%s: keys = %+v, %v", label, keys, err)
		}
		accounts, err := dst.ListAccounts(ctx)
		if err != nil || len(accounts) != 1 || !slices.Equal(accounts[0].Tags, []string{"os:debian"}) {
			t.Fatalf("%s: accounts = %+v, %v", label, accounts, err)
		}
		rules, err := dst.ListRules(ctx, true)
		if err != nil || len(rules) != 2 {
			t.Fatalf("%s: rules = %+v, %v", label, rules, err)
		}
		byTag := rules[slices.IndexFunc(rules, func(r client.Rule) bool { return r.PublicKeyTag != "" })]
		if byTag.AccountTag != "os:debian" || !byTag.ExpiresAt.Equal(expires) {
			t.Fatalf("%s: rule by tags = %+v", label, byTag)
		}
		tags, err := dst.ListTags(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if i := slices.IndexFunc(tags, func(tag client.Tag) bool { return tag.Name == "mine" }); i < 0 || tags[i].Color != "green" || tags[i].Description != "my keys" {
			t.Fatalf("%s: tags = %+v", label, tags)
		}
	}

	full := newTagClient(t, "import_full")
	if err := full.ImportData(ctx, bytes.NewReader(backup), true); err != nil {
		t.Fatalf("full import: %v", err)
	}
	check("full", full)
	if err := full.ImportData(ctx, bytes.NewReader(backup), true); err != nil {
		t.Fatalf("second full import: %v", err)
	}
	check("second full", full)

	merged := newTagClient(t, "import_merge")
	for range 2 {
		if err := merged.ImportData(ctx, bytes.NewReader(backup), false); err != nil {
			t.Fatalf("merge import: %v", err)
		}
		check("merge", merged)
	}

	// a backup from before tags: no tag tables, the key flagged global
	var old map[string]json.RawMessage
	if err := json.Unmarshal(backup, &old); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"public_key_tags", "account_tags", "rules", "tags"} {
		delete(old, field)
	}
	var oldKeys []map[string]any
	if err := json.Unmarshal(old["public_keys"], &oldKeys); err != nil {
		t.Fatal(err)
	}
	oldKeys[0]["IsGlobal"] = true
	registered := registeredBackupMigrations()
	for _, field := range []struct {
		name  string
		value any
	}{{"public_keys", oldKeys}, {"migration", registered[len(registered)-2]}} {
		if old[field.name], err = json.Marshal(field.value); err != nil {
			t.Fatal(err)
		}
	}
	oldBackup, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	for _, wipe := range []bool{true, false} {
		dst := newTagClient(t, fmt.Sprintf("import_old_%v", wipe))
		if err := dst.ImportData(ctx, bytes.NewReader(oldBackup), wipe); err != nil {
			t.Fatalf("import pre-tags backup (full=%v): %v", wipe, err)
		}
		keys, err := dst.ListPublicKeys(ctx)
		rules, _ := dst.ListRules(ctx, false)
		if err != nil || len(keys) != 1 || !ruleset.AllAccounts(rules, keys[0], time.Now()) || len(keys[0].Tags) != 0 {
			t.Fatalf("pre-tags backup (full=%v): keys = %+v, %v", wipe, keys, err)
		}
	}
}

// createRule is CreateRule for a list of errors.
func createRule(ctx context.Context, c client.Client, r client.Rule) error {
	_, err := c.CreateRule(ctx, r)
	return err
}
