// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/client"
)

func fakeOperation(failing map[client.AccountId]error, opErr error) accountsOperation {
	return func(ctx context.Context, _ client.UserRequester, progress chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		m := map[client.AccountId]*client.ProgressAccountWithError{}
		for _, id := range ids {
			m[id] = &client.ProgressAccountWithError{Err: failing[id]}
		}
		progress <- client.ProgressAccounts{Accounts: m}
		return opErr
	}
}

func TestRunAccountsOperation(t *testing.T) {
	accounts := func() []client.Account {
		return []client.Account{
			{Id: 2, Username: "root", Host: "b.example"},
			{Id: 1, Username: "root", Host: "a.example"},
		}
	}
	t.Run("all ok", func(t *testing.T) {
		var out bytes.Buffer
		err := runAccountsOperation(context.Background(), strings.NewReader(""), &out, fakeOperation(nil, nil), accounts(), "deployed", "deploy failed")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(out.String(), "deployed") != 2 {
			t.Fatalf("unexpected output: %q", out.String())
		}
	})
	t.Run("partial failure", func(t *testing.T) {
		var out bytes.Buffer
		err := runAccountsOperation(context.Background(), strings.NewReader(""), &out,
			fakeOperation(map[client.AccountId]error{2: errors.New("boom")}, nil), accounts(), "in sync", "drift detected")
		if err == nil || !strings.Contains(err.Error(), "1 of 2") {
			t.Fatalf("expected failure count error, got %v", err)
		}
		if !strings.Contains(out.String(), "drift detected: boom") || !strings.Contains(out.String(), "in sync") {
			t.Fatalf("unexpected output: %q", out.String())
		}
	})
	t.Run("operation error", func(t *testing.T) {
		var out bytes.Buffer
		err := runAccountsOperation(context.Background(), strings.NewReader(""), &out, fakeOperation(nil, errors.New("fatal")), accounts(), "ok", "fail")
		if err == nil || err.Error() != "fatal" {
			t.Fatalf("expected fatal, got %v", err)
		}
	})
	t.Run("none", func(t *testing.T) {
		var out bytes.Buffer
		if err := runAccountsOperation(context.Background(), strings.NewReader(""), &out, fakeOperation(nil, nil), nil, "ok", "fail"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "No accounts") {
			t.Fatalf("unexpected output: %q", out.String())
		}
	})
}

func TestOperationCommands_ClientOnly(t *testing.T) {
	root := NewRootCmd()
	for _, name := range []string{"deploy", "audit", "decommission", "key", "account"} {
		c := findSubcommand(root, name)
		if c == nil {
			t.Fatalf("%s not found", name)
		}
		if !isClientOnly(c) {
			t.Errorf("%s should be client-only", name)
		}
	}
	if dc := findSubcommand(root, "decommission"); dc.Flags().Lookup("force") == nil || dc.Flags().Lookup("yes") == nil {
		t.Error("decommission needs --force and --yes")
	}
}
