// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"errors"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

func TestCheckLinkChanges(t *testing.T) {
	ok := []LinkChange{{LinkCreate, 1, 1, time.Time{}}, {LinkUpdate, 1, 2, time.Time{}}, {LinkDelete, 2, 1, time.Time{}}}
	if err := CheckLinkChanges(ok); err != nil {
		t.Fatalf("distinct pairs: %v", err)
	}

	err := CheckLinkChanges(append(ok, LinkChange{LinkDelete, 1, 2, time.Time{}}))
	var le *i18n.LocalizedError
	if !errors.As(err, &le) || le.MessageID() != "errors.client.link_change_duplicate" {
		t.Fatalf("pair twice: %v", err)
	}

	defer func() {
		if recover() == nil {
			t.Fatal("unknown kind did not panic")
		}
	}()
	_ = CheckLinkChanges([]LinkChange{{0, 1, 1, time.Time{}}})
}
