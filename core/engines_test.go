// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests what every database engine has to do alike, where engines
// are known to differ.

package core_test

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
	"github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/config"
	_ "github.com/toeirei/keymaster/v2/connector/mock"
	"github.com/toeirei/keymaster/v2/core"
)

const (
	aliceLine = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	bobLine   = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJDpgkUA0aPPBfXTbXqcsnXqiFrXAsTDTvBWvBlvHFB3"
)

func openOn(t *testing.T, engine clienttest.Engine) *core.Core {
	t.Helper()
	c, err := core.Open(config.Config{Database: config.ConfigDatabase{Type: string(engine), Dsn: clienttest.Database(t, engine)}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func onEveryEngine(t *testing.T, test func(t *testing.T, c *core.Core)) {
	t.Parallel()
	for _, engine := range clienttest.Engines() {
		t.Run(string(engine), func(t *testing.T) { t.Parallel(); test(t, openOn(t, engine)) })
	}
}

func mockAccount(t *testing.T, c *core.Core, user, host string, tags ...string) api.Account {
	t.Helper()
	a, err := c.AddAccount(t.Context(), api.AccountData{Username: user, Host: host, Port: 22, Connector: "mock", Secret: map[string]string{"succeed": "true"}, Tags: tags})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSwitchingAnAccountToWhatItIsWorks(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		a := mockAccount(t, c, "root", "web")
		if got, err := c.SetAccountActive(t.Context(), a.Id, true); err != nil || !got.IsActive {
			t.Errorf("activating an active account: %v", err)
		}
		if err := c.SetAccountsActive(t.Context(), true, a.Id); err != nil {
			t.Errorf("activating active accounts: %v", err)
		}
	})
}

func TestNamesDifferByCase(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		mockAccount(t, c, "admin", "web")
		if _, err := c.CreateAccount(t.Context(), "Admin", "web", 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
			t.Errorf("Unix users differ by case: %v", err)
		}
		if _, err := c.CreateAccount(t.Context(), "ädmin", "web", 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
			t.Errorf("an umlaut makes another user: %v", err)
		}
	})
}

func TestTagsAreSortedAlike(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		a := mockAccount(t, c, "root", "web", "web-1", "web1", "web:1", "web.1", "web_1", "web/1", "a", "1")
		if !slices.IsSorted(a.Tags) {
			t.Errorf("tags are %q", a.Tags)
		}
	})
}

func TestNamingARecordTwiceIsNamingItOnce(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		ctx := t.Context()
		a := mockAccount(t, c, "root", "web")
		k, err := c.CreatePublicKey(ctx, aliceLine, "alice", "", time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if as, err := c.GetAccounts(ctx, a.Id, a.Id); err != nil || len(as) != 1 {
			t.Errorf("accounts: %d, %v", len(as), err)
		}
		if ks, err := c.GetPublicKeys(ctx, k.Id, k.Id); err != nil || len(ks) != 1 {
			t.Errorf("keys: %d, %v", len(ks), err)
		}
		if err := c.DeletePublicKeys(ctx, k.Id, k.Id); err != nil {
			t.Errorf("deleting keys: %v", err)
		}
		if err := c.DeleteAccounts(ctx, a.Id, a.Id); err != nil {
			t.Errorf("deleting accounts: %v", err)
		}
	})
}

func TestNamingNothingDoesNothing(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		ctx := t.Context()
		mockAccount(t, c, "root", "web")
		before, err := c.ListAuditLogs(ctx, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, e1 := c.GetAccounts(ctx)
		_, e2 := c.GetPublicKeys(ctx)
		for what, err := range map[string]error{"GetAccounts": e1, "GetPublicKeys": e2, "DeleteAccounts": c.DeleteAccounts(ctx), "DeletePublicKeys": c.DeletePublicKeys(ctx), "DeleteRules": c.DeleteRules(ctx), "DeleteTags": c.DeleteTags(ctx), "SetAccountsActive": c.SetAccountsActive(ctx, false), "ChangeRules": c.ChangeRules(ctx, nil, nil)} {
			if err != nil {
				t.Errorf("%s: %v", what, err)
			}
		}
		if after, err := c.ListAuditLogs(ctx, 0, 0); err != nil || len(after) != len(before) {
			t.Errorf("%d audit entries for nothing: %v", len(after)-len(before), after[0])
		}
	})
}

func TestWhatIsMissingIsNamed(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		ctx := t.Context()
		secret := map[string]string{"succeed": "true"}
		_, update := c.UpdateAccount(ctx, 99, "root", "web", 22, "", "mock", secret)
		_, edit := c.EditAccount(ctx, 99, api.AccountData{Username: "root", Host: "web", Port: 22, Connector: "mock", Secret: secret})
		_, active := c.SetAccountActive(ctx, 99, true)
		_, key := c.UpdatePublicKey(ctx, 99, "x", "", time.Time{})
		_, rule := c.UpdateRule(ctx, 99, time.Time{})
		for what, err := range map[string]error{"UpdateAccount": update, "EditAccount": edit, "SetAccountActive": active, "UpdatePublicKey": key, "UpdateRule": rule, "DeleteAccounts": c.DeleteAccounts(ctx, 99), "DeletePublicKeys": c.DeletePublicKeys(ctx, 99), "DeleteRules": c.DeleteRules(ctx, 99)} {
			if err == nil || strings.Contains(err.Error(), "sql:") {
				t.Errorf("%s: %v", what, err)
			}
		}
	})
}

// What one engine takes has to fit into the others, or a move or a restore
// there fails.
func TestWhatIsStoredFitsEveryEngine(t *testing.T) {
	long := strings.Repeat("x", 300)
	stored := map[string]func(ctx context.Context, c *core.Core) error{
		"a long comment": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreatePublicKey(ctx, aliceLine, long, "", time.Time{})
			return err
		},
		"a long description": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreatePublicKey(ctx, aliceLine, "a", strings.Repeat("x", 10_000), time.Time{})
			return err
		},
		"a NUL in a description": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreatePublicKey(ctx, aliceLine, "a", "a\x00b", time.Time{})
			return err
		},
		"a description that is no UTF-8": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreatePublicKey(ctx, aliceLine, "a", "a\xffb", time.Time{})
			return err
		},
		"an emoji": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreatePublicKey(ctx, aliceLine, "🔑", "🔑", time.Time{})
			return err
		},
		"a long host": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreateAccount(ctx, "root", long, 22, "", "mock", map[string]string{"succeed": "true"})
			return err
		},
		"an expiry in the year 9999": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreatePublicKey(ctx, aliceLine, "a", "", time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC))
			return err
		},
		"an expiry in the year 12000": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreatePublicKey(ctx, aliceLine, "a", "", time.Date(12000, 1, 1, 0, 0, 0, 0, time.UTC))
			return err
		},
		"an expiry in the year 1": func(ctx context.Context, c *core.Core) error {
			_, err := c.CreatePublicKey(ctx, aliceLine, "a", "", time.Date(1, 1, 1, 0, 0, 1, 0, time.UTC))
			return err
		},
	}
	t.Parallel()
	for name, store := range stored {
		for _, engine := range clienttest.Engines() {
			t.Run(name+"/"+string(engine), func(t *testing.T) {
				t.Parallel()
				ctx := t.Context()
				from := openOn(t, clienttest.SQLite)
				if err := store(ctx, from); err != nil {
					return // refused at once is fine
				}
				if err := from.CopyDatabase(ctx, string(engine), clienttest.Database(t, engine)); err != nil {
					t.Errorf("SQLite takes it, but a move fails: %v", err)
				}
				var backup bytes.Buffer
				if err := from.ExportData(ctx, &backup, api.ExportOptions{Audit: true}); err != nil {
					t.Fatalf("no backup: %v", err)
				}
				to := openOn(t, engine)
				if err := to.ImportData(ctx, &backup); err != nil {
					t.Errorf("SQLite takes it, but a restore fails: %v", err)
					return
				}
				had, e1 := from.ListPublicKeys(ctx)
				has, e2 := to.ListPublicKeys(ctx)
				if err := errors.Join(e1, e2); err != nil {
					t.Fatal(err)
				}
				for i := range had {
					had[i].ExpiresAt, has[i].ExpiresAt = had[i].ExpiresAt.UTC(), has[i].ExpiresAt.UTC()
				}
				if a, b := fmt.Sprintf("%.200q", had), fmt.Sprintf("%.200q", has); a != b {
					t.Errorf("had %s, has %s", a, b)
				}
			})
		}
	}
}

// A large installation has to be able to restore its own backup.
func TestALargeBackupIsRestored(t *testing.T) {
	const n = 3000
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		ctx := t.Context()
		err := c.WithTransaction(ctx, func(ctx context.Context, c api.Service) error {
			for i := range n {
				if _, err := c.CreateAccount(ctx, "root", fmt.Sprintf("host%d.example.com", i), 22, strings.Repeat("d", 2000), "mock", map[string]string{"succeed": "true"}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		var backup bytes.Buffer
		if err := c.ExportData(ctx, &backup, api.ExportOptions{Audit: true}); err != nil {
			t.Fatal(err)
		}
		if err := c.ImportData(ctx, &backup); err != nil {
			t.Fatalf("restoring its own backup of %d accounts: %.300v", n, err)
		}
		as, err := c.ListAccounts(ctx)
		if err != nil || len(as) != n {
			t.Fatalf("%d accounts, %v", len(as), err)
		}
		ids := make([]api.AccountId, n)
		for i, a := range as {
			ids[i] = a.Id
		}
		if err := c.DeleteAccounts(ctx, ids...); err != nil {
			t.Fatalf("deleting them: %.300v", err)
		}
	})
}

// A restore that fails leaves the database able to number new records.
func TestAfterAFailedRestoreNewRecordsWork(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		ctx := t.Context()
		var backup bytes.Buffer
		mockAccount(t, c, "root", "first")
		if err := c.ExportData(ctx, &backup, api.ExportOptions{Audit: true}); err != nil {
			t.Fatal(err)
		}
		mockAccount(t, c, "root", "second")
		last := mockAccount(t, c, "root", "third")
		broken := errors.New("broken")
		if err := c.WithTransaction(ctx, func(ctx context.Context, c api.Service) error {
			return errors.Join(c.ImportData(ctx, &backup), broken)
		}); !errors.Is(err, broken) {
			t.Fatal(err)
		}
		if a := mockAccount(t, c, "root", "fourth"); a.Id <= last.Id {
			t.Errorf("the next account is %d", a.Id)
		}
	})
}

func TestAnAddressIsNeeded(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		secret := map[string]string{"succeed": "true"}
		a := mockAccount(t, c, "root", "web")
		for _, bad := range [][2]string{{"", "web"}, {"root", ""}, {"root", " "}, {"root", "[]"}, {"root", strings.Repeat("ü", 256)}, {strings.Repeat("x", 256), "web"}} {
			if _, err := c.CreateAccount(t.Context(), bad[0], bad[1], 22, "", "mock", secret); err == nil {
				t.Errorf("created %.20q at %.20q", bad[0], bad[1])
			}
			if _, err := c.UpdateAccount(t.Context(), a.Id, bad[0], bad[1], 22, "", "mock", secret); err == nil {
				t.Errorf("changed to %.20q at %.20q", bad[0], bad[1])
			}
		}
	})
}

func TestAHostHasOneAccountPerUserHoweverItIsWritten(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		secret := map[string]string{"succeed": "true"}
		if a := mockAccount(t, c, "root", " [2001:db8::1] "); a.Host != "2001:db8::1" {
			t.Errorf("the host is %q", a.Host)
		}
		web := mockAccount(t, c, "root", "web")
		for _, host := range []string{"2001:db8::1", "[2001:db8::1]", " 2001:db8::1", "[2001:db8::2]:22"} {
			if _, err := c.CreateAccount(t.Context(), "root", host, 22, "", "mock", secret); err == nil {
				t.Errorf("created another account on %q", host)
			}
			if _, err := c.UpdateAccount(t.Context(), web.Id, "root", host, 22, "", "mock", secret); err == nil {
				t.Errorf("moved an account to %q", host)
			}
			if _, err := c.InspectHost(t.Context(), nil, nil, "mock", host, 22, "root", nil); err == nil {
				t.Errorf("onboarded %q again", host)
			}
		}
	})
}

// Keymaster connected to its own machine for a host in brackets, so what it
// saw there says nothing about the host.
func TestABackupWithHostsInBracketsIsRestoredWithoutThem(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		ctx := t.Context()
		web, alone := mockAccount(t, c, "root", "web"), mockAccount(t, c, "root", "alone")
		real, twin := mockAccount(t, c, "root", "2001:db8::2"), mockAccount(t, c, "root", "twin")
		progress := make(chan api.ProgressAccounts)
		go func() {
			for range progress {
			}
		}()
		err := c.DeployAccounts(ctx, nil, progress, web.Id, alone.Id, real.Id, twin.Id)
		close(progress)
		if err != nil {
			t.Fatal(err)
		}
		var backup bytes.Buffer
		if err := c.ExportData(ctx, &backup, api.ExportOptions{}); err != nil {
			t.Fatal(err)
		}
		edited := strings.NewReplacer(`"alone"`, `"[2001:db8::1]"`, `"twin"`, `"[2001:db8::2]"`).Replace(backup.String())
		if err := c.ImportData(ctx, strings.NewReader(edited)); err != nil {
			t.Fatal(err)
		}

		for _, want := range []struct {
			id            api.AccountId
			host          string
			active, dirty bool
		}{{web.Id, "web", true, false}, {alone.Id, "2001:db8::1", true, true}, {real.Id, "2001:db8::2", true, false}, {twin.Id, "[2001:db8::2]", false, true}} {
			a, err := c.GetAccount(ctx, want.id)
			if err != nil {
				t.Fatal(err)
			}
			dirty, err := c.IsAccountDirty(ctx, want.id)
			if err != nil {
				t.Fatal(err)
			}
			if a.Host != want.host || a.IsActive != want.active || dirty != want.dirty {
				t.Errorf("%q: active %v, outdated %v; want %+v", a.Host, a.IsActive, dirty, want)
			}
		}
	})
}

// An account whose connector this program lacks would keep all of them from
// being listed.
func TestABackupWithAnUnknownConnectorIsRefused(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		ctx := t.Context()
		mockAccount(t, c, "root", "web")
		var backup bytes.Buffer
		if err := c.ExportData(ctx, &backup, api.ExportOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := c.ImportData(ctx, strings.NewReader(strings.ReplaceAll(backup.String(), `"mock"`, `"floppy"`))); err == nil {
			t.Error("the backup was taken")
		}
		if as, err := c.ListAccounts(ctx); err != nil || len(as) != 1 {
			t.Errorf("%d accounts, %v", len(as), err)
		}
	})
}

func TestEveryPortWorks(t *testing.T) {
	onEveryEngine(t, func(t *testing.T, c *core.Core) {
		for port, works := range map[int]bool{-1: false, 0: false, 1: true, 65535: true, 65536: false} {
			if _, err := c.CreateAccount(t.Context(), "root", "web", port, "", "mock", map[string]string{"succeed": "true"}); (err == nil) != works {
				t.Errorf("port %d: %v", port, err)
			}
		}
	})
}
