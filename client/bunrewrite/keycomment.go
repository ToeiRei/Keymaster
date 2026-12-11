// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"fmt"
	"strings"

	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/uptrace/bun"
)

// uniqueComment returns wanted, or fallback if wanted is blank, made unique
// against the stored public keys and taken by appending " (2)", " (3)", ...
// The result is added to taken, so a batch of keys stays unique among itself.
func uniqueComment(ctx context.Context, idb bun.IDB, wanted, fallback string, taken map[string]bool) (string, error) {
	base := strings.TrimSpace(wanted)
	if base == "" {
		base = fallback
	}
	candidate := base
	for n := 2; ; n++ {
		if !taken[candidate] {
			exists, err := idb.NewSelect().Model((*db.PublicKeyModel)(nil)).Where("comment = ?", candidate).Exists(ctx)
			if err != nil {
				return "", err
			}
			if !exists {
				taken[candidate] = true
				return candidate, nil
			}
		}
		candidate = fmt.Sprintf("%s (%d)", base, n)
	}
}
