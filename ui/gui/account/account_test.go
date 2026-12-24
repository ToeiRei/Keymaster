// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"strconv"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

func page(t *testing.T, cl client.Client) (*Page, *gg.Window) {
	t.Helper()
	p := New(cl)
	w := kittest.Window(t, nil, p.View)
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) > 0 || strings.Contains(kittest.Texts(w), "Error") })
	return p, w
}

// pick selects the account a and renders, so the toolbar follows.
func pick(w *gg.Window, p *Page, as ...client.Account) {
	keys := make([]string, len(as))
	for i, a := range as {
		keys[i] = strconv.FormatInt(int64(a.Id), 10)
	}
	p.list.Table().Select(keys...)
	w.TestRender(nil)
}

func get(t *testing.T, cl client.Client, id client.AccountId) client.Account {
	t.Helper()
	a, err := cl.GetAccount(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestListShowsTheAccounts(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	if got := len(p.list.Table().Items()); got != len(f.Accounts) {
		t.Fatalf("%d rows, want %d", got, len(f.Accounts))
	}
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
}

func TestEditKeepsTheSecret(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	a := f.Accounts["a1"]
	pick(w, p, a)
	kittest.Click(t, w, ID+"_edit")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, PortID) && kittest.Shown(w, SecretID("private_key")) })
	// the stored system key is never shown, only that it is kept
	if s := kittest.Texts(w); strings.Contains(s, "PRIVATE KEY") || !strings.Contains(s, i18n.T("account.form.secret_kept")) {
		t.Fatalf("editor shows:\n%s", s)
	}
	kittest.Type(t, w, PortID, "2") // 22 becomes 222
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return get(t, cl, a.Id).Port == 222 })
	got := get(t, cl, a.Id)
	if got.ConnectorSecret == nil || client.SecretValues(got.ConnectorSecret)["private_key"] != client.SecretValues(a.ConnectorSecret)["private_key"] {
		t.Fatal("secret lost on save")
	}
}

func TestEditRefusesABadPort(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	pick(w, p, f.Accounts["a1"])
	kittest.Click(t, w, ID+"_edit")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, PortID) })
	kittest.Type(t, w, PortID, "99999")
	kittest.Click(t, w, crud.SaveID)
	if !strings.Contains(kittest.Texts(w), "must be between 1 and 65535") {
		t.Fatal("no range message")
	}
}

func TestDeactivateThenNothingToChange(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	a := f.Accounts["a1"]
	pick(w, p, a)
	kittest.Click(t, w, DeactivateID)
	shownInactive := func() bool {
		for _, r := range p.list.Table().Items() {
			if r.account.Id == a.Id {
				return !r.account.IsActive
			}
		}
		return false
	}
	kittest.Pump(t, w, shownInactive)
	pick(w, p, a)
	kittest.Click(t, w, DeactivateID)
	if !strings.Contains(kittest.Texts(w), "Nothing to change.") {
		t.Fatal("no nothing-to-change message")
	}
}

func TestDecommissionDeletes(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	a := f.Accounts["a1"]
	pick(w, p, a)
	kittest.Click(t, w, DeleteID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(0)) })
	kittest.Click(t, w, kit.ChooseID(0))
	kittest.Pump(t, w, func() bool {
		_, err := cl.GetAccount(context.Background(), a.Id)
		return err != nil
	})
	kittest.Pump(t, w, func() bool { return !kittest.Shown(w, run.CloseID) })
}

func TestAccessListsTheKeys(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	a := f.Accounts["a1"]
	want, err := cl.ListAccountAccess(context.Background(), a.Id)
	if err != nil || len(want) == 0 {
		t.Fatalf("fixture gives a1 no keys: %v", err)
	}
	pick(w, p, a)
	kittest.Click(t, w, AccessID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), want[0].PublicKey.Comment) })
	kittest.Click(t, w, AccessCloseID)
	if w.DialogIsVisible() {
		t.Fatal("dialog still open")
	}
}
