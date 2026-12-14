// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	bun "github.com/toeirei/keymaster/v2/client/bunrewrite"
	"golang.org/x/crypto/ssh"
)

func newTestClient(t *testing.T) client.Client {
	t.Helper()
	c, err := bun.NewDefaultBunClient(log.Default(), "test.keymaster.cli")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

// testKeyParts returns the algorithm and base64 key data of a fresh key.
func testKeyParts(t *testing.T) (string, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatalf("ssh public key: %v", err)
	}
	fields := strings.Fields(string(ssh.MarshalAuthorizedKey(sshPub)))
	return fields[0], fields[1]
}

// weakKeyParts is testKeyParts for a 1024 bit RSA key, which sshkey warns about.
func weakKeyParts(t *testing.T) (string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	sshPub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("ssh public key: %v", err)
	}
	fields := strings.Fields(string(ssh.MarshalAuthorizedKey(sshPub)))
	return fields[0], fields[1]
}

func TestAddKey_WarnsAboutWeakKey(t *testing.T) {
	c := newTestClient(t)
	var out bytes.Buffer
	alg, data := weakKeyParts(t)
	if err := addKey(context.Background(), c, &out, alg, data, "old@host", "", false, time.Time{}); err != nil {
		t.Fatalf("addKey: %v", err)
	}
	if !strings.Contains(out.String(), "Key added successfully") || !strings.Contains(out.String(), "Warning: RSA key is shorter than 2048 bits") {
		t.Fatalf("unexpected output: %q", out.String())
	}
}

func TestKeyCommands_Flow(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(t)
	var out bytes.Buffer

	alg, data := testKeyParts(t)
	if err := addKey(ctx, c, &out, alg, data, "test-key@example.com", "primary host", false, time.Time{}); err != nil {
		t.Fatalf("addKey: %v", err)
	}
	if !strings.Contains(out.String(), "Key added successfully") {
		t.Fatalf("unexpected add output: %s", out.String())
	}
	keys, err := c.ListPublicKeys(ctx)
	if err != nil || len(keys) != 1 {
		t.Fatalf("ListPublicKeys: %v err=%v", keys, err)
	}
	id := keys[0].Id

	out.Reset()
	if err := listKeys(ctx, c, &out, "", "PRIMARY HOST"); err != nil || !strings.Contains(out.String(), "primary host") {
		t.Fatalf("list: %q err=%v", out.String(), err)
	}

	out.Reset()
	if err := showKey(ctx, c, &out, id); err != nil || !strings.Contains(out.String(), "primary host") {
		t.Fatalf("show: %q err=%v", out.String(), err)
	}

	out.Reset()
	expiry := time.Now().Add(30 * 24 * time.Hour)
	if err := setKeyExpiry(ctx, c, &out, id, expiry); err != nil || !strings.Contains(out.String(), "expiration set to") {
		t.Fatalf("set expiry: %q err=%v", out.String(), err)
	}
	out.Reset()
	if err := setKeyExpiry(ctx, c, &out, id, time.Time{}); err != nil || !strings.Contains(out.String(), "expiration cleared") {
		t.Fatalf("clear expiry: %q err=%v", out.String(), err)
	}
	if key, err := c.GetPublicKey(ctx, id); err != nil || key.Description != "primary host" {
		t.Fatalf("expiry must preserve description: %+v err=%v", key, err)
	}
	if err := setKeyDescription(ctx, c, &out, id, "secondary"); err != nil {
		t.Fatalf("set description: %v", err)
	}
	if err := setKeyDescription(ctx, c, &out, id, ""); err != nil {
		t.Fatalf("clear description: %v", err)
	}
	if key, err := c.GetPublicKey(ctx, id); err != nil || key.Description != "" || key.Comment != "test-key@example.com" {
		t.Fatalf("clear description: %+v err=%v", key, err)
	}

	out.Reset()
	if err := deleteKey(ctx, c, strings.NewReader("no\n"), &out, id, false); err != nil || !strings.Contains(out.String(), "Deletion cancelled") {
		t.Fatalf("declined delete: %q err=%v", out.String(), err)
	}
	if keys, _ := c.ListPublicKeys(ctx); len(keys) != 1 {
		t.Fatalf("key must survive a declined delete")
	}
	out.Reset()
	if err := deleteKey(ctx, c, strings.NewReader("yes\n"), &out, id, false); err != nil || !strings.Contains(out.String(), "Key deleted") {
		t.Fatalf("delete: %q err=%v", out.String(), err)
	}
	if keys, _ := c.ListPublicKeys(ctx); len(keys) != 0 {
		t.Fatalf("expected no keys, got %d", len(keys))
	}
}

func TestSetKeyGlobal(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(t)
	alg, data := testKeyParts(t)
	key, err := c.CreatePublicKey(ctx, alg+" "+data, "g@example.com", "", time.Time{})
	if err != nil {
		t.Fatalf("CreatePublicKey: %v", err)
	}

	steps := []struct {
		global bool
		want   string
	}{
		{true, "enabled for global deployment"},
		{true, "enabled for global deployment"}, // a no-op, but it would lift an expired rule
		{false, "disabled from global deployment"},
		{false, "already non-global"},
	}
	for _, s := range steps {
		var out bytes.Buffer
		if err := setKeyGlobal(ctx, c, &out, key.Id, s.global); err != nil || !strings.Contains(out.String(), s.want) {
			t.Fatalf("global=%v: %q err=%v, want %q", s.global, out.String(), err, s.want)
		}
	}

	// an expired rule for all accounts still shows as global but reaches
	// nobody: enabling again must make it reach everyone
	if err := setKeyGlobal(ctx, c, io.Discard, key.Id, true); err != nil {
		t.Fatal(err)
	}
	rules, err := c.ListRules(ctx, true)
	if err != nil || len(rules) != 1 {
		t.Fatalf("rules %v, %v", rules, err)
	}
	if _, err := c.UpdateRule(ctx, rules[0].Id, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := setKeyGlobal(ctx, c, io.Discard, key.Id, true); err != nil {
		t.Fatal(err)
	}
	if rules, err := c.ListRules(ctx, false); err != nil || len(rules) != 1 || !rules[0].ExpiresAt.IsZero() {
		t.Fatalf("the expired rule should be live again: %v, %v", rules, err)
	}
}

func TestListKeys_Filtering(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(t)
	for _, k := range []struct {
		comment string
		global  bool
	}{{"global-key", true}, {"local-key", false}} {
		alg, data := testKeyParts(t)
		if err := addKey(ctx, c, io.Discard, alg, data, k.comment, "", k.global, time.Time{}); err != nil {
			t.Fatalf("addKey: %v", err)
		}
	}

	tests := []struct {
		global, search string
		has, hasNot    string
	}{
		{"yes", "", "global-key", "local-key"},
		{"no", "", "local-key", "global-key"},
		{"", "LOCAL", "local-key", "global-key"},
		{"", "nomatch", "No keys found.", "-key"},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		if err := listKeys(ctx, c, &out, tt.global, tt.search); err != nil {
			t.Fatalf("listKeys: %v", err)
		}
		if !strings.Contains(out.String(), tt.has) || strings.Contains(out.String(), tt.hasNot) {
			t.Fatalf("global=%q search=%q: unexpected output %q", tt.global, tt.search, out.String())
		}
	}
}
