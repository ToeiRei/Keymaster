// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// tagRuleForeignKey is a reference from a tag or rule table to the key or
// account it belongs to.
type tagRuleForeignKey struct {
	name, table, column, parent string
}

var tagRuleForeignKeys = []tagRuleForeignKey{
	{"fk_public_key_tags_public_key", "public_key_tags", "public_key_id", "public_keys"},
	{"fk_account_tags_account", "account_tags", "account_id", "accounts"},
	{"fk_rules_public_key", "rules", "public_key_id", "public_keys"},
	{"fk_rules_account", "rules", "account_id", "accounts"},
}

// The rule columns lead no primary key, so their cascades get an index.
var ruleForeignKeyIndexes = [][2]string{
	{"idx_rules_public_key_id", "public_key_id"},
	{"idx_rules_account_id", "account_id"},
}

func init() {
	Migrations.MustRegister(tagRuleForeignKeysUp, tagRuleForeignKeysDown)
}

// tagRuleForeignKeysUp deletes the tags and rules of keys and accounts that
// no longer exist, and ties them to their key or account with ON DELETE
// CASCADE. Migration 10 left the references to the client, which nothing
// held to it outside of it.
func tagRuleForeignKeysUp(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// writes first (see tagsAndRulesUp)
		for _, fk := range tagRuleForeignKeys {
			if _, err := tx.NewDelete().TableExpr(fk.table).
				Where("? IS NOT NULL", bun.Ident(fk.column)).
				Where("? NOT IN (?)", bun.Ident(fk.column), tx.NewSelect().Table(fk.parent).Column("id")).
				Exec(ctx); err != nil {
				return err
			}
		}
		switch tx.Dialect().Name() {
		case dialect.SQLite:
			for _, index := range ruleForeignKeyIndexes {
				if _, err := tx.NewCreateIndex().Table("rules").Index(index[0]).Column(index[1]).Exec(ctx); err != nil {
					return err
				}
			}
			return rebuildSQLiteTagsAndRules(ctx, tx, true)
		case dialect.PG:
			for _, index := range ruleForeignKeyIndexes {
				if _, err := tx.NewCreateIndex().Table("rules").Index(index[0]).Column(index[1]).Exec(ctx); err != nil {
					return err
				}
			}
			for _, fk := range tagRuleForeignKeys {
				if err := addForeignKey(ctx, tx, fk); err != nil {
					return err
				}
			}
			return nil
		case dialect.MySQL:
			return addMySQLForeignKeys(ctx, tx)
		default:
			return fmt.Errorf("unsupported database dialect: %s", tx.Dialect().Name())
		}
	})
}

func addForeignKey(ctx context.Context, tx bun.Tx, fk tagRuleForeignKey) error {
	_, err := tx.ExecContext(ctx, "ALTER TABLE ? ADD CONSTRAINT ? FOREIGN KEY (?) REFERENCES ? (id) ON DELETE CASCADE",
		bun.Ident(fk.table), bun.Ident(fk.name), bun.Ident(fk.column), bun.Ident(fk.parent))
	return err
}

// addMySQLForeignKeys adds the indexes and foreign keys MySQL lacks. Its DDL
// commits at once, so a failed run leaves some behind for the next. A
// database adopted from the legacy schema has INT ids, migration 10 made
// BIGINT columns, and MySQL ties only columns of one type: each column gets
// the type of the id it names first, which its values fit, as they name ids.
func addMySQLForeignKeys(ctx context.Context, tx bun.Tx) error {
	for _, index := range ruleForeignKeyIndexes {
		exists, err := tx.NewSelect().TableExpr("information_schema.statistics").ColumnExpr("1").
			Where("table_schema = DATABASE()").Where("table_name = ?", "rules").Where("index_name = ?", index[0]).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			if _, err := tx.NewCreateIndex().Table("rules").Index(index[0]).Column(index[1]).Exec(ctx); err != nil {
				return err
			}
		}
	}
	for _, fk := range tagRuleForeignKeys {
		exists, err := tx.NewSelect().TableExpr("information_schema.table_constraints").ColumnExpr("1").
			Where("constraint_schema = DATABASE()").Where("table_name = ?", fk.table).
			Where("constraint_name = ?", fk.name).Where("constraint_type = ?", "FOREIGN KEY").
			Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		var parentType, columnType, nullable string
		if err := tx.NewSelect().TableExpr("information_schema.columns").Column("column_type").
			Where("table_schema = DATABASE()").Where("table_name = ?", fk.parent).Where("column_name = ?", "id").
			Scan(ctx, &parentType); err != nil {
			return err
		}
		if err := tx.NewSelect().TableExpr("information_schema.columns").Column("column_type", "is_nullable").
			Where("table_schema = DATABASE()").Where("table_name = ?", fk.table).Where("column_name = ?", fk.column).
			Scan(ctx, &columnType, &nullable); err != nil {
			return err
		}
		if columnType != parentType {
			null := "NOT NULL"
			if nullable == "YES" {
				null = "NULL"
			}
			if _, err := tx.ExecContext(ctx, "ALTER TABLE ? MODIFY ? ? ?", bun.Ident(fk.table), bun.Ident(fk.column), bun.Safe(parentType), bun.Safe(null)); err != nil {
				return err
			}
		}
		if err := addForeignKey(ctx, tx, fk); err != nil {
			return err
		}
	}
	return nil
}

// tagRuleForeignKeysDown drops the foreign keys and their indexes. The
// deleted tags and rules named nothing and stay deleted.
func tagRuleForeignKeysDown(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		switch tx.Dialect().Name() {
		case dialect.SQLite:
			if err := rebuildSQLiteTagsAndRules(ctx, tx, false); err != nil {
				return err
			}
		case dialect.PG, dialect.MySQL:
			drop := "ALTER TABLE ? DROP CONSTRAINT ?"
			if tx.Dialect().Name() == dialect.MySQL {
				drop = "ALTER TABLE ? DROP FOREIGN KEY ?"
			}
			for _, fk := range tagRuleForeignKeys {
				if _, err := tx.ExecContext(ctx, drop, bun.Ident(fk.table), bun.Ident(fk.name)); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unsupported database dialect: %s", tx.Dialect().Name())
		}
		for _, index := range ruleForeignKeyIndexes {
			var err error
			if tx.Dialect().Name() == dialect.MySQL {
				_, err = tx.ExecContext(ctx, "DROP INDEX ? ON rules", bun.Ident(index[0]))
			} else {
				_, err = tx.NewDropIndex().Index(index[0]).IfExists().Exec(ctx)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// rebuildSQLiteTagsAndRules recreates the tag and rule tables with the
// foreign keys, or without them, as SQLite cannot add or drop a constraint.
// Only these child tables are rebuilt, so no cascade fires; the sequence of
// rules is kept, so deleted rule ids are not handed out again.
func rebuildSQLiteTagsAndRules(ctx context.Context, tx bun.Tx, foreignKeys bool) error {
	var seq []int64
	if err := tx.NewSelect().Table("sqlite_sequence").Column("seq").Where("name = ?", "rules").Scan(ctx, &seq); err != nil {
		return err
	}
	tables := []struct {
		name  string
		model any
	}{
		{"public_key_tags", (*tagsPublicKeyTag)(nil)},
		{"account_tags", (*tagsAccountTag)(nil)},
		{"rules", (*tagsRule)(nil)},
	}
	for _, t := range tables {
		create := tx.NewCreateTable().Model(t.model).ModelTableExpr("?", bun.Ident(t.name+"_new"))
		for _, fk := range tagRuleForeignKeys {
			if foreignKeys && fk.table == t.name {
				create = create.ForeignKey("(?) REFERENCES ? (?) ON DELETE CASCADE", bun.Ident(fk.column), bun.Ident(fk.parent), bun.Ident("id"))
			}
		}
		if _, err := create.Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO ? ?", bun.Ident(t.name+"_new"), tx.NewSelect().Model(t.model)); err != nil {
			return err
		}
		if _, err := tx.NewDropTable().Table(t.name).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "ALTER TABLE ? RENAME TO ?", bun.Ident(t.name+"_new"), bun.Ident(t.name)); err != nil {
			return err
		}
	}
	if len(seq) > 0 {
		res, err := tx.NewUpdate().Table("sqlite_sequence").Set("seq = MAX(seq, ?)", seq[0]).Where("name = ?", "rules").Exec(ctx)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			row := map[string]any{"name": "rules", "seq": seq[0]}
			if _, err := tx.NewInsert().Model(&row).TableExpr("sqlite_sequence").Exec(ctx); err != nil {
				return err
			}
		}
	}
	indexes := [][2]string{{"public_key_tags", "idx_public_key_tags_tag"}, {"account_tags", "idx_account_tags_tag"}}
	for _, index := range indexes {
		if _, err := tx.NewCreateIndex().Table(index[0]).Index(index[1]).Column("tag").Exec(ctx); err != nil {
			return err
		}
	}
	if foreignKeys {
		for _, index := range ruleForeignKeyIndexes {
			if _, err := tx.NewCreateIndex().Table("rules").Index(index[0]).Column(index[1]).Exec(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}
