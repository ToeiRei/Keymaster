// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

// TestCreateAccountTransferWhenDeactivationFails covers what scenarios
// cannot provoke: the database refusing to deactivate the account.
func TestCreateAccountTransferWhenDeactivationFails(t *testing.T) {
	world := stub.NewWorld(t.Name())
	t.Cleanup(world.Close)
	ctx := stub.WithWorld(context.Background(), world)
	c, err := NewDefaultBunClient("test.transfer")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })
	target := stub.TargetName("root", "host.example", 22)
	account, err := c.CreateAccount(ctx, "root", "host.example", 22, "", stub.Key, stub.SecretValues(world.Id(), target, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.bun.ExecContext(ctx, `CREATE TRIGGER reject_transfer_deactivation BEFORE UPDATE OF is_active ON accounts BEGIN SELECT RAISE(FAIL, 'deactivation failed'); END`); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	progress := make(chan client.ProgressAccount, 16)
	if err := c.CreateAccountTransfer(ctx, nil, progress, account.Id, time.Hour, &output); err == nil {
		t.Fatal("transfer succeeded although the account could not be deactivated")
	}

	if stored, err := c.GetAccount(ctx, account.Id); err != nil || !stored.IsActive {
		t.Fatalf("account = %+v, error = %v, want it still active", stored, err)
	}
	var ops []stub.Op
	for _, call := range world.Target(target).Calls() {
		ops = append(ops, call.Op)
	}
	if want := []stub.Op{stub.OpPrepareTransfer, stub.OpAbort}; !slices.Equal(ops, want) {
		t.Fatalf("calls = %v, want %v", ops, want)
	}
	if left := world.Target(target).Temporary(); len(left) != 0 {
		t.Fatalf("temporary keys left on the target: %v", left)
	}
}
