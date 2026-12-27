// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"golang.org/x/crypto/ssh"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func page(t *testing.T, cl client.Client) (*Page, *gg.Window) {
	t.Helper()
	p := New(cl)
	w := kittest.Window(t, nil, kittest.Page(p))
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) > 0 || strings.Contains(kittest.Texts(w), "Error") })
	return p, w
}

func TestListShowsTheKeys(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	if got := len(p.list.Table().Items()); got != len(f.Keys) {
		t.Fatalf("%d rows, want %d", got, len(f.Keys))
	}
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
}

func TestCreateTakesTheCommentFromTheKey(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	before := len(p.list.Table().Items())
	authorized, _ := testui.NewKey(t)
	kittest.Click(t, w, ID+"_create")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, KeyID) })
	kittest.Type(t, w, KeyID, authorized+" new@host")
	kittest.Type(t, w, "publickey_tags", "team:ops")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == before+1 })
	pks, err := cl.ListPublicKeys(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(pks, func(k client.PublicKey) bool { return k.Comment == "new@host" })
	if i < 0 || !slices.Equal(pks[i].Tags, []string{"team:ops"}) {
		t.Fatalf("stored keys %+v", pks)
	}
}

func TestShowOffersTheLines(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	first := p.list.Table().Items()[0]
	p.show(w, []record{first})
	w.TestRender(nil)
	if !strings.Contains(kittest.Texts(w), first.key.Data[:20]) {
		t.Fatal("key line not shown")
	}
	kittest.Click(t, w, CloseID)
	if w.DialogIsVisible() {
		t.Fatal("dialog still open")
	}
}

func TestPlaceNarrowsByExpiryAndTag(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	all := len(p.list.Table().Items())
	for _, want := range []string{expired, soon, later, never} {
		p.Place(w, kit.Place{Filters: map[string][]string{"expiry": {want}}})
		w.TestRender(nil)
		rows := p.list.Table().Visible()
		if len(rows) == all {
			t.Fatalf("%s narrows nothing", want)
		}
		for _, r := range rows {
			if got := expiryValue(r.key); got != want {
				t.Fatalf("%s shows a key that is %s", want, got)
			}
		}
	}
	tagged := slices.IndexFunc(p.list.Table().Items(), func(r record) bool { return len(r.key.Tags) > 0 })
	if tagged < 0 {
		t.Fatal("fixture has no tagged key")
	}
	tag := p.list.Table().Items()[tagged].key.Tags[0]
	p.Place(w, kit.Place{Filters: map[string][]string{"tag": {tag}}})
	w.TestRender(nil)
	rows := p.list.Table().Visible()
	if len(rows) == 0 || len(rows) == all {
		t.Fatalf("%d of %d rows for the tag", len(rows), all)
	}
	for _, r := range rows {
		if !slices.Contains(r.key.Tags, tag) {
			t.Fatalf("shows %+v", r.key)
		}
	}
}

func TestDetailShowsTheKeyAndLeadsOn(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	var went []kit.Place
	kit.OnGoTo(w, func(_ *gg.Window, pl kit.Place) { went = append(went, pl) })
	i := slices.IndexFunc(p.list.Table().Items(), func(r record) bool { return len(r.reached) > 1 && len(r.rules) > 0 })
	if i < 0 {
		t.Fatal("fixture has no key with several accounts")
	}
	r := p.list.Table().Items()[i]
	p.Place(w, kit.Place{Key: fmt.Sprint(r.key.Id)})
	w.TestRender(nil)
	w.TestRender(nil)
	texts := kittest.Texts(w)
	// the fingerprint is in groups of a text each
	joined := strings.ReplaceAll(strings.ReplaceAll(texts, "\n", ""), " ", "")
	for _, want := range []string{r.key.Algorithm, strings.TrimPrefix(fingerprint(r.key), "SHA256:")} {
		if !strings.Contains(joined, want) {
			t.Fatalf("detail lacks %q:\n%s", want, texts)
		}
	}
	// the details scroll, so a row may be below what shows
	for _, leaf := range []string{accountID(r.reached[0]), ruleID(r.rules[0].rule)} {
		w.ScrollToView(kittest.ID(t, w, leaf))
		w.TestRender(nil)
		kittest.Click(t, w, leaf)
	}
	if len(went) != 2 || went[0].Page != "accounts" || went[0].Key != fmt.Sprint(r.reached[0].Id) || went[1].Page != "rules" {
		t.Fatalf("went to %+v", went)
	}

	// several accounts are offered in a dialog, over the details
	p.showAccounts(w, []record{r})
	w.TestRender(nil)
	if !w.DialogIsVisible() || !kittest.Shown(w, CloseID) {
		t.Fatal("no dialog with the accounts")
	}
	kittest.Click(t, w, CloseID)
}

func TestFingerprintIsThatOfSSH(t *testing.T) {
	authorized, _ := testui.NewKey(t)
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authorized))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fingerprint(client.PublicKey{Data: base64.StdEncoding.EncodeToString(k.Marshal())}), ssh.FingerprintSHA256(k); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if got := fingerprint(client.PublicKey{Data: "no base64!"}); got != "" {
		t.Fatalf("got %q for unreadable data", got)
	}
}

// The table and the details go by the same accounts, a deactivated one too.
func TestTheDetailsCountTheAccountsOfTheTable(t *testing.T) {
	cl := testui.NewClient()
	fx := testui.AccessFixture(t, cl)
	if _, err := cl.SetAccountActive(t.Context(), fx.Accounts["a1"].Id, false); err != nil {
		t.Fatal(err)
	}
	records, err := New(cl).load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if len(r.reached) != r.ActiveAccounts {
			t.Errorf("%s: %d in the details, %d in the table", r.key.Comment, len(r.reached), r.ActiveAccounts)
		}
	}
}
