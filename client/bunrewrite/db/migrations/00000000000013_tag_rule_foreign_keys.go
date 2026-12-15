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
	count := func(query string, args ...any) (int, error) {
		var n int
		err := tx.NewRaw(query, args...).Scan(ctx, &n)
		return n, err
	}
	for _, index := range ruleForeignKeyIndexes {
		n, err := count("SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'rules' AND index_name = ?", index[0])
		if err != nil {
			return err
		}
		if n == 0 {
			if _, err := tx.NewCreateIndex().Table("rules").Index(index[0]).Column(index[1]).Exec(ctx); err != nil {
				return err
			}
		}
	}
	for _, fk := range tagRuleForeignKeys {
		n, err := count("SELECT COUNT(*) FROM information_schema.table_constraints WHERE constraint_schema = DATABASE() AND table_name = ? AND constraint_name = ? AND constraint_type = 'FOREIGN KEY'", fk.table, fk.name)
		if err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		var parentType, columnType, nullable string
		if err := tx.NewRaw("SELECT column_type FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = 'id'", fk.parent).Scan(ctx, &parentType); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT column_type, is_nullable FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?", fk.table, fk.column).Scan(&columnType, &nullable); err != nil {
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
	references := func(column, parent string) string {
		if !foreignKeys {
			return ""
		}
		return fmt.Sprintf(`, FOREIGN KEY ("%s") REFERENCES "%s" ("id") ON DELETE CASCADE`, column, parent)
	}
	tables := []struct{ name, create, columns string }{
		{"public_key_tags",
			`("public_key_id" INTEGER NOT NULL, "tag" varchar(64) NOT NULL, PRIMARY KEY ("public_key_id", "tag")` + references("public_key_id", "public_keys") + `)`,
			`"public_key_id", "tag"`},
		{"account_tags",
			`("account_id" INTEGER NOT NULL, "tag" varchar(64) NOT NULL, PRIMARY KEY ("account_id", "tag")` + references("account_id", "accounts") + `)`,
			`"account_id", "tag"`},
		{"rules",
			`("id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT, "public_key_id" INTEGER, "public_key_tag" varchar(64) NOT NULL DEFAULT '', "account_id" INTEGER, "account_tag" varchar(64) NOT NULL DEFAULT '', "expires_at" TIMESTAMP` +
				references("public_key_id", "public_keys") + references("account_id", "accounts") + `)`,
			`"id", "public_key_id", "public_key_tag", "account_id", "account_tag", "expires_at"`},
	}
	statements := []string{`CREATE TEMP TABLE keymaster_rule_sequence AS SELECT seq FROM sqlite_sequence WHERE name = 'rules'`}
	for _, t := range tables {
		statements = append(statements,
			`CREATE TABLE "`+t.name+`_new" `+t.create,
			`INSERT INTO "`+t.name+`_new" (`+t.columns+`) SELECT `+t.columns+` FROM "`+t.name+`"`,
			`DROP TABLE "`+t.name+`"`,
			`ALTER TABLE "`+t.name+`_new" RENAME TO "`+t.name+`"`,
		)
	}
	statements = append(statements,
		`INSERT INTO sqlite_sequence (name, seq) SELECT 'rules', seq FROM keymaster_rule_sequence WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'rules')`,
		`UPDATE sqlite_sequence SET seq = MAX(seq, COALESCE((SELECT seq FROM keymaster_rule_sequence), 0)) WHERE name = 'rules'`,
		`DROP TABLE keymaster_rule_sequence`,
		`CREATE INDEX "idx_public_key_tags_tag" ON "public_key_tags" ("tag")`,
		`CREATE INDEX "idx_account_tags_tag" ON "account_tags" ("tag")`,
	)
	if foreignKeys {
		for _, index := range ruleForeignKeyIndexes {
			statements = append(statements, `CREATE INDEX "`+index[0]+`" ON "rules" ("`+index[1]+`")`)
		}
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
