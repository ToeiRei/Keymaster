// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// world is what a test client knows.
type world struct {
	accounts, dirty []client.Account
	keys            []client.PublicKey
	logs            []client.AuditLog
	health          []client.AccountHealth
}

func sample() world {
	accounts := []client.Account{{Id: 1, Username: "root", Host: "web", Port: 22, IsActive: true}, {Id: 2, Username: "admin", Host: "db", Port: 22, IsActive: true}}
	return world{
		accounts: accounts,
		dirty:    accounts[1:],
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-dss", Comment: "museum"}},
		logs: []client.AuditLog{
			{Id: 4, Action: "account.deploy.requested", Timestamp: time.Now()},
			{Id: 3, Action: "account.deploy", Timestamp: time.Now(),
				Details: client.AuditLogDetails{{Key: "accountId", Value: "1"}, {Key: "result", Value: "error"}}},
		},
		health: []client.AccountHealth{{Account: 2, Findings: []client.Finding{{Code: client.FindingFailing, Detail: "timeout"}}}},
	}
}

func (o world) client() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts:      func(context.Context) ([]client.Account, error) { return o.accounts, nil },
		ListPublicKeys:    func(context.Context) ([]client.PublicKey, error) { return o.keys, nil },
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return o.dirty, nil },
		ListAuditLogs: func(_ context.Context, after client.AuditLogId, _ int) ([]client.AuditLog, error) {
			if after > 0 {
				return nil, nil
			}
			return o.logs, nil
		},
		ListAccountHealth: func(context.Context) ([]client.AccountHealth, error) { return o.health, nil },
	}))
}

// shown is the loaded page of o and where it went last.
func shown(t *testing.T, o world) (*Page, *gg.Window, *kit.Place) {
	t.Helper()
	p := New(o.client(), func() client.AuditFilter { return client.AuditAll })
	w := kittest.Window(t, nil, kittest.Page(p))
	went := &kit.Place{}
	kit.OnGoTo(w, func(_ *gg.Window, place kit.Place) { *went = place })
	kittest.Pump(t, w, func() bool { return p.data != nil })
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	return p, w, went
}

// reach scrolls to the control called leaf and clicks it.
func reach(t *testing.T, w *gg.Window, leaf string) {
	t.Helper()
	w.ScrollToView(kittest.ID(t, w, leaf))
	w.TestRender(nil)
	kittest.Click(t, w, leaf)
}

func has(t *testing.T, w *gg.Window, wants ...string) {
	t.Helper()
	s := kittest.Texts(w)
	for _, want := range wants {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard misses %q:\n%s", want, s)
		}
	}
}

func TestShowsTheOverview(t *testing.T) {
	asked := client.AuditFilter("")
	p := New(sample().client(), func() client.AuditFilter { asked = client.AuditAll; return asked })
	w := kittest.Window(t, nil, kittest.Page(p))
	kittest.Pump(t, w, func() bool { return p.data != nil })
	has(t, w, "2 accounts", "Current",
		"1 account waits for a deploy", "1 of them not reached lately: db", "Deploy 1 account",
		"1 host was not reached lately", "db, never reached", "1 key is weak", "museum (ssh-dss)",
		"Activity per week", "1 deployed, 0 verified", "Recent Activity", "root@web", "Failed")
	if asked != client.AuditAll {
		t.Fatal("the activity filter was not asked for")
	}
	// the request only announces what the account records
	if s := kittest.Texts(w); strings.Count(s, "Deploy Account") != 1 {
		t.Errorf("want one entry of the deploy:\n%s", s)
	}
	kittest.Click(t, w, ReloadID)
	kittest.Pump(t, w, func() bool { return p.gen == 2 && !p.loading })
}

func TestLeadsToTheMatter(t *testing.T) {
	_, w, went := shown(t, sample())
	for _, c := range []struct {
		click string
		place kit.Place
	}{
		{insight.LegendID(insight.StateOK), filtered("accounts", "state", "ok")},
		{"todo_not_reached_open", filtered("accounts", "contact", "failing")},
		{"todo_weak_open", kit.Place{Page: "publickeys", Key: "1"}},
		{AuditID, kit.Place{Page: "auditlog"}},
	} {
		reach(t, w, c.click)
		if !reflect.DeepEqual(*went, c.place) {
			t.Errorf("%s went to %+v, want %+v", c.click, *went, c.place)
		}
	}
	for item, page := range map[string]string{AddAccountID: "accounts", AddKeyID: "publickeys", AddRuleID: "rules"} {
		kittest.Menu(t, w, AddID, item)
		if want := (kit.Place{Page: page, New: true}); !reflect.DeepEqual(*went, want) {
			t.Errorf("%s went to %+v, want %+v", item, *went, want)
		}
	}
	reach(t, w, DeployID)
	if kit.Covered(w) == nil {
		t.Error("the deploy did not open")
	}
}

func TestQuiet(t *testing.T) {
	o := sample()
	o.dirty, o.health, o.keys, o.logs = nil, nil, nil, nil
	_, w, _ := shown(t, o)
	has(t, w, "All is well", "Nothing was deployed or", "No recent activity")
	reach(t, w, VerifyID)
	if kit.Covered(w) == nil {
		t.Error("the check did not open")
	}
}

func TestEmptyDatabase(t *testing.T) {
	_, w, went := shown(t, world{})
	// the first time it leads to the welcome of the accounts, once
	kittest.Pump(t, w, func() bool { return went.Page == "accounts" })
	*went = kit.Place{}
	has(t, w, "No accounts yet")
	if went.Page != "" {
		t.Errorf("led away again to %+v", *went)
	}
	reach(t, w, FirstAccountID)
	if want := (kit.Place{Page: "accounts", New: true}); !reflect.DeepEqual(*went, want) {
		t.Errorf("went to %+v, want %+v", *went, want)
	}
}

func TestExpiredAndSoon(t *testing.T) {
	o := sample()
	o.keys = []client.PublicKey{
		{Id: 1, Algorithm: "ssh-ed25519", Comment: "old", ExpiresAt: time.Now().AddDate(0, 0, -2)},
		{Id: 2, Algorithm: "ssh-ed25519", Comment: "next", ExpiresAt: time.Now().AddDate(0, 0, 3)},
	}
	_, w, went := shown(t, o)
	has(t, w, "1 key has expired", "old since", "1 key expires within 30 days", "next")
	reach(t, w, "todo_expired_open")
	if want := filtered("publickeys", "expiry", "expired"); !reflect.DeepEqual(*went, want) {
		t.Errorf("went to %+v, want %+v", *went, want)
	}
}

func TestTheTipSumsUpManyHosts(t *testing.T) {
	o := sample()
	o.dirty, o.accounts = nil, nil
	for i := range 17 {
		a := client.Account{Id: client.AccountId(i + 1), Username: "root", Host: "host-" + strconv.Itoa(i), Port: 22, IsActive: true}
		o.accounts, o.dirty = append(o.accounts, a), append(o.dirty, a)
	}
	_, w, _ := shown(t, o)
	id := kittest.ID(t, w, "todo_dirty_tip")
	w.ScrollToView(id)
	w.TestRender(nil)
	var x, y float32
	var find func(l *gg.Layout)
	find = func(l *gg.Layout) {
		if l.Shape != nil && (l.Shape.ID == id || l.Shape.ID == "todo_dirty_tip") {
			x, y = l.Shape.X+10, l.Shape.Y+10
		}
		for i := range l.Children {
			find(&l.Children[i])
		}
	}
	find(w.TestRender(nil))
	w.EventFn(&gg.Event{Type: gg.EventMouseMove, MouseX: x, MouseY: y})
	w.FrameFn()
	has(t, w, "host-0\nhost-1\nhost-2\nhost-3\nhost-4\n"+i18n.T("insight.tip_more", 12))
}
