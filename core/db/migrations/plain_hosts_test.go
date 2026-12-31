// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"slices"
	"testing"
)

func TestPlainHosts(t *testing.T) {
	db := openMemBunDB(t)
	migrateBefore(t, db, "00000000000017")
	exec(t, db, `INSERT INTO accounts (id, username, host, port, connector_cache, is_dirty) VALUES
		(1, 'root', 'web', 22, 'seen', false),
		(2, 'root', '[2001:db8::2]', 22, 'seen', false),
		(3, 'root', '2001:db8::3', 22, 'seen', false),
		(4, 'root', '[2001:db8::3]', 22, 'seen', false),
		(5, 'root', '[2001:db8::3]', 2222, 'seen', false),
		(6, 'root', '[]', 22, 'seen', false),
		(7, 'root', '[2001:db8::7]:22', 22, 'seen', false)`)

	for range 2 { // running it again changes nothing
		if err := plainHostsUp(context.Background(), db); err != nil {
			t.Fatal(err)
		}
		var got []string
		if err := db.NewSelect().Table("accounts").
			ColumnExpr("host || ' ' || port || ' ' || is_active || ' ' || is_dirty || ' ' || connector_cache").
			Order("id").Scan(context.Background(), &got); err != nil {
			t.Fatal(err)
		}
		if want := []string{
			"web 22 1 0 seen",
			"2001:db8::2 22 1 1 ",
			"2001:db8::3 22 1 0 seen",
			"[2001:db8::3] 22 0 1 ",
			"2001:db8::3 2222 1 1 ",
			"[] 22 1 1 ",
			"[2001:db8::7]:22 22 1 1 ",
		}; !slices.Equal(got, want) {
			t.Errorf("accounts are\n%q, want\n%q", got, want)
		}
	}
}
