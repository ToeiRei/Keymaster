// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
)

// everything is what a move has to keep, as far as it can be seen.
type everything struct {
	Keys       []api.PublicKey
	Accounts   []api.Account
	Rules      []api.Rule
	Tags       []api.Tag
	Devices    []api.Device
	Audit      []string
	Identity   string
	Rollback   api.Rollback
	Maintained time.Time
}

func readEverything(t *testing.T, c *core.Core, device api.DeviceId, since time.Time) everything {
	t.Helper()
	ctx := t.Context()
	var e everything
	var errs [9]error
	e.Keys, errs[0] = c.ListPublicKeys(ctx)
	e.Accounts, errs[1] = c.ListAccounts(ctx)
	e.Rules, errs[2] = c.ListRules(ctx, true)
	e.Tags, errs[3] = c.ListTags(ctx)
	e.Devices, errs[4] = c.ListDevices(ctx)
	var logs []api.AuditLog
	logs, errs[5] = c.ListAuditLogs(ctx, 0, 0)
	for _, l := range logs {
		if l.Action != "server.move" {
			e.Audit = append(e.Audit, l.Action+" "+l.Metadata.Hostuser)
			// MySQL rounds to seconds
			if age := time.Since(l.Timestamp); age < -time.Second || age > time.Hour {
				t.Errorf("%s was at %s", l.Action, l.Timestamp)
			}
		}
	}
	e.Identity, errs[6] = c.ServerFingerprint(ctx)
	e.Rollback, errs[7] = c.PreviewRollback(ctx, device, since)
	info, err := c.DatabaseInfo(ctx)
	e.Maintained, errs[8] = info.Maintained, err
	if err := errors.Join(errs[:]...); err != nil {
		t.Fatal(err)
	}
	if info.Place == "" || info.Size == 0 || info.Migration == "" || strings.Contains(info.Place, "keymaster:") {
		t.Errorf("database info %+v", info)
	}
	return e
}

func TestMovingToAnotherDatabaseKeepsEverything(t *testing.T) {
	t.Parallel()
	for _, engine := range clienttest.Engines() {
		t.Run(string(engine), func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			open := func(dbType clienttest.Engine, dsn string) *core.Core {
				t.Helper()
				c, err := core.Open(config.Config{Database: config.ConfigDatabase{Type: string(dbType), Dsn: dsn}}, "test")
				if err != nil {
					t.Fatal(err)
				}
				return c
			}
			ok := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			start := time.Now().Add(-time.Hour)
			c := open(clienttest.SQLite, clienttest.Database(t, clienttest.SQLite))
			d, err := c.AddDevice(ctx, "phone", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPbp1SmgHwLXPyzMPoTVcMGSMVpTBRkZZvPgZcXVCH1f")
			ok(err)
			phone := api.WithActor(ctx, api.Actor{User: "phone", Device: d.Id})
			key, err := c.CreatePublicKey(phone, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl", "alice", "Laptop", time.Now().Add(24*time.Hour))
			ok(err)
			ok(c.UpdateTag(phone, "prod", "red", "Production"))
			// more than one statement holds
			ok(c.WithTransaction(phone, func(ctx context.Context, c api.Service) error {
				for range 520 {
					if err := errors.Join(c.UpdateTag(ctx, "prod", "blue", "Production"), c.UpdateTag(ctx, "prod", "red", "Production")); err != nil {
						return err
					}
				}
				return nil
			}))
			ok(c.SetServerPassword(ctx, "correct horse"))
			ok(c.MaintainDatabase(ctx))
			want := readEverything(t, c, d.Id, start)

			// there and back again
			there, back := clienttest.Database(t, engine), clienttest.Database(t, clienttest.SQLite)
			ok(c.CopyDatabase(ctx, string(engine), there))
			if err := c.CopyDatabase(ctx, string(engine), there); err == nil {
				t.Error("a database in use was taken")
			}
			ok(c.Close(context.Background()))
			c = open(engine, there)
			compare(t, "there", readEverything(t, c, d.Id, start), want)
			// new rows get new ids
			second, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJDpgkUA0aPPBfXTbXqcsnXqiFrXAsTDTvBWvBlvHFB3", "bob", "", time.Time{})
			ok(err)
			if second.Id <= key.Id {
				t.Errorf("the next key is %d", second.Id)
			}
			ok(c.DeletePublicKeys(ctx, second.Id))
			ok(c.CopyDatabase(ctx, "sqlite", back))
			ok(c.Close(context.Background()))
			c = open(clienttest.SQLite, back)
			got := readEverything(t, c, d.Id, start)
			got.Audit = got.Audit[2:]
			compare(t, "back", got, want)
			ok(c.CheckAdminPassword(ctx, "correct horse", false))
			if _, err := c.RollbackDevice(ctx, d.Id, start, got.Rollback.Digest); err != nil {
				t.Errorf("rollback after the move: %v", err)
			}
			if keys, err := c.ListPublicKeys(ctx); err != nil || len(keys) != 0 {
				t.Errorf("after the rollback: %v, %v", keys, err)
			}
			ok(c.Close(context.Background()))
		})
	}
}

// compare names what differs.
func compare(t *testing.T, when string, got, want everything) {
	t.Helper()
	for _, e := range []everything{got, want} {
		for i := range e.Keys {
			e.Keys[i].ExpiresAt = e.Keys[i].ExpiresAt.UTC()
		}
	}
	g, w := reflect.ValueOf(got), reflect.ValueOf(want)
	for i := range g.NumField() {
		if a, b := g.Field(i).Interface(), w.Field(i).Interface(); !reflect.DeepEqual(a, b) {
			t.Errorf("%s, %s differ:\n%.500s\nwant\n%.500s", when, g.Type().Field(i).Name, fmt.Sprintf("%+v", a), fmt.Sprintf("%+v", b))
		}
	}
}
