// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"testing"

	"github.com/toeirei/keymaster/client"
	"github.com/toeirei/keymaster/connector"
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
}

func (c *fakeTransferConnector) PrepareTransfer(ctx context.Context, data connector.DeployData, target connector.ConnectionData, requester connector.UserRequester, progress chan<- connector.Progress) (connector.TransferPreparation, error) {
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
	}{
		{name: "success"},
		{name: "write failure", writeFail: true},
		{name: "deactivation failure", disableFail: true},
		{name: "preparation failure", prepareFail: true},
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
			err = c.CreateAccountTransfer(ctx, nil, progress, account.Id, writer)
			wantError := tc.writeFail || tc.disableFail || tc.prepareFail
			if (err != nil) != wantError {
				t.Fatalf("error = %v, want error %v", err, wantError)
			}
			stored, getErr := c.GetAccount(ctx, account.Id)
			if getErr != nil || stored.IsActive != wantError {
				t.Fatalf("source account = %+v, error = %v", stored, getErr)
			}
			if fake.preparation.committed != !wantError || fake.preparation.aborted != (tc.writeFail || tc.disableFail) {
				t.Fatalf("preparation = %+v", fake.preparation)
			}
			if !wantError {
				var pkg transferPackage
				if err := json.Unmarshal(output.Bytes(), &pkg); err != nil {
					t.Fatal(err)
				}
				if pkg.Format != "keymaster-transfer" || pkg.Version != 1 || pkg.Username != "root" ||
					pkg.Host != "host.example" || pkg.Port != 2222 || pkg.Description != "server" ||
					string(pkg.PrivateKey) != "temporary key" {
					t.Fatal("transfer package does not contain the expected account and temporary credential")
				}
			}
		})
	}
}
