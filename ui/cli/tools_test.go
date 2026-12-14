// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

func TestImportAuthorizedKeys(t *testing.T) {
	c := newTestClient(t)
	ctx := context.Background()
	alg, data := testKeyParts(t)
	_, data2 := testKeyParts(t)

	input := strings.Join([]string{
		"# a comment line",
		"",
		alg + " " + data + " alice@laptop",
		alg + " " + data + " alice@laptop",  // duplicate comment
		alg + " " + data2 + " alice@laptop", // different key, same comment
		alg + " " + data,                    // no comment
		"not a key",
	}, "\n")

	var out bytes.Buffer
	if err := importAuthorizedKeys(ctx, c, strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Imported 2 keys, skipped 3") {
		t.Fatalf("unexpected output: %q", out.String())
	}
	keys, err := c.ListPublicKeys(ctx)
	if err != nil || len(keys) != 2 || keys[0].Comment != "alice@laptop" || keys[1].Comment != "alice@laptop" {
		t.Fatalf("unexpected keys %v, err %v", keys, err)
	}
}

func TestImportAuthorizedKeys_WarnsAboutWeakKey(t *testing.T) {
	c := newTestClient(t)
	alg, data := weakKeyParts(t)
	var out bytes.Buffer
	if err := importAuthorizedKeys(context.Background(), c, strings.NewReader(alg+" "+data+" old@host"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Imported 1 keys") || !strings.Contains(out.String(), "Warning: old@host: RSA key is shorter than 2048 bits") {
		t.Fatalf("unexpected output: %q", out.String())
	}
}

func TestShowAccountKeys(t *testing.T) {
	c := newTestClient(t)
	ctx := context.Background()
	alg, data := testKeyParts(t)

	acc, err := c.CreateAccount(ctx, "root", "h.example", 22, "", "ssh", testSecret(t))
	if err != nil {
		t.Fatal(err)
	}
	global, _ := c.CreatePublicKey(ctx, alg+" "+data, "global", "", time.Time{})
	if err := c.SetPublicKeyAllAccounts(ctx, global.Id, true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreatePublicKey(ctx, alg+" "+data, "unlinked", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := showAccountKeys(ctx, c, &out, acc.Id, time.Now()); err != nil {
		t.Fatal(err)
	}
	want := global.Algorithm + " " + global.Data + " global\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestRenderSSHConfig(t *testing.T) {
	got := renderSSHConfig([]client.Account{
		{Username: "root", Host: "a.example.com", Port: 22, Description: "web"},
		{Username: "bob", Host: "10.0.0.1", Port: 2222},
	}, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	for _, want := range []string{"# web\n", "Host root-a-example-com\n", "HostName 10.0.0.1", "    Port 2222\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Port 22\n") {
		t.Error("default port should be omitted")
	}
}
