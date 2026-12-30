// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// Target is a database as its type and DSN name it.
type Target struct {
	Type, DSN string
	// Place is where it is, without credentials.
	Place string
	// file is the path of an SQLite database, "" for one in memory.
	file    string
	secrets []string
}

// ParseTarget reads a DSN. Its errors do not quote it.
func ParseTarget(dbType, dsn string) (Target, error) {
	t := Target{Type: dbType, DSN: dsn}
	invalid := i18n.NewError("errors.client.database_dsn_invalid", dbType)
	switch dbType {
	case "sqlite":
		file, ok := sqliteFile(dsn)
		if !ok {
			return t, invalid
		}
		if t.file, t.Place = file, file; file == "" {
			t.Place = ":memory:"
		} else if abs, err := filepath.Abs(file); err == nil {
			t.Place = abs
		}
	case "postgres":
		c, err := pgx.ParseConfig(dsn)
		if err != nil {
			return t, invalid
		}
		t.Place = fmt.Sprintf("%s:%d/%s", c.Host, c.Port, c.Database)
		t.secrets = []string{dsn, c.Password, url.QueryEscape(c.Password), url.PathEscape(c.Password)}
	case "mysql":
		c, err := mysql.ParseDSN(dsn)
		if err != nil || c.DBName == "" {
			return t, invalid
		}
		t.Place = c.Addr + "/" + c.DBName
		t.secrets = []string{dsn, c.Passwd, url.QueryEscape(c.Passwd)}
	default:
		return t, fmt.Errorf("unknown db type: %s", dbType)
	}
	return t, nil
}

// sqliteFile is the path in an SQLite DSN, "" for a database in memory.
func sqliteFile(dsn string) (file string, ok bool) {
	file, query, _ := strings.Cut(dsn, "?")
	if q, err := url.ParseQuery(query); err != nil {
		return "", false
	} else if q.Get("mode") == "memory" || strings.Contains(file, ":memory:") {
		return "", true
	}
	if rest, isURI := strings.CutPrefix(file, "file:"); isURI {
		if after, found := strings.CutPrefix(rest, "//"); found {
			// the host is empty or localhost
			_, path, _ := strings.Cut(after, "/")
			rest = "/" + path
		}
		path, err := url.PathUnescape(rest)
		if err != nil {
			return "", false
		}
		if len(path) > 2 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		file = path
	}
	return file, strings.TrimSpace(file) != ""
}

// Safe is err without what the DSN keeps secret.
func (t Target) Safe(err error) error {
	for _, known := range []error{ErrLocked, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return known
		}
	}
	if err == nil {
		return nil
	}
	if _, ok := err.(i18n.Localized); ok && errors.Unwrap(err) == nil {
		return err
	}
	text := err.Error()
	for _, secret := range t.secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "[REDACTED]")
		}
	}
	return errors.New(text)
}

// ownTables are the tables that hold data, and those that only say how.
var (
	ownTables    = []string{"public_keys", "accounts", "public_key_tags", "account_tags", "rules", "tags", "audit_log", "audit_changes", "devices", "server_settings"}
	schemaTables = []string{"bun_migrations", "bun_migration_locks", lockTable}
)

// Unused tells whether nothing is in the database, or only an empty one of
// Keymaster. It connects, but changes nothing: neither the lock nor the
// schema, and it makes no file.
func (t Target) Unused(ctx context.Context) (unused bool, err error) {
	defer func() { err = t.Safe(err) }()
	driver, d, err := resolveDriver(t.Type)
	if err != nil {
		return false, err
	}
	if t.Type == "sqlite" {
		if t.file == "" {
			return false, i18n.NewError("errors.client.database_in_memory")
		}
		if _, err := os.Stat(t.file); errors.Is(err, fs.ErrNotExist) {
			dir, err := os.Stat(filepath.Dir(t.file))
			if err != nil || !dir.IsDir() {
				return false, i18n.NewError("errors.client.database_no_folder", filepath.Dir(t.Place))
			}
			return true, nil
		} else if err != nil {
			return false, err
		}
	}
	conn, err := sql.Open(driver, t.DSN)
	if err != nil {
		return false, err
	}
	bunDB := bun.NewDB(conn, d)
	defer func() { err = errors.Join(err, bunDB.Close()) }()

	q := bunDB.NewSelect().TableExpr("information_schema.tables").ColumnExpr("table_name AS name")
	switch d.Name() {
	case dialect.SQLite:
		q = bunDB.NewSelect().Table("sqlite_master").Column("name").Where("type = 'table'").Where("name NOT LIKE 'sqlite_%'")
	case dialect.PG:
		q = q.Where("table_schema = current_schema()")
	default:
		q = q.Where("table_schema = DATABASE()")
	}
	var tables []string
	if err := q.Scan(ctx, &tables); err != nil {
		return false, err
	}
	for _, table := range tables {
		if slices.Contains(schemaTables, table) {
			continue
		}
		if !slices.Contains(ownTables, table) {
			return false, nil
		}
		if used, err := bunDB.NewSelect().Table(table).ColumnExpr("1").Exists(ctx); used || err != nil {
			return false, err
		}
	}
	return true, nil
}

// Size is how many bytes the database takes.
func Size(ctx context.Context, idb bun.IDB) (size int64, err error) {
	q := idb.NewSelect()
	switch idb.Dialect().Name() {
	case dialect.SQLite:
		q = q.TableExpr("pragma_page_count(), pragma_page_size()").ColumnExpr("page_count * page_size")
	case dialect.PG:
		q = q.ColumnExpr("pg_database_size(current_database())")
	default:
		q = q.TableExpr("information_schema.tables").ColumnExpr("CAST(COALESCE(SUM(data_length + index_length), 0) AS SIGNED)").Where("table_schema = DATABASE()")
	}
	return size, q.Scan(ctx, &size)
}

// RowsPerStatement is how many rows [CopyAll] reads and writes at once.
const RowsPerStatement = 500

// table copies the rows of a table and counts those that can be read.
type table struct {
	name  string
	copy  func(ctx context.Context, from, to bun.IDB) error
	count func(ctx context.Context, idb bun.IDB) (int, error)
}

// tableOf is the table of M. id is for tables that may
// be large; they are read in parts.
func tableOf[M any](name string, id func(M) int) table {
	each := func(ctx context.Context, idb bun.IDB, do func([]M) error) error {
		for last := 0; ; {
			var rows []M
			q := idb.NewSelect().Model(&rows)
			if id != nil {
				q = q.Where("id > ?", last).Order("id").Limit(RowsPerStatement)
			}
			if err := q.Scan(ctx); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			more := id != nil && len(rows) == RowsPerStatement
			if more {
				// before do: an insert on MySQL writes ids into rows
				last = id(rows[len(rows)-1])
			}
			for part := range slices.Chunk(rows, RowsPerStatement) {
				if err := do(part); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
			if !more {
				return nil
			}
		}
	}
	return table{name,
		func(ctx context.Context, from, to bun.IDB) error {
			return each(ctx, from, func(rows []M) error {
				_, err := to.NewInsert().Model(&rows).Exec(ctx)
				return err
			})
		},
		func(ctx context.Context, idb bun.IDB) (n int, err error) {
			err = each(ctx, idb, func(rows []M) error { n += len(rows); return nil })
			return n, err
		}}
}

// tables has every one of ownTables, those others refer to first.
var tables = []table{
	tableOf("public_keys", func(m PublicKeyModel) int { return m.ID }),
	tableOf("accounts", func(m AccountModel) int { return m.ID }),
	tableOf[PublicKeyTagModel]("public_key_tags", nil),
	tableOf[AccountTagModel]("account_tags", nil),
	tableOf("rules", func(m RuleModel) int { return m.ID }),
	tableOf[TagModel]("tags", nil),
	tableOf("audit_log", func(m AuditLogModel) int { return m.ID }),
	tableOf("audit_changes", func(m AuditChangeModel) int { return m.ID }),
	tableOf("devices", func(m DeviceModel) int { return m.ID }),
	tableOf[ServerSettingModel]("server_settings", nil),
}

// CopyAll copies every row of from into to with its id, both in transactions,
// and reads them back. It fails if to has any already. stop ends it early.
func CopyAll(ctx, stop context.Context, from, to bun.IDB) error {
	for _, t := range tables {
		if n, err := t.count(ctx, to); err != nil {
			return err
		} else if n > 0 {
			return i18n.NewError("errors.client.database_not_empty")
		}
	}
	for _, t := range tables {
		if err := stop.Err(); err != nil {
			return err
		}
		if err := t.copy(ctx, from, to); err != nil {
			return err
		}
	}
	for _, t := range tables {
		if err := stop.Err(); err != nil {
			return err
		}
		had, err := t.count(ctx, from)
		if err != nil {
			return err
		}
		if has, err := t.count(ctx, to); err != nil {
			return err
		} else if has != had {
			return fmt.Errorf("%s: %d of %d rows arrived", t.name, has, had)
		}
	}
	return ContinueIds(ctx, to, "public_keys", "accounts", "rules", "audit_log", "audit_changes", "devices")
}

// ContinueIds makes Postgres number new rows after those of tables: explicit
// ids do not advance its sequences. It never sets one back, as a transaction
// that fails would not undo that.
func ContinueIds(ctx context.Context, idb bun.IDB, tables ...string) error {
	if idb.Dialect().Name() != dialect.PG {
		return nil
	}
	for _, table := range tables {
		if _, err := idb.NewSelect().Table(table).
			ColumnExpr("setval(pg_get_serial_sequence(?, 'id'), MAX(id))", table).
			Having("MAX(id) > COALESCE(pg_sequence_last_value(pg_get_serial_sequence(?, 'id')::regclass), 0)", table).
			Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}
