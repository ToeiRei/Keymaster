// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"testing"

	"github.com/toeirei/keymaster/core"
	"github.com/toeirei/keymaster/core/model"
)

func TestFindAccountByIdentifier_ID_UserAtHost_Label_And_NotFound(t *testing.T) {
	accounts := []model.Account{
		{ID: 10, Username: "alice", Hostname: "example.com", Label: "web-1"},
		{ID: 20, Username: "bob", Hostname: "host.local", Label: "db-1"},
	}

	// By ID
	a, err := core.FindAccountByIdentifier("10", accounts)
	if err != nil || a == nil || a.ID != 10 {
		t.Fatalf("expected to find account ID 10, got %v err=%v", a, err)
	}

	// By user@host (case-insensitive)
	a, err = core.FindAccountByIdentifier("Bob@Host.Local", accounts)
	if err != nil || a == nil || a.ID != 20 {
		t.Fatalf("expected to find bob by user@host, got %v err=%v", a, err)
	}

	// By label (case-insensitive)
	a, err = core.FindAccountByIdentifier("WEB-1", accounts)
	if err != nil || a == nil || a.ID != 10 {
		t.Fatalf("expected to find web-1 by label, got %v err=%v", a, err)
	}

	// Not found
	a, err = core.FindAccountByIdentifier("not-there", accounts)
	if err == nil || a != nil {
		t.Fatalf("expected not found error, got %v err=%v", a, err)
	}
}
