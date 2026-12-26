// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client_test

import (
	"context"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
)

func TestOnboardingNamesAndCredentials(t *testing.T) {
	o := client.Onboarding{Method: client.OnboardKey, Host: " git.example ", Port: 2222, User: "git ", PrivateKey: "K", Passphrase: "P"}.Trimmed()
	if o.Target() != "git@git.example:2222" || o.Server() != "git.example:2222" {
		t.Fatalf("target %q, server %q", o.Target(), o.Server())
	}
	if c := o.Credentials(); string(c.PrivateKey) != "K" || string(c.Passphrase) != "P" || c.UseAgent {
		t.Fatalf("credentials %+v", c)
	}
	o.Method, o.Port = client.OnboardAgent, 22
	if c := o.Credentials(); !c.UseAgent || o.Server() != "git.example" {
		t.Fatalf("agent %+v, server %q", c, o.Server())
	}
}

func TestKeptByDefaultLeavesDoubtfulOut(t *testing.T) {
	in := client.HostInspection{Keys: make([]client.PublicKey, 3), Doubtful: []int{1}}
	if got := in.KeptByDefault(); !slices.Equal(got, []bool{true, false, true}) {
		t.Fatalf("kept %v", got)
	}
	if got := client.KeyLabel(client.PublicKey{Algorithm: "ssh-ed25519", Data: "AAAAC3Nza1234567890", Comment: "me"}); got != "ssh-ed25519 …34567890 me" {
		t.Fatalf("label %q", got)
	}
}

func TestAddLaterKeepsTheLoginKey(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	_, private := testui.NewKey(t)
	a, line, err := client.AddLater(ctx, cl, client.Onboarding{Method: client.OnboardLater, Host: "h", Port: 22, User: "root", Tags: []string{"web"}, LoginKey: private})
	if err != nil || line != "" {
		t.Fatalf("line %q, %v", line, err)
	}
	got, err := cl.GetAccount(ctx, a.Id)
	if err != nil || client.SecretValues(got.ConnectorSecret)["private_key"] == "" || !slices.Equal(got.Tags, []string{"web"}) {
		t.Fatalf("stored %+v, %v", got, err)
	}
}
