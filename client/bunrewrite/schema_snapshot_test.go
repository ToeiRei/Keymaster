// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db/legacymigrate"
	"github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/uptrace/bun"
)

var updateSchema = flag.Bool("update-schema", false, "rewrite testdata/schema from the databases")

// TestSchema_Snapshot pins the schema the migrations produce, columns with
// types and defaults, indexes and foreign keys, on each engine, fresh and
// upgraded from the legacy schema. A migration changes it on purpose: run
// with -update-schema and review the diff.
func TestSchema_Snapshot(t *testing.T) {
	t.Parallel()
	drivers := map[clienttest.Engine]string{clienttest.SQLite: "sqlite", clienttest.Postgres: "pgx", clienttest.MySQL: "mysql"}
	for _, engine := range clienttest.Engines() {
		for _, legacy := range []bool{false, true} {
			name := string(engine) + "-fresh"
			if legacy {
				name = string(engine) + "-legacy"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				ctx := context.Background()
				dsn := clienttest.Database(t, engine)
				if legacy {
					legacyDSN := dsn
					if engine == clienttest.MySQL {
						// the legacy files hold several statements each
						legacyDSN += "&multiStatements=true"
					}
					conn, err := sql.Open(drivers[engine], legacyDSN)
					if err != nil {
						t.Fatal(err)
					}
					if err := legacymigrate.RunMigrations(conn, string(engine)); err != nil {
						t.Fatalf("legacy migrations: %v", err)
					}
					if err := conn.Close(); err != nil {
						t.Fatal(err)
					}
				}
				bunDB, _, closeDB, err := db.Open(ctx, string(engine), dsn)
				if err != nil {
					t.Fatalf("open: %v", err)
				}
				t.Cleanup(func() { _ = closeDB(ctx) })

				got := describeSchema(ctx, t, bunDB, engine)
				path := filepath.Join("testdata", "schema", name+".txt")
				if *updateSchema {
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("%v (run with -update-schema to create it)", err)
				}
				if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
					t.Errorf("schema differs from %s; if intended, run with -update-schema and review the diff\ngot:\n%s", path, got)
				}
			})
		}
	}
}

// describeSchema lists every table with its columns, indexes and foreign
// keys, as the engine reports them, in a stable order.
func describeSchema(ctx context.Context, t *testing.T, bunDB *bun.DB, engine clienttest.Engine) string {
	t.Helper()
	scan := func(q interface {
		Scan(context.Context, ...any) error
	}, dest ...any) {
		t.Helper()
		if err := q.Scan(ctx, dest...); err != nil {
			t.Fatalf("describe schema: %v", err)
		}
	}
	var b strings.Builder
	var tables []string
	switch engine {
	case clienttest.SQLite:
		scan(bunDB.NewSelect().Table("sqlite_master").Column("name").
			Where("type = 'table'").Where("name NOT LIKE 'sqlite_%'").Order("name"), &tables)
	case clienttest.Postgres:
		scan(bunDB.NewSelect().TableExpr("information_schema.tables").Column("table_name").
			Where("table_schema = current_schema()").Where("table_type = 'BASE TABLE'").Order("table_name"), &tables)
	case clienttest.MySQL:
		scan(bunDB.NewSelect().TableExpr("information_schema.tables").ColumnExpr("table_name AS name").
			Where("table_schema = DATABASE()").Where("table_type = 'BASE TABLE'").OrderExpr("table_name"), &tables)
	}
	for _, table := range tables {
		fmt.Fprintf(&b, "table %s\n", table)
		var lines []string
		switch engine {
		case clienttest.SQLite:
			scan(bunDB.NewSelect().TableExpr("pragma_table_info(?)", table).
				ColumnExpr("'column ' || name || ' ' || upper(type) || CASE WHEN \"notnull\" = 1 THEN ' not null' ELSE '' END || CASE WHEN pk > 0 THEN ' pk' ELSE '' END || COALESCE(' default ' || dflt_value, '')").
				OrderExpr("cid"), &lines)
			var indexes []string
			scan(bunDB.NewSelect().TableExpr("pragma_index_list(?)", table).Column("name").Order("name"), &indexes)
			for _, index := range indexes {
				var unique []bool
				scan(bunDB.NewSelect().TableExpr("pragma_index_list(?)", table).Column("unique").Where("name = ?", index), &unique)
				var columns []string
				scan(bunDB.NewSelect().TableExpr("pragma_index_info(?)", index).Column("name").OrderExpr("seqno"), &columns)
				// autoindexes are named by position; they back UNIQUE constraints
				name := index
				if strings.HasPrefix(name, "sqlite_autoindex_") {
					name = "(constraint)"
				}
				lines = append(lines, fmt.Sprintf("index %s unique=%t (%s)", name, unique[0], strings.Join(columns, ", ")))
			}
			var fks []string
			scan(bunDB.NewSelect().TableExpr("pragma_foreign_key_list(?)", table).
				ColumnExpr("'fk (' || \"from\" || ') -> ' || \"table\" || '(' || \"to\" || ') on delete ' || on_delete").
				OrderExpr("\"from\""), &fks)
			lines = append(lines, fks...)
		case clienttest.Postgres:
			// format_type keeps lengths such as varchar(64), which information_schema drops
			scan(bunDB.NewSelect().TableExpr("pg_attribute AS a").
				Join("LEFT JOIN pg_attrdef AS d ON d.adrelid = a.attrelid AND d.adnum = a.attnum").
				ColumnExpr("'column ' || a.attname || ' ' || format_type(a.atttypid, a.atttypmod) || CASE WHEN a.attnotnull THEN ' not null' ELSE '' END || CASE WHEN a.attidentity <> '' THEN ' identity ' || a.attidentity::text ELSE '' END || COALESCE(' default ' || pg_get_expr(d.adbin, d.adrelid), '')").
				Where("a.attrelid = ?::regclass", table).Where("a.attnum > 0").Where("NOT a.attisdropped").OrderExpr("a.attnum"), &lines)
			var indexes []string
			scan(bunDB.NewSelect().TableExpr("pg_indexes").ColumnExpr("'index ' || indexdef").
				Where("schemaname = current_schema()").Where("tablename = ?", table).OrderExpr("indexname"), &indexes)
			var constraints []string
			scan(bunDB.NewSelect().TableExpr("pg_constraint").ColumnExpr("'constraint ' || conname || ' ' || pg_get_constraintdef(oid)").
				Where("conrelid = ?::regclass", table).OrderExpr("conname"), &constraints)
			lines = append(append(lines, indexes...), constraints...)
		case clienttest.MySQL:
			scan(bunDB.NewSelect().TableExpr("information_schema.columns").
				ColumnExpr("CONCAT('column ', column_name, ' ', column_type, IF(is_nullable = 'NO', ' not null', ''), IF(column_key = 'PRI', ' pk', ''), IFNULL(CONCAT(' default ', column_default), ''), IF(extra = '', '', CONCAT(' ', extra)))").
				Where("table_schema = DATABASE()").Where("table_name = ?", table).OrderExpr("ordinal_position"), &lines)
			var indexes []string
			scan(bunDB.NewSelect().TableExpr("information_schema.statistics").
				ColumnExpr("CONCAT('index ', index_name, ' unique=', IF(non_unique = 0, 'true', 'false'), ' (', GROUP_CONCAT(column_name ORDER BY seq_in_index SEPARATOR ', '), ')')").
				Where("table_schema = DATABASE()").Where("table_name = ?", table).
				GroupExpr("index_name, non_unique").OrderExpr("index_name"), &indexes)
			var fks []string
			scan(bunDB.NewSelect().TableExpr("information_schema.key_column_usage AS k").
				Join("JOIN information_schema.referential_constraints AS r ON r.constraint_schema = k.constraint_schema AND r.constraint_name = k.constraint_name").
				ColumnExpr("CONCAT('fk ', k.constraint_name, ' (', k.column_name, ') -> ', k.referenced_table_name, '(', k.referenced_column_name, ') on delete ', r.delete_rule)").
				Where("k.table_schema = DATABASE()").Where("k.table_name = ?", table).Where("k.referenced_table_name IS NOT NULL").
				OrderExpr("k.constraint_name"), &fks)
			lines = append(append(lines, indexes...), fks...)
		}
		for _, line := range lines {
			fmt.Fprintf(&b, "  %s\n", line)
		}
	}
	return b.String()
}
