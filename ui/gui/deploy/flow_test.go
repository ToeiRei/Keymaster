// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the deploy and verify steps in a window, such as showing
// changes before writing.

package deploy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func init() { atLeast = 0 }

// holding makes runs that end wait as long as a test holds them, to look at
// what is shown meanwhile, however slow the machine is.
func holding(t *testing.T) *sync.RWMutex {
	t.Helper()
	var held sync.RWMutex
	before := shownEnough
	shownEnough = func(time.Time) <-chan time.Time {
		on := make(chan time.Time)
		go func() {
			held.RLock()
			defer held.RUnlock()
			close(on)
		}()
		return on
	}
	t.Cleanup(func() { kit.Wait(); shownEnough = before })
	return &held
}

// newClient is a client that does not take its time.
func newClient() *testui.Client {
	cl := testui.NewClient()
	cl.SetPace(time.Millisecond)
	return cl
}

// press scrolls to the control called leaf and clicks it.
func press(t *testing.T, w *gg.Window, leaf string) {
	t.Helper()
	w.ScrollToView(kittest.ID(t, w, leaf))
	w.TestRender(nil)
	kittest.Click(t, w, leaf)
}

// covered is a window that shows what covers it.
func covered(t *testing.T) *gg.Window {
	return kittest.Window(t, nil, func(w *gg.Window) gg.View {
		if p := kit.Covered(w); p != nil {
			return p.View(w)
		}
		return gg.Text(gg.TextCfg{Text: "beneath"})
	})
}

func flowOf(t *testing.T, w *gg.Window) *flow {
	t.Helper()
	f, ok := kit.Covered(w).(*flow)
	if !ok {
		t.Fatal("no flow open")
	}
	return f
}

// opened is a flow at its choice of accounts.
func opened(t *testing.T, kind Kind, cl client.Client) (*flow, *gg.Window) {
	t.Helper()
	w := covered(t)
	Open(w, kind, cl, nil)
	f := flowOf(t, w)
	kittest.Pump(t, w, func() bool { return f.loaded })
	return f, w
}

// arrive waits for step s and checks its page.
func arrive(t *testing.T, w *gg.Window, f *flow, s step) {
	t.Helper()
	kittest.Pump(t, w, func() bool { return f.step == s && !f.loading })
	w.TestRender(nil)
	if ids := w.TestDuplicateIDs(); len(ids) > 0 {
		t.Fatalf("duplicate IDs %v", ids)
	}
}

func dirtyCount(t *testing.T, cl client.Client) int {
	t.Helper()
	d, err := cl.ListAccountsDirty(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(d)
}

func contains(t *testing.T, w *gg.Window, texts ...string) {
	t.Helper()
	// long texts are broken into lines
	all := strings.Join(strings.Fields(kittest.Texts(w)), " ")
	for _, want := range texts {
		if !strings.Contains(all, want) {
			t.Errorf("%q is not shown:\n%s", want, all)
		}
	}
}

func TestDeployShowsTheChangesBeforeItWrites(t *testing.T) {
	held := holding(t)
	cl := newClient()
	testui.AccessFixture(t, cl)
	n := dirtyCount(t, cl)
	if n == 0 {
		t.Fatal("fixture has no dirty accounts")
	}
	f, w := opened(t, Deploy, cl)
	if len(f.chosen()) != n {
		t.Fatalf("%d chosen, want %d", len(f.chosen()), n)
	}
	arrive(t, w, f, choosing)
	kittest.Click(t, w, StartID)
	arrive(t, w, f, reviewing)
	contains(t, w, "This will change", "all live", "Is added: ", "Nothing has been changed so far.")
	if dirtyCount(t, cl) != n {
		t.Fatal("written before the user agreed")
	}
	for _, v := range []string{viewKeys, viewFile, viewAccounts} {
		kittest.Click(t, w, stage.SegmentID(ViewID, v))
		arrive(t, w, f, reviewing)
	}

	held.Lock()
	kittest.Click(t, w, NextID)
	w.TestRender(nil)
	step, closes := f.step, kittest.Shown(w, CloseID)
	held.Unlock()
	if step != deploying || closes {
		t.Fatal("a deploy under way can be closed")
	}
	arrive(t, w, f, finished)
	if d := dirtyCount(t, cl); d != 0 {
		t.Fatalf("still %d dirty", d)
	}
	press(t, w, DoneID)
	contains(t, w, "beneath")
}

func TestSkippedAccountsAreNotWritten(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	w := covered(t)
	closed := false
	a1, a2 := fx.Accounts["a1"], fx.Accounts["a2"]
	Run(w, Deploy, cl, []client.Account{a1, a2}, func(*gg.Window) { closed = true })
	f := flowOf(t, w)
	arrive(t, w, f, reviewing)
	press(t, w, CheckID(a2.Id))
	contains(t, w, "1 of 2 selected", "Deploy 1 account")
	before := dirtyCount(t, cl)
	kittest.Click(t, w, NextID)
	arrive(t, w, f, finished)
	if !f.deployed[a1.Id] || f.deployed[a2.Id] || dirtyCount(t, cl) != before-1 {
		t.Fatalf("deployed %v, %d dirty of %d", f.deployed, dirtyCount(t, cl), before)
	}
	kittest.Click(t, w, CloseID)
	if !closed {
		t.Fatal("onDone did not run")
	}
}

// inSync deploys to all accounts of cl.
func inSync(t *testing.T, cl client.Client) {
	t.Helper()
	accounts, err := cl.ListAccounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]client.AccountId, len(accounts))
	for i, a := range accounts {
		ids[i] = a.Id
	}
	progress := make(chan client.DeployProgressAccounts, 1000)
	if err := cl.DeployAccounts(t.Context(), nil, progress, ids...); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyLeadsToADeployThatShowsItsChangesFirst(t *testing.T) {
	held := holding(t)
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	inSync(t, cl)
	stranger, _ := testui.NewKey(t)
	cl.ChangeHost(fx.Accounts["a1"], stranger+" stranger")

	f, w := opened(t, Verify, cl)
	kittest.Click(t, w, StartID)
	arrive(t, w, f, reviewing)
	contains(t, w, "1 host differs", "1 key Keymaster does not know", "3 hosts match", "Too many on the host", "Missing on the host")
	held.Lock()
	kittest.Click(t, w, NextID)
	kind, step := f.kind, f.step
	held.Unlock()
	if kind != Deploy || step != comparing {
		t.Fatalf("kind %v step %v, want a deploy that reads first", kind, step)
	}
	arrive(t, w, f, reviewing)
	contains(t, w, "Is removed", "Deploying removes this access.")
}

func TestVerifyInSync(t *testing.T) {
	cl := newClient()
	testui.AccessFixture(t, cl)
	inSync(t, cl)
	f, w := opened(t, Verify, cl)
	kittest.Click(t, w, StartID)
	arrive(t, w, f, reviewing)
	contains(t, w, "Everything matches", "4 hosts match")
	if kittest.Shown(w, NextID) || !kittest.Shown(w, DoneID) {
		t.Fatal("offers to deploy what matches")
	}
}

// readingElsewhere is a client whose hosts take keys from other files as well.
type readingElsewhere struct{ *testui.Client }

func (c readingElsewhere) ListAccountHealth(ctx context.Context) ([]client.AccountHealth, error) {
	health, err := c.Client.ListAccountHealth(ctx)
	for i := range health {
		health[i].Findings = []client.Finding{{Code: client.FindingOtherKeys, Detail: "/root/.ssh/authorized_keys2"}}
	}
	return health, err
}

// That the files match does not mean that nobody else gets in.
func TestVerifyTellsAboutKeysInOtherFiles(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	inSync(t, cl)
	a1 := fx.Accounts["a1"]
	w := covered(t)
	Run(w, Verify, readingElsewhere{cl}, []client.Account{a1}, nil)
	f := flowOf(t, w)
	arrive(t, w, f, reviewing)
	contains(t, w, "Everything matches", "Keys in other files", accountTitle(a1)+" (/root/.ssh/authorized_keys2)")
	if len(f.elsewhere) != 1 {
		t.Errorf("tells about hosts that were not read: %v", f.elsewhere)
	}
}

// Both a restriction that goes and a new end are told.
func TestTheReasonNamesOptionsAndEnd(t *testing.T) {
	f := newFlow(Deploy, newClient(), nil, nil)
	k := client.KeyDifference{Change: client.Changed, Reason: client.ReasonText, HostOptions: `command="x"`}
	if got := f.reason(k); !strings.Contains(got, `command="x"`) || strings.Contains(got, "expiry") {
		t.Errorf("says %q", got)
	}
	k.ExpiresAt = time.Now().Add(time.Hour)
	if got := f.reason(k); !strings.Contains(got, `command="x"`) || !strings.Contains(got, "expiry") {
		t.Errorf("says %q", got)
	}
}

func TestKeepAnUnknownKey(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	inSync(t, cl)
	a1 := fx.Accounts["a1"]
	stranger, _ := testui.NewKey(t)
	cl.ChangeHost(a1, stranger+" stranger")
	w := covered(t)
	Run(w, Verify, cl, []client.Account{a1}, nil)
	f := flowOf(t, w)
	arrive(t, w, f, reviewing)
	press(t, w, KeepID)
	w.TestRender(nil)
	if err := w.TestClick(kittest.ID(t, w, KeepAddID)); !errors.Is(err, gg.ErrTestDisabled) {
		t.Fatalf("can add without a choice: %v", err)
	}
	kittest.Click(t, w, KeepKeyID(0))
	w.TestRender(nil)
	kittest.Click(t, w, KeepAddID)
	// the review stays in sight while the hosts are read again
	kittest.Pump(t, w, func() bool { return !f.again && len(f.unknownKeys()) == 0 })
	if f.step != reviewing {
		t.Fatalf("step %v after the key was stored", f.step)
	}
	keys, err := cl.ListPublicKeys(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(keys, func(k client.PublicKey) bool { return k.Comment == "stranger" })
	if i < 0 {
		t.Fatal("no key stored")
	}
	rules, err := cl.ListRules(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rules, func(r client.Rule) bool { return r.PublicKeyId == keys[i].Id && r.AccountId == a1.Id }) {
		t.Fatal("no rule for the account")
	}
}

func TestEscapeGivesUpReading(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	f, w := opened(t, Deploy, cl)
	kittest.Click(t, w, StartID)
	w.TestRender(nil)
	kittest.Key(t, w, CancelID, gg.KeyEscape)
	if f.step != choosing {
		t.Fatalf("step %v", f.step)
	}
	// the results of the read given up do not turn up later
	kit.Wait()
	w.FrameFn()
	if f.step != choosing {
		t.Fatal("a read given up went on")
	}
}

// Esc goes back a step wherever the focus is, and closes an open list first.
func TestEscapeGoesBack(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	f, w := opened(t, Deploy, cl)
	escape := func() {
		w.EventFn(&gg.Event{Type: gg.EventKeyDown, KeyCode: gg.KeyEscape})
		w.TestRender(nil)
	}
	kittest.Click(t, w, StartID)
	arrive(t, w, f, reviewing)
	escape()
	if f.step != choosing {
		t.Fatalf("step %v after the review", f.step)
	}
	kittest.Click(t, w, TagsID)
	w.TestRender(nil)
	if !stage.PopupOpen(w) {
		t.Fatal("the tags did not open")
	}
	escape()
	if stage.PopupOpen(w) || kit.Covered(w) == nil {
		t.Fatal("Esc closes the list alone")
	}
	escape()
	if kit.Covered(w) != nil {
		t.Fatal("still covered")
	}
}

func TestNoAccounts(t *testing.T) {
	_, w := opened(t, Verify, newClient())
	contains(t, w, "No accounts yet")
	if kittest.Shown(w, StartID) {
		t.Fatal("can start without accounts")
	}
}

// brokenHosts is a client some hosts of which fail.
type brokenHosts struct {
	*testui.Client
	compare, deploy map[client.AccountId]error
}

func (c *brokenHosts) CompareAccounts(ctx context.Context, ur client.UserRequester, progress chan<- client.VerifyProgressAccounts, ids ...client.AccountId) ([]client.Difference, error) {
	d, err := c.Client.CompareAccounts(ctx, ur, progress, ids...)
	progress <- c.failing(c.compare, ids)
	return slices.DeleteFunc(d, func(d client.Difference) bool { return c.compare[d.Account] != nil }), err
}

func (c *brokenHosts) DeployAccounts(ctx context.Context, ur client.UserRequester, progress chan<- client.DeployProgressAccounts, ids ...client.AccountId) error {
	ok := slices.DeleteFunc(slices.Clone(ids), func(id client.AccountId) bool { return c.deploy[id] != nil })
	err := c.Client.DeployAccounts(ctx, ur, progress, ok...)
	progress <- c.failing(c.deploy, ids)
	return err
}

func (c *brokenHosts) failing(errs map[client.AccountId]error, ids []client.AccountId) client.ProgressAccounts {
	p := client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{}}
	for _, id := range ids {
		p.Accounts[id] = &client.ProgressAccountWithError{ProgressAccount: client.ProgressAccount{Progress: 1}, Err: errs[id]}
	}
	return p
}

func TestFailedHosts(t *testing.T) {
	held := holding(t)
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	a1, a2, bare := fx.Accounts["a1"], fx.Accounts["a2"], fx.Accounts["bare"]
	b := &brokenHosts{cl, map[client.AccountId]error{a2.Id: errors.New("no route to host")}, map[client.AccountId]error{bare.Id: errors.New("disk full")}}
	w := covered(t)
	Run(w, Deploy, b, []client.Account{a1, a2, bare}, nil)
	f := flowOf(t, w)
	arrive(t, w, f, reviewing)
	contains(t, w, "1 host could not be read", "No way there", "Deploy 2 accounts")
	// what a host said shows on a click
	tile := fmt.Sprintf("%s_host_%d", copyID, a2.Id)
	if strings.Contains(kittest.Texts(w), "no route to host") {
		t.Fatal("shown before the click")
	}
	press(t, w, tile)
	contains(t, w, "no route to host")
	press(t, w, copyID)

	// trying again keeps the page and what was opened on it
	held.Lock()
	press(t, w, RetryID)
	step, again := f.step, f.again
	w.TestRender(nil)
	contains(t, w, "Trying again")
	held.Unlock()
	if step != reviewing || !again {
		t.Fatalf("step %v, again %v", step, again)
	}
	kittest.Pump(t, w, func() bool { return !f.again && !f.loading })
	arrive(t, w, f, reviewing)
	contains(t, w, "Try again", "no route to host")
	kittest.Click(t, w, NextID)
	arrive(t, w, f, finished)
	contains(t, w, "1 of 2 deployed", "disk full")

	// only the rest is written again
	b.deploy = nil
	press(t, w, RestID)
	arrive(t, w, f, finished)
	if !f.deployed[a1.Id] || !f.deployed[bare.Id] || f.deployed[a2.Id] {
		t.Fatalf("deployed %v", f.deployed)
	}
	contains(t, w, "2 accounts deployed")
}

func TestFileLinesFoldWhatIsFarFromAChange(t *testing.T) {
	var lines []client.LineDifference
	for range 10 {
		lines = append(lines, client.LineDifference{Text: "same"})
	}
	lines = append(lines, client.LineDifference{Change: client.Added, Text: "new"})
	got := fileLines(lines)
	if len(got) != 5 || got[0].Sign != "⋯" || got[4] != (stage.CodeLine{Sign: "+", Text: "new"}) {
		t.Fatalf("%+v", got)
	}
}

// What someone else changes after the review is shown before it is written.
func TestADeployShowsWhatChangedSinceTheReview(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	a1 := fx.Accounts["a1"]
	w := covered(t)
	Run(w, Deploy, cl, []client.Account{a1}, nil)
	f := flowOf(t, w)
	arrive(t, w, f, reviewing)
	before := dirtyCount(t, cl)

	line, _ := testui.NewKey(t)
	late, err := cl.CreatePublicKey(t.Context(), line, "late", "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cl.CreateRule(t.Context(), client.Rule{PublicKeyId: late.Id, AccountId: a1.Id}); err != nil {
		t.Fatal(err)
	}
	kittest.Click(t, w, NextID)
	kittest.Pump(t, w, func() bool { return f.outdated && f.step == reviewing && !f.loading })
	contains(t, w, "nothing was written yet")
	if f.deployed[a1.Id] || dirtyCount(t, cl) < before {
		t.Fatal("written without a look")
	}
	kittest.Click(t, w, NextID)
	arrive(t, w, f, finished)
	if !f.deployed[a1.Id] || f.outdated {
		t.Fatalf("deployed %v, outdated %v", f.deployed, f.outdated)
	}
}

// endsBadly is a client whose deploy fails as a whole after some hosts.
type endsBadly struct {
	*testui.Client
	done client.AccountId
}

func (c *endsBadly) DeployAccounts(ctx context.Context, ur client.UserRequester, progress chan<- client.DeployProgressAccounts, ids ...client.AccountId) error {
	if err := c.Client.DeployAccounts(ctx, ur, progress, c.done); err != nil {
		return err
	}
	p := client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{}}
	for _, id := range ids {
		p.Accounts[id] = &client.ProgressAccountWithError{}
	}
	p.Accounts[c.done].Progress = 1
	progress <- p
	return errors.New("the connection to the server is gone")
}

func TestWhatWasWrittenCountsWhenTheRunFails(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	a1, a2 := fx.Accounts["a1"], fx.Accounts["a2"]
	w := covered(t)
	Run(w, Deploy, &endsBadly{cl, a1.Id}, []client.Account{a1, a2}, nil)
	f := flowOf(t, w)
	arrive(t, w, f, reviewing)
	kittest.Click(t, w, NextID)
	arrive(t, w, f, finished)
	if !f.deployed[a1.Id] || f.deployed[a2.Id] {
		t.Fatalf("deployed %v", f.deployed)
	}
	contains(t, w, "1 of 2 deployed", "the connection to the server is gone")
}

// What goes to a host depends on the settings of its account as well.
func TestTheReviewGoesByTheSettingsToo(t *testing.T) {
	of := func(change func(*client.Account)) string {
		a := client.Account{Id: 1, Username: "root", Host: "web", Port: 22, IsActive: true, Connector: "ssh",
			ConnectorSecret: []client.SecretField{{Key: "key_line", Value: "full"}, {Key: "private_key", Sensitive: true}}}
		change(&a)
		return data{accounts: []client.Account{a}}.expects([]client.AccountId{1})
	}
	same := of(func(*client.Account) {})
	if of(func(a *client.Account) { a.Description, a.Tags = "other", []string{"x"} }) != same {
		t.Error("goes by what no host gets")
	}
	if of(func(a *client.Account) { a.IsActive = false }) == same {
		t.Error("does not see that the account was deactivated")
	}
	if of(func(a *client.Account) { a.ConnectorSecret[0].Value = "none" }) == same {
		t.Error("does not see the other hardening")
	}
}

// An account that is gone leaves the others readable.
func TestAnAccountDeletedSinceTheReviewIsLeftOut(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	a1, a2 := fx.Accounts["a1"], fx.Accounts["a2"]
	w := covered(t)
	Run(w, Deploy, cl, []client.Account{a1, a2}, nil)
	f := flowOf(t, w)
	arrive(t, w, f, reviewing)
	if err := cl.DeleteAccounts(t.Context(), a2.Id); err != nil {
		t.Fatal(err)
	}
	kittest.Click(t, w, NextID)
	kittest.Pump(t, w, func() bool { return f.outdated && f.step == reviewing && !f.loading })
	if f.runErr != nil || len(f.read) != 1 || f.read[0].Id != a1.Id || len(f.differences) != 1 {
		t.Fatalf("read %v, %d differences, error %v", f.read, len(f.differences), f.runErr)
	}
	kittest.Click(t, w, NextID)
	arrive(t, w, f, finished)
	if !f.deployed[a1.Id] {
		t.Error("the other one was not written")
	}
}
