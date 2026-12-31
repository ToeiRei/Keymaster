// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

func page(t *testing.T, cl client.Client) (*Page, *gg.Window) {
	t.Helper()
	p := New(cl)
	w := kittest.Window(t, nil, view(p))
	kittest.Pump(t, w, p.list.Loaded)
	return p, w
}

// view is p as the window shows it: whatever covers it, else its head and
// its body.
func view(p *Page) func(*gg.Window) gg.View {
	return func(w *gg.Window) gg.View {
		if c := kit.Covered(w); c != nil {
			return c.View(w)
		}
		ww, _ := w.WindowSize()
		var head, body gg.View
		kit.Within(w, float32(ww)-2*kit.Margin, func() gg.View {
			body = p.View(w)
			if head = p.Header(w); head == nil {
				head = kit.Header("", p.Actions(w)...)
			}
			return nil
		})
		return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, SizeBorder: gg.NoBorder, Padding: gg.PadAll(kit.Margin), Content: []gg.View{head, body}})
	}
}

// act runs the action id on the selection, from the menu if it has no
// button.
func act(t *testing.T, w *gg.Window, id string) {
	t.Helper()
	if kittest.Shown(w, id) {
		kittest.Click(t, w, id)
		return
	}
	kittest.Menu(t, w, crud.MoreID(ID), id)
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
	stored := cl.StoredSecret(a.Id)["private_key"]
	pick(w, p, a)
	kittest.Click(t, w, ID+"_edit")
	kittest.Pump(t, w, func() bool {
		return kittest.Shown(w, PortID) && kittest.Shown(w, form.ReplaceID(SecretID("private_key")))
	})
	// the stored system key is never shown, only which one it is
	if s := kittest.Texts(w); strings.Contains(s, "PRIVATE KEY") || !strings.Contains(s, "SHA256") {
		t.Fatalf("editor shows:\n%s", s)
	}
	kittest.Type(t, w, PortID, "2") // 22 becomes 222
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return get(t, cl, a.Id).Port == 222 })
	if got := cl.StoredSecret(a.Id)["private_key"]; got == "" || got != stored {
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
	if !strings.Contains(strings.Join(strings.Fields(kittest.Texts(w)), " "), "must be between 1 and 65535") {
		t.Fatal("no range message")
	}
}

func TestDeactivateThenNothingToChange(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	a := f.Accounts["a1"]
	pick(w, p, a)
	act(t, w, DeactivateID)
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
	act(t, w, DeactivateID)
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
	act(t, w, DeleteID)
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
	act(t, w, ID+"_open")
	kittest.Pump(t, w, func() bool {
		return kittest.Shown(w, BackToListID) && strings.Contains(kittest.Texts(w), want[0].PublicKey.Comment)
	})
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	for tab, text := range map[string]string{
		tabRules:   i18n.T("gui.account.rule_this"),
		tabHistory: i18n.TAuditAction("rule.create"),
		tabHost:    i18n.T("gui.account.system_key"),
	} {
		kittest.Click(t, w, TabsID+"_"+tab)
		// the history is read on its own; without the text this times out
		t.Logf("tab %s has to show %q", tab, text)
		kittest.Pump(t, w, func() bool {
			return strings.Contains(strings.Join(strings.Fields(kittest.Texts(w)), " "), text)
		})
	}
	kittest.Click(t, w, BackToListID)
	w.TestRender(nil)
	if sel := p.list.Table().Selected(); len(sel) != 1 || sel[0].account.Id != a.Id {
		t.Fatalf("selection lost: %v", sel)
	}
}

func TestPlaceFiltersByStateAndTag(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	shown := func(filters map[string][]string) []client.AccountId {
		p.Place(w, kit.Place{Page: "accounts", Filters: filters})
		w.TestRender(nil)
		var ids []client.AccountId
		for _, r := range p.list.Table().Visible() {
			ids = append(ids, r.account.Id)
		}
		slices.Sort(ids)
		return ids
	}
	if got := shown(map[string][]string{"state": {stateInactive}}); !slices.Equal(got, []client.AccountId{f.Accounts["off"].Id}) {
		t.Fatalf("inactive: %v", got)
	}
	want := []client.AccountId{f.Accounts["a1"].Id, f.Accounts["off"].Id}
	slices.Sort(want)
	if got := shown(map[string][]string{"tag": {"site:berlin"}}); !slices.Equal(got, want) {
		t.Fatalf("tag: %v", got)
	}
	p.Place(w, kit.Place{Page: "accounts", Key: accountKey(f.Accounts["a2"].Id)})
	if sel := p.list.Table().Selected(); len(sel) != 1 || sel[0].account.Id != f.Accounts["a2"].Id {
		t.Fatalf("selected %v", sel)
	}
}

func TestStateStaysWhenTheHostDoesNotAnswer(t *testing.T) {
	finding := func(code string) client.AccountHealth {
		h := client.AccountHealth{Findings: []client.Finding{{Code: code}}}
		if code != client.FindingNeverReached {
			h.LastContact = time.Now()
		}
		return h
	}
	on := client.Account{IsActive: true}
	for _, c := range []struct {
		r    record
		want string
	}{
		{record{account: on}, stateOK},
		{record{account: client.Account{}, dirty: true}, stateInactive},
		{record{account: on, dirty: true}, stateDirty},
		{record{account: on, dirty: true, health: finding(client.FindingFailing)}, stateDirty},
		{record{account: on, health: finding(client.FindingFailing)}, stateOK},
		{record{account: on, health: finding(client.FindingStale)}, stateOK},
		{record{account: on, dirty: true, health: finding(client.FindingNeverReached)}, stateDirty},
		{record{account: on, health: finding(client.FindingNeverReached)}, stateNever},
	} {
		if got := c.r.state(); got != c.want {
			t.Errorf("%+v: %s, want %s", c.r, got, c.want)
		}
	}
}

func TestHistoryKeepsTheAccountsEntries(t *testing.T) {
	entry := func(id int, action, key, value string) client.AuditLog {
		return client.AuditLog{Id: client.AuditLogId(id), Action: action, Details: []client.AuditLogDetail{{Key: key, Value: value}}}
	}
	got := concerning([]client.AuditLog{
		entry(1, "account.deploy", "accountId", "3"),
		entry(2, "account.deploy.requested", "accountId", "3"),
		entry(3, "account.delete", "ids", "1, 3"),
		entry(4, "public_key.create", "id", "3"),
		entry(5, "account.update", "id", "33"),
		entry(6, "rule.create", "accountId", "3"),
	}, 3)
	var ids []client.AuditLogId
	for _, l := range got {
		ids = append(ids, l.Id)
	}
	if !slices.Equal(ids, []client.AuditLogId{1, 3, 6}) {
		t.Fatalf("entries %v", ids)
	}
}

func TestEditSwitchesAYesNoSecret(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	a := f.Accounts["a1"]
	pick(w, p, a)
	kittest.Click(t, w, ID+"_edit")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, SecretID("omit_passphrase")) })
	if texts := kittest.Texts(w); strings.Contains(texts, "true/false") {
		t.Fatalf("yes or no asked as text:\n%s", texts)
	}
	kittest.Click(t, w, SecretID("omit_passphrase"))
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool {
		return client.SecretValues(get(t, cl, a.Id).ConnectorSecret)["omit_passphrase"] == "true"
	})
}

func TestEscLeavesTheDetails(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	pick(w, p, f.Accounts["a1"])
	act(t, w, ID+"_open")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, detailTitleID) })
	kittest.Key(t, w, detailTitleID, gg.KeyEscape)
	if p.open != nil {
		t.Fatal("still on the details")
	}
}

// A tag is added and removed where it is shown; if someone loses access by
// that, one is asked first.
func TestTagsAreEditedInPlace(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p, w := page(t, cl)
	a := f.Accounts["a1"]
	pick(w, p, a)
	act(t, w, ID+"_open")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, DetailTagsID+"_add") })
	have := func() []string {
		for _, r := range p.list.All() {
			if r.account.Id == a.Id {
				return r.account.Tags
			}
		}
		return nil
	}
	before := len(have())

	kittest.Click(t, w, DetailTagsID+"_add")
	w.TestRender(nil)
	kittest.Type(t, w, "search", "Brand:New")
	w.TestRender(nil)
	kittest.Click(t, w, stage.OptionID(0))
	kittest.Pump(t, w, func() bool { return slices.Contains(have(), "brand:new") })

	// nobody loses access by that one
	i := slices.Index(have(), "brand:new")
	kittest.Click(t, w, stage.TagID(DetailTagsID, i))
	w.TestRender(nil)
	kittest.Click(t, w, DetailTagsID+"_drop")
	kittest.Pump(t, w, func() bool { return len(have()) == before })

	for i, tag := range have() {
		r, _ := p.shown()
		if r.lost(tag) == 0 {
			continue
		}
		kittest.Key(t, w, stage.TagID(DetailTagsID, i), gg.KeyDelete)
		w.TestRender(nil)
		if !w.DialogIsVisible() || len(have()) != before {
			t.Fatalf("removing %s takes access away without a question", tag)
		}
		return
	}
	t.Fatal("no tag gives access")
}
