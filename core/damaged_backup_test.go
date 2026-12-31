// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/client/clienttest"
	_ "github.com/toeirei/keymaster/v2/connector/ssh"
	"github.com/toeirei/keymaster/v2/core"
)

// oddValues take the place of what a backup has.
var oddValues = []any{nil, true, false, 0, 1, 2, -1, 65536, 1 << 40, 1.5, "", " ", "0", "ops", "OPS", "mock", "ssh", "none", "{}", "[", "\x00", "a\u2028b", strings.Repeat("x", 300), strings.Repeat("ü", 70_000),
	"0000-01-01T00:00:00Z", "2026-01-02T03:04:05.123456789+14:00", "9999-12-31T23:59:59Z", "not a time", []any{}, map[string]any{},
	map[string]any{"Int64": 1, "Valid": true}, map[string]any{"Time": "0001-01-01T00:00:00Z", "Valid": true}, map[string]any{"String": "", "Valid": true}}

// damaged is a copy of the JSON backup with one to three things changed.
func damaged(r *rand.Rand, backup []byte) (out []byte, changes []string) {
	var doc any
	if err := json.Unmarshal(backup, &doc); err != nil {
		panic(err)
	}
	for range 1 + r.IntN(3) {
		var places []func() string
		var walk func(path string, v any, set func(any))
		walk = func(path string, v any, set func(any)) {
			places = append(places, func() string {
				odd := oddValues[r.IntN(len(oddValues))]
				set(odd)
				return fmt.Sprintf("%s = %.60v", path, odd)
			})
			switch v := v.(type) {
			case map[string]any:
				for _, key := range slices.Sorted(maps.Keys(v)) {
					walk(path+"."+key, v[key], func(with any) { v[key] = with })
					places = append(places, func() string { delete(v, key); return path + "." + key + " gone" })
				}
			case []any:
				for i := range v {
					walk(fmt.Sprintf("%s[%d]", path, i), v[i], func(with any) { v[i] = with })
				}
				if len(v) > 0 {
					places = append(places, func() string { set(append(slices.Clone(v), v[r.IntN(len(v))])); return path + " with one twice" })
				}
			}
		}
		walk("", doc, func(any) {})
		changes = append(changes, places[r.IntN(len(places))]())
	}
	out, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return out, changes
}

// A damaged backup is either refused and changes nothing, or restored so that
// everything can be read and backed up the same again.
func TestDamagedBackups(t *testing.T) {
	t.Parallel()
	for _, engine := range clienttest.Engines() {
		for seed := range min(games(t, engine), 1000) {
			t.Run(fmt.Sprintf("%s/%d", engine, seed), func(t *testing.T) {
				t.Parallel()
				c, r := openOn(t, engine), rand.New(rand.NewPCG(uint64(seed), 1))
				ctx := t.Context()
				fillForBackup(t, c)
				whole := exported(t, c, true)
				for range 60 {
					if err := c.ImportData(ctx, bytes.NewReader(whole)); err != nil {
						t.Fatal(err)
					}
					before := withoutTime(exported(t, c, false))
					raw, changes := damaged(r, whole)
					if err := c.ImportData(ctx, bytes.NewReader(raw)); err != nil {
						if after := withoutTime(exported(t, c, false)); after != before {
							t.Fatalf("%q: refused (%v), but the data changed", changes, err)
						}
						continue
					}
					if err := readAll(ctx, c); err != nil {
						t.Errorf("%q: restored, but not readable: %v", changes, err)
						continue
					}
					own := exported(t, c, true)
					if err := c.ImportData(ctx, bytes.NewReader(own)); err != nil {
						t.Errorf("%q: its own backup is refused: %v", changes, err)
						continue
					}
					if first, second := withoutTime(own), withoutTime(exported(t, c, true)); !strings.HasPrefix(second, first[:strings.LastIndex(first, `"audit"`)]) {
						t.Errorf("%q: restored differently:\n%.3000s\n%.3000s", changes, first, second)
					}
				}
			})
		}
	}
}

func fillForBackup(t *testing.T, c *core.Core) {
	t.Helper()
	ctx := t.Context()
	web := mockAccount(t, c, "root", "web", "prod")
	mockAccount(t, c, "root", "db")
	alice, err := c.CreatePublicKey(ctx, aliceLine, "alice", "her laptop", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreatePublicKey(ctx, bobLine, "bob", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetPublicKeyTags(ctx, alice.Id, []string{"ops"}); err != nil {
		t.Fatal(err)
	}
	for _, rule := range []api.Rule{{PublicKeyTag: "ops", AccountTag: "prod"}, {PublicKeyId: alice.Id, AccountId: web.Id, ExpiresAt: time.Now().Add(time.Hour)}, {AccountId: web.Id}} {
		if _, err := c.CreateRule(ctx, rule); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.EditTag(ctx, "ops", api.Tag{Name: "ops", Color: "red", Description: "the admins"}); err != nil {
		t.Fatal(err)
	}
}

func exported(t *testing.T, c *core.Core, audit bool) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := c.ExportData(t.Context(), &out, api.ExportOptions{Audit: audit}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// withoutTime is a backup from the first thing after its time on.
func withoutTime(backup []byte) string {
	_, rest, _ := strings.Cut(string(backup), `"migration"`)
	return rest
}

// readAll reads what the frontends show.
func readAll(ctx context.Context, c *core.Core) error {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return fmt.Errorf("accounts: %w", err)
	}
	for _, a := range accounts {
		if _, err := c.ListAccountAccess(ctx, a.Id); err != nil {
			return fmt.Errorf("access: %w", err)
		}
	}
	for what, list := range map[string]func() error{
		"keys":   func() error { _, err := c.ListPublicKeys(ctx); return err },
		"rules":  func() error { _, err := c.ListRules(ctx, true); return err },
		"tags":   func() error { _, err := c.ListTags(ctx); return err },
		"health": func() error { _, err := c.ListAccountHealth(ctx); return err },
		"dirty":  func() error { _, err := c.ListAccountsDirty(ctx); return err },
		"audit":  func() error { _, err := c.ListAuditLogs(ctx, 0, 100); return err },
	} {
		if err := list(); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
	}
	return nil
}
