package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/browserview"
	"github.com/toeirei/keymaster/v2/client/bunrewrite"
	"golang.org/x/crypto/ssh"
	"os"
	"strings"
)

func TestProductionOperationsOnDisposableDatabase(t *testing.T) {
	ctx := context.Background()
	c, err := bunrewrite.NewDefaultBunClient("test")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	pieces := strings.Fields(string(ssh.MarshalAuthorizedKey(key)))
	added, err := perform(ctx, c, browserview.Operation{Action: "key.add", Key: client.NewPublicKey{Algorithm: pieces[0], Data: pieces[1], Comment: "fixture", Tags: []string{"demo"}}})
	if err != nil {
		t.Fatal(err)
	}
	edited, err := perform(ctx, c, browserview.Operation{Action: "key.edit", KeyID: added.Key.Id, Key: client.NewPublicKey{Comment: "updated fixture", Tags: []string{"changed"}}})
	if err != nil || edited.Key.Comment != "updated fixture" || len(edited.Key.Tags) != 1 || edited.Key.Tags[0] != "changed" {
		t.Fatalf("key edit did not persist: %+v, %v", edited.Key, err)
	}
	rule, err := perform(ctx, c, browserview.Operation{Action: "rule.add", Rule: client.Rule{PublicKeyId: edited.Key.Id}})
	if err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	updated, err := perform(ctx, c, browserview.Operation{Action: "rule.edit", RuleID: rule.Rule.Id, ExpiresAt: expiry})
	if err != nil || !updated.Rule.ExpiresAt.Equal(expiry) {
		t.Fatalf("rule expiry did not persist: %v", err)
	}
	if _, err := perform(ctx, c, browserview.Operation{Action: "rule.delete", RuleIDs: []client.RuleId{rule.Rule.Id}}); err != nil {
		t.Fatal(err)
	}
	if _, err := perform(ctx, c, browserview.Operation{Action: "key.delete", KeyIDs: []client.PublicKeyId{added.Key.Id}}); err != nil {
		t.Fatal(err)
	}
	keys, err := c.ListPublicKeys(ctx)
	if err != nil || len(keys) != 0 {
		t.Fatalf("key deletion failed: %v", err)
	}
}

func TestCannotWaitBehindScheduledJob(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operation.lock")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	first, err := takeLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, err := takeLock(path); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("contending request should fail fast, got %v", err)
	}
}

func TestRejectBulkDeployAndUnsupportedOperations(t *testing.T) {
	for _, op := range []browserview.Operation{{Action: "deploy"}, {Action: "audit"}, {Action: "rotate", AccountID: 1}, {Action: "restore"}, {Action: "key.add", Key: client.NewPublicKey{AllAccounts: true}}} {
		if validOperation(op) {
			t.Fatalf("unexpectedly allowed %s", op.Action)
		}
	}
}
