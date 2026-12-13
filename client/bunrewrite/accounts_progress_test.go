// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package bunrewrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
)

func TestOperationalLogsCoverAccountOutcomesWithoutSecrets(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.operations")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })
	const secret = "sensitive-marker"
	if _, err := c.CreateAccount(ctx, secret, secret, 22, secret, "mock", map[string]string{"succeed": secret}); err == nil {
		t.Fatal("expected invalid connector secret to fail")
	}
	var ids []client.AccountId
	for i, succeed := range []string{"true", "false"} {
		account, err := c.CreateAccount(ctx, secret, fmt.Sprintf("%s%d", secret, i), 22, secret, "mock", map[string]string{"succeed": succeed})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, account.Id)
	}
	progress := make(chan client.ProgressAccounts)
	done := make(chan error, 1)
	go func() {
		done <- c.DeployAccounts(ctx, nil, progress, ids...)
		close(progress)
	}()
	for range progress {
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if strings.Contains(output.String(), secret) {
		t.Fatal("operational log contains sensitive input or error text")
	}
	var createFailed, accountSucceeded, accountFailed, batchReported bool
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		var event struct {
			Message     string `json:"msg"`
			Operation   string `json:"operation"`
			FailedCount int    `json:"failed_count"`
			Level       string `json:"level"`
		}
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid log record: %v", err)
		}
		if event.Operation == "account.create" && event.Message == "operation failed" && event.Level == "ERROR" {
			createFailed = true
		}
		if event.Operation == "account.deploy" {
			switch event.Message {
			case "account operation completed":
				accountSucceeded = true
			case "account operation failed":
				accountFailed = event.Level == "ERROR"
			case "batch processed":
				batchReported = event.FailedCount == 1
			}
		}
	}
	if !createFailed || !accountSucceeded || !accountFailed || !batchReported {
		t.Fatalf("missing expected operation outcomes: %s", output.String())
	}
}

func TestRunAccountsProgressBeyondConcurrencyLimit(t *testing.T) {
	for _, action := range []string{"deploy", "verify"} {
		t.Run(action, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			c, err := NewDefaultBunClient(log.Default(), "test.progress."+action)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Close(context.Background()) })
			var ids []client.AccountId
			for i := range 3 {
				account, err := c.CreateAccount(ctx, "root", fmt.Sprintf("host%d.example", i), 22, "", "mock", map[string]string{"succeed": "true"})
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, account.Id)
			}
			selectOp := func(con connector.Connector) connectorOperation {
				if action == "verify" {
					return con.Verify
				}
				return func(ctx context.Context, data connector.DeployData, conn connector.ConnectionData, requester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
					cache, err := con.Deploy(ctx, data, conn, requester, progress)
					return true, cache, err
				}
			}
			progress := make(chan client.ProgressAccounts)
			done := make(chan error, 1)
			go func() {
				done <- c.runAccounts(ctx, selectOp, "account."+action, nil, progress, 1, ids...)
				close(progress)
			}()
			var first, last client.ProgressAccounts
			for {
				select {
				case p, ok := <-progress:
					if !ok {
						if err := <-done; err != nil {
							t.Fatal(err)
						}
						for _, id := range ids {
							if p := last.Accounts[id]; p == nil || p.Err != nil || p.Progress != 1 {
								t.Fatalf("account %v did not complete: %+v", id, p)
							}
						}
						for _, p := range first.Accounts {
							if p.Progress == 1 {
								t.Fatal("an earlier progress snapshot was mutated")
							}
						}
						return
					}
					if first.Accounts == nil {
						first = p
					}
					last = p
				case <-ctx.Done():
					t.Fatal("operation stalled while starting accounts")
				}
			}
		})
	}
}

func TestRunAccountsCancelStopsQueuedAccounts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, err := NewDefaultBunClient(log.Default(), "test.progress.cancel")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	var ids []client.AccountId
	for i := range 3 {
		account, err := c.CreateAccount(ctx, "root", fmt.Sprintf("cancel%d.example", i), 22, "", "mock", map[string]string{"succeed": "true"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, account.Id)
	}
	started := make(chan struct{}, len(ids))
	progress := make(chan client.ProgressAccounts)
	done := make(chan error, 1)
	go func() {
		done <- c.runAccounts(ctx, func(connector.Connector) connectorOperation {
			return func(ctx context.Context, _ connector.DeployData, _ connector.ConnectionData, _ connector.UserRequester, _ chan<- connector.Progress) (bool, connector.Cache, error) {
				started <- struct{}{}
				<-ctx.Done()
				return false, nil, ctx.Err()
			}
		}, "account.deploy", nil, progress, 1, ids...)
		close(progress)
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first account did not start")
	}
	cancel()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	var last client.ProgressAccounts
	for {
		select {
		case p, ok := <-progress:
			if !ok {
				if err := <-done; err != nil {
					t.Fatal(err)
				}
				if len(started) != 0 {
					t.Fatal("queued account started after cancellation")
				}
				for _, id := range ids {
					if p := last.Accounts[id]; p == nil || !errors.Is(p.Err, context.Canceled) {
						t.Fatalf("account %v was not reported cancelled: %+v", id, p)
					}
				}
				return
			}
			last = p
		case <-timer.C:
			t.Fatal("cancelled operation did not finish")
		}
	}
}
