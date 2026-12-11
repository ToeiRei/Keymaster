// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
)

type fakeTransferPreparation struct {
	committed bool
	aborted   bool
	abortErr  error
}

func (s *fakeTransferPreparation) PrivateKey() []byte { return []byte("temporary key") }
func (s *fakeTransferPreparation) Commit()            { s.committed = true }
func (s *fakeTransferPreparation) Abort() error {
	s.aborted = true
	return s.abortErr
}

type fakeTransferConnector struct {
	connector.Connector
	preparation *fakeTransferPreparation
	err         error
	expiresAt   time.Time
}

func (c *fakeTransferConnector) PrepareTransfer(ctx context.Context, data connector.DeployData, target connector.ConnectionData, expiresAt time.Time, requester connector.UserRequester, progress chan<- connector.Progress) (connector.TransferPreparation, error) {
	c.expiresAt = expiresAt
	if c.err != nil {
		return nil, c.err
	}
	return c.preparation, nil
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestCreateAccountTransfer(t *testing.T) {
	ctx := context.Background()
	base, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeTransferConnector{Connector: base}
	connector.Register("transfer-test", fake)

	for _, tc := range []struct {
		name        string
		writeFail   bool
		disableFail bool
		prepareFail bool
		abortFail   bool
	}{
		{name: "success"},
		{name: "write failure", writeFail: true},
		{name: "deactivation failure", disableFail: true},
		{name: "preparation failure", prepareFail: true},
		{name: "cleanup failure", writeFail: true, abortFail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := NewDefaultBunClient(log.Default(), "test.transfer")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Close(ctx) })
			account, err := c.CreateAccount(ctx, "root", "host.example", 2222, "server", "transfer-test", map[string]string{"succeed": "true"})
			if err != nil {
				t.Fatal(err)
			}
			if tc.disableFail {
				_, err = c.bun.ExecContext(ctx, `CREATE TRIGGER reject_transfer_deactivation BEFORE UPDATE OF is_active ON accounts BEGIN SELECT RAISE(FAIL, 'deactivation failed'); END`)
				if err != nil {
					t.Fatal(err)
				}
			}
			fake.preparation = &fakeTransferPreparation{}
			if tc.abortFail {
				fake.preparation.abortErr = errors.New("cleanup failed")
			}
			fake.err = nil
			if tc.prepareFail {
				fake.err = errors.New("preparation failed")
			}
			var output bytes.Buffer
			var writer io.Writer = &output
			if tc.writeFail {
				writer = errorWriter{}
			}
			progress := make(chan client.ProgressAccount, 16)
			start := time.Now()
			err = c.CreateAccountTransfer(ctx, nil, progress, account.Id, time.Hour, writer)
			wantError := tc.writeFail || tc.disableFail || tc.prepareFail
			if (err != nil) != wantError {
				t.Fatalf("error = %v, want error %v", err, wantError)
			}
			if tc.abortFail && !strings.Contains(err.Error(), "cleanup failed") {
				t.Fatalf("cleanup failure must be reported: %v", err)
			}
			stored, getErr := c.GetAccount(ctx, account.Id)
			if getErr != nil || stored.IsActive != wantError {
				t.Fatalf("source account = %+v, error = %v", stored, getErr)
			}
			if fake.preparation.committed != !wantError || fake.preparation.aborted != (tc.writeFail || tc.disableFail) {
				t.Fatalf("preparation = %+v", fake.preparation)
			}
			if !tc.prepareFail && (fake.expiresAt.Before(start.Add(time.Hour)) || fake.expiresAt.After(time.Now().Add(time.Hour))) {
				t.Fatalf("expiresAt = %v, want one hour from now", fake.expiresAt)
			}
			logs, err := c.ListAuditLogs(ctx, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			result := slices.IndexFunc(logs, func(l client.AuditLog) bool { return l.Action == "account.transfer" })
			if result < 0 {
				t.Fatalf("no account.transfer audit log in %+v", logs)
			}
			details := map[string]string{}
			for _, d := range logs[result].Details {
				details[d.Key] = d.Value
			}
			if wantResult := map[bool]string{true: "error", false: "success"}[wantError]; details["result"] != wantResult || details["expiresAt"] == "" {
				t.Fatalf("audit details = %v, want result %s", details, wantResult)
			}
			if (details["cleanup"] == "failed") != tc.abortFail {
				t.Fatalf("audit details = %v, cleanup failure must be recorded", details)
			}
			if !wantError {
				if output.String() != "temporary key" {
					t.Fatal("transfer output must contain the temporary private key")
				}
			}
		})
	}
}

func TestCreateAccountTransfer_RejectsInvalidTTL(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.transfer.ttl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })

	for _, ttl := range []time.Duration{0, -time.Hour, client.MaxTransferTTL + time.Second} {
		if err := c.CreateAccountTransfer(ctx, nil, nil, 1, ttl, io.Discard); err == nil {
			t.Fatalf("ttl %v must be rejected", ttl)
		}
	}
}
