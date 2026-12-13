// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logged_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/logged"
	"github.com/toeirei/keymaster/v2/client/mock"
)

const secret = "sensitive-marker"

// captureLogs routes slog into a buffer for the test and returns it.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &output
}

type record struct {
	Message   string `json:"msg"`
	Level     string `json:"level"`
	Operation string `json:"operation"`
	Category  string `json:"error_category"`
}

func records(t *testing.T, output *bytes.Buffer) []record {
	t.Helper()
	var result []record
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		var r record
		if err := json.Unmarshal(line, &r); err != nil {
			t.Fatalf("invalid log record %q: %v", line, err)
		}
		result = append(result, r)
	}
	return result
}

func TestOperationsAreLoggedWithoutInputsOrErrorText(t *testing.T) {
	output := captureLogs(t)
	inner := mock.NewClient()
	inner.Overwrites.CreateAccount = func(context.Context, string, string, int, string, string, map[string]string) (client.Account, error) {
		return client.Account{}, errors.Join(errors.New(secret), os.ErrPermission)
	}
	inner.Overwrites.CreatePublicKey = func(context.Context, string, string, string, bool, time.Time) (client.PublicKey, error) {
		return client.PublicKey{Id: 7}, nil
	}
	c := logged.Wrap(inner)
	ctx := context.Background()

	if _, err := c.CreateAccount(ctx, secret, secret, 22, secret, "ssh", map[string]string{"key": secret}); err == nil {
		t.Fatal("the wrapper swallowed the error")
	}
	if key, err := c.CreatePublicKey(ctx, secret, secret, secret, false, time.Time{}); err != nil || key.Id != 7 {
		t.Fatalf("the wrapper changed the result: %v, %v", key, err)
	}

	if strings.Contains(output.String(), secret) {
		t.Fatalf("operational log contains inputs or error text: %s", output)
	}
	want := []record{
		{"operation started", "INFO", "account.create", ""},
		{"operation failed", "ERROR", "account.create", "permission_denied"},
		{"operation started", "INFO", "public_key.create", ""},
		{"operation completed", "INFO", "public_key.create", ""},
	}
	got := records(t, output)
	if len(got) != len(want) {
		t.Fatalf("got %d records, want %d: %s", len(got), len(want), output)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("record %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTransactionClientsAreLogged(t *testing.T) {
	output := captureLogs(t)
	tx := mock.NewClient()
	tx.Overwrites.DeleteAccounts = func(context.Context, ...client.AccountId) error { return nil }
	inner := mock.NewClient()
	inner.Overwrites.WithTransaction = func(ctx context.Context, fn func(context.Context, client.Client) error) error {
		return fn(ctx, tx)
	}

	err := logged.Wrap(inner).WithTransaction(context.Background(), func(ctx context.Context, c client.Client) error {
		return c.DeleteAccounts(ctx, 1, 2)
	})
	if err != nil {
		t.Fatal(err)
	}
	got := records(t, output)
	if len(got) != 2 || got[0].Operation != "account.delete" || got[1].Message != "operation completed" {
		t.Fatalf("the transaction client was not logged: %s", output)
	}
}

func TestReadsPassThroughUnlogged(t *testing.T) {
	output := captureLogs(t)
	inner := mock.NewClient()
	inner.Overwrites.ListAccounts = func(context.Context) ([]client.Account, error) {
		return []client.Account{{Id: 3}}, nil
	}
	accounts, err := logged.Wrap(inner).ListAccounts(context.Background())
	if err != nil || len(accounts) != 1 || accounts[0].Id != 3 {
		t.Fatalf("read did not pass through: %v, %v", accounts, err)
	}
	if output.Len() != 0 {
		t.Fatalf("a read was logged: %s", output)
	}
}
