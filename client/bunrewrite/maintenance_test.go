// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun/migrate"
)

func TestRotateAccountKey(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.rotate")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	rotate := func(host, succeed string) (string, error) {
		acc, err := c.CreateAccount(ctx, "root", host, 22, "", "mock", map[string]string{"succeed": succeed})
		if err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
		before, _ := acc.ConnectorSecret.Serialize()
		progress := make(chan client.ProgressAccount, 16)
		err = c.RotateAccountKey(ctx, nil, progress, acc.Id, "")
		close(progress)

		after, getErr := c.GetAccount(ctx, acc.Id)
		if getErr != nil {
			t.Fatalf("GetAccount: %v", getErr)
		}
		serialized, _ := after.ConnectorSecret.Serialize()
		if err != nil && serialized != before {
			t.Fatalf("failed rotation must keep the secret: %s -> %s", before, serialized)
		}
		return serialized, err
	}

	if secret, err := rotate("ok.example.com", "true"); err != nil || !strings.Contains(secret, `"rotations":1`) {
		t.Fatalf("rotation should store the new secret: %s err=%v", secret, err)
	}
	if _, err := rotate("bad.example.com", "false"); err == nil {
		t.Fatal("rotation should fail when the connector fails")
	}
}

func TestExportImport(t *testing.T) {
	ctx := context.Background()
	src, err := NewDefaultBunClient(log.Default(), "test.keymaster.export")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := src.Close(ctx); err != nil {
			t.Errorf("close source client: %v", err)
		}
	}()

	acc, err := src.CreateAccount(ctx, "root", "a.example.com", 22, "web", "mock", map[string]string{"succeed": "true"})
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	key, err := src.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8 alice", "alice", "rack 1", time.Time{})
	if err != nil {
		t.Fatalf("CreatePublicKey: %v", err)
	}
	giveKey(t, src, acc.Id, key.Id, time.Time{})

	var buf bytes.Buffer
	if err := src.ExportData(ctx, &buf, client.ExportOptions{}); err != nil {
		t.Fatalf("ExportData: %v", err)
	}
	snapshot := buf.String()

	dst, err := NewDefaultBunClient(log.Default(), "test.keymaster.import")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := dst.Close(ctx); err != nil {
			t.Errorf("close destination client: %v", err)
		}
	}()

	check := func(label string) {
		t.Helper()
		accounts, err := dst.ListAccounts(ctx)
		if err != nil || len(accounts) != 1 || accounts[0].Description != "web" {
			t.Fatalf("%s: accounts = %+v err=%v", label, accounts, err)
		}
		keys, err := dst.ListPublicKeys(ctx)
		if err != nil || len(keys) != 1 || keys[0].Description != "rack 1" {
			t.Fatalf("%s: keys = %+v err=%v", label, keys, err)
		}
		if rs := keyRules(t, dst, accounts[0].Id, true); len(rs) != 1 || rs[0].PublicKeyId != keys[0].Id {
			t.Fatalf("%s: rules = %+v", label, rs)
		}
	}

	if err := dst.ImportData(ctx, strings.NewReader(snapshot), false); err != nil {
		t.Fatalf("merge import: %v", err)
	}
	check("merge")
	// importing again must not duplicate anything
	if err := dst.ImportData(ctx, strings.NewReader(snapshot), false); err != nil {
		t.Fatalf("second merge import: %v", err)
	}
	check("second merge")
	if err := dst.ImportData(ctx, strings.NewReader(snapshot), true); err != nil {
		t.Fatalf("full import: %v", err)
	}
	check("full")

	var oldSnapshot map[string]json.RawMessage
	if err := json.Unmarshal([]byte(snapshot), &oldSnapshot); err != nil {
		t.Fatal(err)
	}
	var oldKeys []map[string]json.RawMessage
	if err := json.Unmarshal(oldSnapshot["public_keys"], &oldKeys); err != nil {
		t.Fatal(err)
	}
	delete(oldKeys[0], "Description")
	oldSnapshot["public_keys"], err = json.Marshal(oldKeys)
	if err != nil {
		t.Fatal(err)
	}
	oldData, err := json.Marshal(oldSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.ImportData(ctx, bytes.NewReader(oldData), true); err != nil {
		t.Fatalf("import older snapshot: %v", err)
	}
	keys, err := dst.ListPublicKeys(ctx)
	if err != nil || len(keys) != 1 || keys[0].Description != "" {
		t.Fatalf("older snapshot keys = %+v, err = %v", keys, err)
	}

	if err := dst.ImportData(ctx, strings.NewReader(`{"version":99}`), false); err == nil {
		t.Fatal("unsupported version should be rejected")
	}
	if err := dst.ImportData(ctx, strings.NewReader(`not json`), false); err == nil {
		t.Fatal("invalid input should be rejected")
	}
}

func TestBackupMigrationCompatibility(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.backup_schema")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()
	if _, err := c.CreateAccount(ctx, "root", "example.com", 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	var buf bytes.Buffer
	if err := c.ExportData(ctx, &buf, client.ExportOptions{}); err != nil {
		t.Fatalf("ExportData: %v", err)
	}
	var exported snapshot
	if err := json.Unmarshal(buf.Bytes(), &exported); err != nil {
		t.Fatalf("decode backup: %v", err)
	}
	registered := registeredBackupMigrations()
	if exported.Migration != registered[len(registered)-1] {
		t.Fatalf("exported migration = %q", exported.Migration)
	}

	for _, tc := range []struct {
		name      string
		version   int
		migration string
		messageID string
	}{
		{"legacy format", 1, "", "errors.client.backup_legacy"},
		{"missing metadata", snapshotVersion, "", "errors.client.backup_schema_invalid"},
		{"newer migration", snapshotVersion, "99999999999999", "errors.client.backup_schema_unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(snapshot{Version: tc.version, Migration: tc.migration})
			if err != nil {
				t.Fatal(err)
			}
			err = c.ImportData(ctx, bytes.NewReader(data), true)
			var localized *i18n.LocalizedError
			if !errors.As(err, &localized) || localized.MessageID() != tc.messageID {
				t.Fatalf("ImportData error = %v, want %s", err, tc.messageID)
			}
			accounts, err := c.ListAccounts(ctx)
			if err != nil || len(accounts) != 1 {
				t.Fatalf("accounts after rejected restore = %v, err = %v", accounts, err)
			}
		})
	}

	exported.Migration = registered[0]
	older, err := json.Marshal(exported)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ImportData(ctx, bytes.NewReader(older), false); err != nil {
		t.Fatalf("import older known migration: %v", err)
	}
}

func TestBackupRejectsChangedLiveDatabase(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.backup_live_schema")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()
	if _, err := c.CreateAccount(ctx, "root", "example.com", 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	var valid bytes.Buffer
	if err := c.ExportData(ctx, &valid, client.ExportOptions{}); err != nil {
		t.Fatalf("ExportData: %v", err)
	}
	if _, err := c.bun.NewInsert().Model(&migrate.Migration{Name: "99999999999999", GroupID: 1}).
		ModelTableExpr("bun_migrations").Exec(ctx); err != nil {
		t.Fatalf("record newer migration: %v", err)
	}
	var output bytes.Buffer
	for name, operation := range map[string]func() error{
		"export":  func() error { return c.ExportData(ctx, &output, client.ExportOptions{}) },
		"restore": func() error { return c.ImportData(ctx, bytes.NewReader(valid.Bytes()), true) },
	} {
		t.Run(name, func(t *testing.T) {
			err := operation()
			var localized *i18n.LocalizedError
			if !errors.As(err, &localized) || localized.MessageID() != "errors.client.backup_database_schema" {
				t.Fatalf("error = %v, want database schema incompatibility", err)
			}
		})
	}
	if output.Len() != 0 {
		t.Fatal("export wrote data despite incompatible database schema")
	}
	accounts, err := c.ListAccounts(ctx)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("accounts after rejected restore = %v, err = %v", accounts, err)
	}
}

func TestMaintainDatabase(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.maintain")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	if err := c.MaintainDatabase(ctx); err != nil {
		t.Fatalf("MaintainDatabase: %v", err)
	}
}

// rotateTestConnector wraps the mock connector to fail or interfere at the
// steps of a rotation and records the secrets it deployed with.
type rotateTestConnector struct {
	connector.Connector
	afterRotate func()
	deployErr   error
	deployed    []string
	keyType     string // the type asked for in the last rotation
}

func (c *rotateTestConnector) RotateKey(ctx context.Context, data connector.DeployData, target connector.ConnectionData, keyType string, requester connector.UserRequester, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	c.keyType = keyType
	secret, cache, err := c.Connector.RotateKey(ctx, data, target, keyType, requester, progress)
	if err == nil && c.afterRotate != nil {
		c.afterRotate()
	}
	return secret, cache, err
}

func (c *rotateTestConnector) Deploy(ctx context.Context, data connector.DeployData, target connector.ConnectionData, requester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
	serialized, _ := data.Secret.Serialize()
	c.deployed = append(c.deployed, serialized)
	if c.deployErr != nil {
		return nil, c.deployErr
	}
	return c.Connector.Deploy(ctx, data, target, requester, progress)
}

func TestRotateAccountKey_TwoPhase(t *testing.T) {
	ctx := context.Background()
	base, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}

	messageIds := func(err error) []string {
		var ids []string
		for err != nil {
			var localized *i18n.LocalizedError
			if !errors.As(err, &localized) {
				break
			}
			ids = append(ids, localized.MessageID())
			err = localized.Unwrap()
		}
		return ids
	}

	for _, tc := range []struct {
		name      string
		setup     func(c *Client, fake *rotateTestConnector, id client.AccountId)
		wantErr   string
		wantDirty bool
		wantFinal string
	}{
		{
			name:      "success",
			wantFinal: `"rotations":1`,
		},
		{
			name: "store fails",
			setup: func(c *Client, fake *rotateTestConnector, id client.AccountId) {
				fake.afterRotate = func() {
					if err := c.DeleteAccounts(ctx, id); err != nil {
						t.Errorf("DeleteAccounts: %v", err)
					}
				}
			},
			wantErr:   "errors.client.rotate_store",
			wantFinal: `{"succeed":true}`,
		},
		{
			name: "final deploy fails",
			setup: func(c *Client, fake *rotateTestConnector, id client.AccountId) {
				fake.deployErr = errors.New("unreachable")
			},
			wantErr:   "errors.client.rotate_cleanup_pending",
			wantDirty: true,
			wantFinal: `"rotations":1`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := NewDefaultBunClient(log.Default(), "test.keymaster.rotate2")
			if err != nil {
				t.Fatalf("NewDefaultBunClient: %v", err)
			}
			defer func() {
				if err := c.Close(ctx); err != nil {
					t.Errorf("Close: %v", err)
				}
			}()
			fake := &rotateTestConnector{Connector: base}
			connector.Register("rotate-test", fake)

			acc, err := c.CreateAccount(ctx, "root", "host.example", 22, "", "rotate-test", map[string]string{"succeed": "true"})
			if err != nil {
				t.Fatalf("CreateAccount: %v", err)
			}
			if tc.setup != nil {
				tc.setup(c, fake, acc.Id)
			}

			progress := make(chan client.ProgressAccount, 64)
			err = c.RotateAccountKey(ctx, nil, progress, acc.Id, "some-type")
			close(progress)

			if fake.keyType != "some-type" {
				t.Fatalf("connector was asked for key type %q", fake.keyType)
			}
			if tc.wantErr == "" && err != nil {
				t.Fatalf("RotateAccountKey: %v", err)
			}
			if tc.wantErr != "" && !slices.Contains(messageIds(err), tc.wantErr) {
				t.Fatalf("error = %v, want %s", err, tc.wantErr)
			}
			if len(fake.deployed) == 0 || !strings.Contains(fake.deployed[len(fake.deployed)-1], tc.wantFinal) {
				t.Fatalf("last deploy used %v, want %s", fake.deployed, tc.wantFinal)
			}
			if tc.wantErr == "errors.client.rotate_store" {
				return
			}
			after, err := c.GetAccount(ctx, acc.Id)
			if err != nil {
				t.Fatalf("GetAccount: %v", err)
			}
			dirty, err := c.IsAccountDirty(ctx, after)
			if err != nil {
				t.Fatalf("IsAccountDirty: %v", err)
			}
			if dirty != tc.wantDirty {
				t.Fatalf("dirty = %v, want %v", dirty, tc.wantDirty)
			}
		})
	}
}

func TestImportMerge_MatchesKeysByData(t *testing.T) {
	ctx := context.Background()
	const (
		snapshotKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJvjKHeVkHgJQH4UQ5/xmNW/x9zm+bx0PLNpFG9hC0gB"
		otherKey    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPS9RlIc57V4ma5vTKCe3exokyeoaiIy1KPypPOaxoqe"
	)

	src, err := NewDefaultBunClient(log.Default(), "test.keymaster.merge.src")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := src.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	acc, err := src.CreateAccount(ctx, "root", "a.example.com", 22, "", "mock", map[string]string{"succeed": "true"})
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	key, err := src.CreatePublicKey(ctx, snapshotKey+" alice", "alice", "remote server", time.Time{})
	if err != nil {
		t.Fatalf("CreatePublicKey: %v", err)
	}
	giveKey(t, src, acc.Id, key.Id, time.Time{})
	var buf bytes.Buffer
	if err := src.ExportData(ctx, &buf, client.ExportOptions{}); err != nil {
		t.Fatalf("ExportData: %v", err)
	}

	for _, tc := range []struct {
		name         string
		localKey     string
		localComment string
		wantComment  string
		wantKeys     int
	}{
		// the local alice is a different key: it must not gain access
		{name: "comment taken by other key", localKey: otherKey, localComment: "alice", wantComment: "alice", wantKeys: 2},
		// the same key under another name is reused, not duplicated
		{name: "same key other comment", localKey: snapshotKey, localComment: "alice-laptop", wantComment: "alice-laptop", wantKeys: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dst, err := NewDefaultBunClient(log.Default(), "test.keymaster.merge.dst")
			if err != nil {
				t.Fatalf("NewDefaultBunClient: %v", err)
			}
			defer func() {
				if err := dst.Close(ctx); err != nil {
					t.Errorf("Close: %v", err)
				}
			}()
			if _, err := dst.CreatePublicKey(ctx, tc.localKey+" "+tc.localComment, tc.localComment, "", time.Time{}); err != nil {
				t.Fatalf("CreatePublicKey: %v", err)
			}

			if err := dst.ImportData(ctx, strings.NewReader(buf.String()), false); err != nil {
				t.Fatalf("merge import: %v", err)
			}

			if keys, err := dst.ListPublicKeys(ctx); err != nil || len(keys) != tc.wantKeys {
				t.Fatalf("keys = %+v err=%v, want %d", keys, err, tc.wantKeys)
			}
			accounts, err := dst.ListAccounts(ctx)
			if err != nil || len(accounts) != 1 {
				t.Fatalf("accounts = %+v err=%v", accounts, err)
			}
			linked, err := dst.ListPublicKeysLinkedToAccount(ctx, accounts[0].Id, false)
			if err != nil || len(linked) != 1 {
				t.Fatalf("linked = %+v err=%v", linked, err)
			}
			if linked[0].Comment != tc.wantComment || linked[0].Algorithm+" "+linked[0].Data != snapshotKey {
				t.Fatalf("linked key = %+v, want %s under %q", linked[0], snapshotKey, tc.wantComment)
			}
		})
	}
}

func TestExportAuditTrimmedAndRestored(t *testing.T) {
	ctx := context.Background()
	open := func(name string) *Client {
		c, err := NewDefaultBunClient(log.Default(), name)
		if err != nil {
			t.Fatalf("NewDefaultBunClient: %v", err)
		}
		t.Cleanup(func() { _ = c.Close(ctx) })
		return c
	}
	src := open("test.keymaster.export_audit")
	for _, host := range []string{"a", "b", "c"} {
		if _, err := src.CreateAccount(ctx, "root", host+".example.com", 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
	}
	all, err := src.ListAuditLogs(ctx, 0, 0)
	if err != nil || len(all) < 3 {
		t.Fatalf("audit %v err=%v", all, err)
	}
	export := func(opts client.ExportOptions) (snapshot, []byte) {
		t.Helper()
		var buf bytes.Buffer
		if err := src.ExportData(ctx, &buf, opts); err != nil {
			t.Fatalf("ExportData: %v", err)
		}
		var snap snapshot
		if err := json.Unmarshal(buf.Bytes(), &snap); err != nil {
			t.Fatal(err)
		}
		return snap, buf.Bytes()
	}

	if snap, _ := export(client.ExportOptions{}); snap.Audit || len(snap.AuditLogs) != 0 || snap.Version != 2 {
		t.Fatalf("without audit: version %d, %d entries", snap.Version, len(snap.AuditLogs))
	}
	snap, trimmed := export(client.ExportOptions{Audit: true, AuditMax: 2})
	if snap.Version != snapshotVersion {
		t.Fatalf("with audit: version %d", snap.Version)
	}
	if len(snap.AuditLogs) != 2 || snap.AuditLogs[0].ID != int(all[1].Id) || snap.AuditLogs[1].ID != int(all[0].Id) {
		t.Fatalf("want the newest two, oldest first: %+v", snap.AuditLogs)
	}
	if snap, _ := export(client.ExportOptions{Audit: true, AuditSince: time.Now().Add(time.Hour)}); !snap.Audit || len(snap.AuditLogs) != 0 {
		t.Fatalf("since the future: %d entries, audit %v", len(snap.AuditLogs), snap.Audit)
	}

	dst := open("test.keymaster.import_audit")
	if _, err := dst.CreateAccount(ctx, "root", "own.example.com", 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	// ids returns the audit ids, newest first, without the newest entry,
	// which must be the import's own
	ids := func() []client.AuditLogId {
		logs, err := dst.ListAuditLogs(ctx, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(logs) == 0 || logs[0].Action != "data.import" {
			t.Fatalf("an import is audited: %+v", logs)
		}
		var out []client.AuditLogId
		for _, l := range logs[1:] {
			out = append(out, l.Id)
		}
		return out
	}
	before, err := dst.ListAuditLogs(ctx, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.ImportData(ctx, bytes.NewReader(trimmed), false); err != nil {
		t.Fatalf("merge: %v", err)
	}
	if got := ids(); len(got) != len(before) || got[0] != before[0].Id {
		t.Fatalf("merge must keep the audit log: %v, had %v", got, before)
	}
	if err := dst.ImportData(ctx, bytes.NewReader(trimmed), true); err != nil {
		t.Fatalf("full: %v", err)
	}
	if got := ids(); !slices.Equal(got, []client.AuditLogId{all[0].Id, all[1].Id}) {
		t.Fatalf("full restore should replace the audit log: %v", got)
	}
	_, plain := export(client.ExportOptions{})
	if err := dst.ImportData(ctx, bytes.NewReader(plain), true); err != nil {
		t.Fatalf("full without audit: %v", err)
	}
	if got := ids(); len(got) != 3 {
		t.Fatalf("a snapshot without audit log must keep it: %v", got)
	}

	// version 2 snapshots, written before the audit log was part of it
	var v2 map[string]json.RawMessage
	if err := json.Unmarshal(plain, &v2); err != nil {
		t.Fatal(err)
	}
	v2["version"] = json.RawMessage("2")
	old, _ := json.Marshal(v2)
	if err := dst.ImportData(ctx, bytes.NewReader(old), true); err != nil {
		t.Fatalf("version 2: %v", err)
	}
}

func TestImportChecksSnapshot(t *testing.T) {
	ctx := context.Background()
	open := func(name string) *Client {
		c, err := NewDefaultBunClient(log.Default(), name)
		if err != nil {
			t.Fatalf("NewDefaultBunClient: %v", err)
		}
		t.Cleanup(func() { _ = c.Close(ctx) })
		return c
	}
	src := open("test.keymaster.import_check_src")
	key, err := src.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJI8TO82AhJlhSiPbvNt5NqWK94ukqZ44aUmH+ejagRI k", "k", "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	acc, err := src.CreateAccount(ctx, "root", "a.example.com", 22, "", "mock", map[string]string{"succeed": "true"})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := src.ExportData(ctx, &buf, client.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	tamper := func(edit func(map[string]any)) []byte {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		edit(m)
		out, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	rule := func(fields map[string]any) func(map[string]any) {
		return func(m map[string]any) {
			r := map[string]any{"ID": 1, "PublicKeyId": map[string]any{"Int64": int(key.Id), "Valid": true}, "PublicKeyTag": "",
				"AccountId": map[string]any{"Valid": false}, "AccountTag": "", "ExpiresAt": map[string]any{"Valid": false}}
			maps.Copy(r, fields)
			m["rules"] = []any{r}
		}
	}
	dst := open("test.keymaster.import_check_dst")
	for name, tc := range map[string]struct {
		edit func(map[string]any)
		full bool
	}{
		"invalid key tag": {func(m map[string]any) {
			m["public_key_tags"] = []any{map[string]any{"PublicKeyId": int(key.Id), "Tag": "two words"}}
		}, false},
		"control character in description": {func(m map[string]any) {
			m["tags"] = []any{map[string]any{"Name": "x", "Color": "", "Description": "\x1b]52;c;x\x07"}}
		}, false},
		"invalid color": {func(m map[string]any) {
			m["tags"] = []any{map[string]any{"Name": "x", "Color": "chartreuse", "Description": ""}}
		}, false},
		"account id and tag": {rule(map[string]any{"AccountId": map[string]any{"Int64": 1, "Valid": true}, "AccountTag": "web"}), false},
		"dangling key":       {rule(map[string]any{"PublicKeyId": map[string]any{"Int64": 99, "Valid": true}}), true},
		"dangling key tag": {func(m map[string]any) {
			m["public_key_tags"] = []any{map[string]any{"PublicKeyId": 99, "Tag": "admins"}}
		}, true},
		"dangling account tag": {func(m map[string]any) {
			m["account_tags"] = []any{map[string]any{"AccountId": 99, "Tag": "web"}}
		}, true},
		"legacy link without key": {func(m map[string]any) {
			m["links"] = []any{map[string]any{"AccountId": int(acc.Id), "PublicKeyId": 0}}
		}, false},
	} {
		if err := dst.ImportData(ctx, bytes.NewReader(tamper(tc.edit)), tc.full); err == nil {
			t.Errorf("%s: import succeeded", name)
		}
	}

	if err := dst.ImportData(ctx, bytes.NewReader(tamper(rule(map[string]any{"AccountTag": "Web"}))), true); err != nil {
		t.Fatalf("a valid rule: %v", err)
	}
	if rules, err := dst.ListRules(ctx, true); err != nil || len(rules) != 1 || rules[0].AccountTag != "web" {
		t.Fatalf("rules %+v err=%v, want the tag normalized", rules, err)
	}

	expires := time.Date(2030, 1, 2, 3, 4, 0, 0, time.UTC)
	legacy := tamper(func(m map[string]any) {
		rule(map[string]any{"AccountTag": "web"})(m)
		m["links"] = []any{map[string]any{"AccountId": int(acc.Id), "PublicKeyId": int(key.Id),
			"ExpiresAt": map[string]any{"Time": expires, "Valid": true}}}
	})
	if err := dst.ImportData(ctx, bytes.NewReader(legacy), true); err != nil {
		t.Fatalf("a backup with links: %v", err)
	}
	rules, err := dst.ListRules(ctx, true)
	if err != nil || len(rules) != 2 || rules[1].Id != 2 || rules[1].PublicKeyId != key.Id || rules[1].AccountId != acc.Id || !rules[1].ExpiresAt.Equal(expires) {
		t.Fatalf("rules %+v err=%v, want the link as rule 2 with its expiry", rules, err)
	}

	upper := tamper(func(m map[string]any) {
		m["public_key_tags"] = []any{
			map[string]any{"PublicKeyId": int(key.Id), "Tag": "Mine"},
			map[string]any{"PublicKeyId": int(key.Id), "Tag": "mine"},
		}
	})
	if err := dst.ImportData(ctx, bytes.NewReader(upper), true); err != nil {
		t.Fatalf("tags differing in case: %v", err)
	}
	got, err := dst.GetPublicKey(ctx, key.Id)
	if err != nil || !slices.Equal(got.Tags, []string{"mine"}) {
		t.Fatalf("tags %v err=%v, want [mine]", got.Tags, err)
	}
}
