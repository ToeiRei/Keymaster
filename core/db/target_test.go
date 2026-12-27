// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestATargetKeepsItsSecrets(t *testing.T) {
	for _, tc := range []struct{ dbType, dsn, place string }{
		{"postgres", "postgres://km:s3cret%2F@db:5433/keys?sslmode=disable", "db:5433/keys"},
		{"postgres", "host=db user=km password=s3cret/ dbname=keys", "db:5432/keys"},
		{"mysql", "km:s3cret/@tcp(db:3307)/keys?parseTime=true", "db:3307/keys"},
	} {
		target, err := ParseTarget(tc.dbType, tc.dsn)
		if err != nil || target.Place != tc.place {
			t.Errorf("%s: %q, %v", tc.dsn, target.Place, err)
		}
		if text := target.Safe(fmt.Errorf("cannot use %s with s3cret/ or s3cret%%2F", tc.dsn)).Error(); strings.Contains(text, "s3cret") {
			t.Errorf("%s: %s", tc.dsn, text)
		}
	}
	for _, tc := range [][2]string{
		{"postgres", "postgres://km:s3cret%zz@db/keys"}, {"postgres", "postgres://km:s3cret@db:port/keys"},
		{"mysql", "km:s3cret@db/keys"}, {"mysql", "km:s3cret@tcp(db)/"}, {"sqlite", ""}, {"oracle", "s3cret"},
	} {
		if _, err := ParseTarget(tc[0], tc[1]); err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: %v", tc[1], err)
		}
	}
	if err := (Target{}).Safe(fmt.Errorf("x: %w", ErrLocked)); !errors.Is(err, ErrLocked) {
		t.Errorf("a known error became %v", err)
	}
}

func TestTheFileOfAnSQLiteDSN(t *testing.T) {
	for dsn, want := range map[string]string{
		"km.db": "km.db", "km.db?_txlock=immediate": "km.db", "file:a%20b.db?mode=rwc": "a b.db", "file:///var/km.db": "/var/km.db",
		"file:///C:/km.db": "C:/km.db", ":memory:": "", "file:x?mode=memory": "",
	} {
		if got, ok := sqliteFile(dsn); !ok || got != want {
			t.Errorf("%s: %q, %t", dsn, got, ok)
		}
	}
}

func TestCheckingADatabaseChangesNothing(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	unused := func(file string) (bool, error) {
		t.Helper()
		target, err := ParseTarget("sqlite", file)
		if err != nil {
			t.Fatal(err)
		}
		return target.Unused(ctx)
	}
	missing := filepath.Join(dir, "new.db")
	if ok, err := unused(missing); !ok || err != nil {
		t.Errorf("a new file: %t, %v", ok, err)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file was made: %v", err)
	}
	for _, file := range []string{filepath.Join(dir, "no", "km.db"), ":memory:"} {
		if ok, err := unused(file); ok || err == nil {
			t.Errorf("%s is taken", file)
		}
	}

	used := filepath.Join(dir, "km.db")
	bunDB, _, closeDB, err := Open(ctx, "sqlite", used)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	if err := bunDB.NewSelect().Table("sqlite_master").Column("name").Where("type = 'table'").Where("name NOT LIKE 'sqlite_%'").Scan(ctx, &all); err != nil {
		t.Fatal(err)
	}
	// a new table has to be copied, too
	known := append(slices.Clone(ownTables), schemaTables...)
	slices.Sort(all)
	slices.Sort(known)
	if !slices.Equal(all, known) {
		t.Errorf("tables %v, known %v", all, known)
	}
	copied := make([]string, len(tables))
	for i, table := range tables {
		copied[i] = table.name
	}
	if !slices.Equal(copied, ownTables) {
		t.Errorf("copied %v", copied)
	}
	if ok, err := unused(used); !ok || err != nil {
		t.Errorf("an empty one: %t, %v", ok, err)
	}
	if _, err := bunDB.NewInsert().Model(&TagModel{Name: "prod"}).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if err := closeDB(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ok, err := unused(used); ok || err != nil {
		t.Errorf("one in use: %t, %v", ok, err)
	}
	if err := os.WriteFile(missing, []byte(strings.Repeat("no database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := unused(missing); ok || err == nil {
		t.Errorf("another file: %t, %v", ok, err)
	}
}
