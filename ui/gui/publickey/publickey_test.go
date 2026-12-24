// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"slices"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func page(t *testing.T, cl client.Client) (*Page, *gg.Window) {
	t.Helper()
	p := New(cl)
	w := kittest.Window(t, nil, p.View)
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
