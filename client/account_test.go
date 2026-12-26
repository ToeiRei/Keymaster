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
	"github.com/toeirei/keymaster/v2/i18n"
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

func TestNameAccountsAndHostInfoLines(t *testing.T) {
	i18n.SetLang("en")
	one := []client.Account{{Username: "root", Host: "web", Port: 22, Connector: "ssh"}}
	if got := client.NameAccounts(one); got != one[0].String() {
		t.Fatalf("one: %q", got)
	}
	if got := client.NameAccounts(append(one, one[0])); got != "2 Accounts" {
		t.Fatalf("two: %q", got)
	}
	if got := client.HostInfoLines([]client.HostInfo{{Label: i18n.RawText("OS"), Value: i18n.RawText("Debian")}}); len(got) != 1 || got[0] != "OS: Debian" {
		t.Fatalf("lines %q", got)
	}
}

func TestPickAccountsByScopeAndTags(t *testing.T) {
	web := client.Account{Id: 1, Tags: []string{"web"}}
	db := client.Account{Id: 2, Tags: []string{"db"}}
	all, dirty := []client.Account{web, db}, []client.Account{db}
	ids := func(as []client.Account) []client.AccountId {
		out := make([]client.AccountId, len(as))
		for i, a := range as {
			out[i] = a.Id
		}
		return out
	}
	if got := ids(client.PickAccounts(all, dirty, false, nil)); !slices.Equal(got, []client.AccountId{2}) {
		t.Fatalf("dirty %v", got)
	}
	if got := ids(client.PickAccounts(all, dirty, true, []string{"web"})); !slices.Equal(got, []client.AccountId{1}) {
		t.Fatalf("all web %v", got)
	}
	if got := client.PickAccounts(all, dirty, false, []string{"web"}); len(got) != 0 {
		t.Fatalf("dirty web %v", got)
	}
}
