// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
)

func TestAddAndEditAccountStoreTags(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	_, private := testui.NewKey(t)
	secret := map[string]string{"private_key": private}
	a, err := client.AddAccount(ctx, cl, client.AccountData{"root", "web.example", 22, "", "ssh", secret, []string{"web"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := cl.GetAccount(ctx, a.Id); err != nil || !slices.Equal(got.Tags, []string{"web"}) {
		t.Fatalf("stored %+v, %v", got, err)
	}
	edited, err := client.EditAccount(ctx, cl, a.Id, client.AccountData{"admin", "web.example", 2222, "d", "ssh", client.SecretValues(a.ConnectorSecret), nil})
	if err != nil || edited.Username != "admin" || edited.Port != 2222 {
		t.Fatalf("edited %+v, %v", edited, err)
	}
	if got, _ := cl.GetAccount(ctx, a.Id); len(got.Tags) != 0 {
		t.Fatalf("tags kept: %v", got.Tags)
	}
}

func TestSecretTemplateKeepsDeclaredValues(t *testing.T) {
	fields := []client.SecretField{{Key: "a", Value: "default"}, {Key: "b", Value: "new"}}
	got := client.SecretTemplate(fields, map[string]string{"a": "mine", "gone": "x"})
	if want := map[string]string{"a": "mine", "b": "new"}; !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := client.SecretValues(nil); len(got) != 0 {
		t.Fatalf("nil secret gave %v", got)
	}
}
