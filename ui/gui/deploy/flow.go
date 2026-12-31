// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file runs the steps of a deploy or verify: choose accounts, read the
// hosts, review and write.

package deploy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// step is where the task is.
type step int

const (
	// choosing the accounts
	choosing step = iota
	// comparing reads the hosts
	comparing
	// reviewing what differs
	reviewing
	// deploying writes to the hosts
	deploying
	// finished shows how the deploy went
	finished
)

// frames are the IDs of the steps' scrolling content.
var frames = [...]string{"flow_choose", "flow_compare", "flow_review", "flow_deploy", "flow_finished"}

// data is what the task needs to know of the database.
type data struct {
	accounts, dirty []client.Account
	tags            []client.Tag
	keys            []client.PublicKey
	rules           []client.Rule
}

// flow is a task under way; only the frame thread touches it.
type flow struct {
	kind   Kind
	cl     client.Client
	onDone func(*gg.Window)
	step   step

	data    data
	loaded  bool
	loading bool
	err     error

	// picked are the accounts chosen before the task began; nil lets the
	// user choose by all and tags.
	picked []client.Account
	all    bool
	tags   []string

	// the run under way or the last one, over targets
	run     int
	targets []client.Account
	last    client.ProgressAccounts
	// again is set while the hosts are read once more behind the review
	again bool
	// keeping is set while unknown keys are stored; a deploy would remove them
	keeping   bool
	runErr    error
	cancel    func()
	cancelled bool
	// dots are those on the lines of the picture
	dots stage.Rounds

	// what the hosts read last hold, by account; unread ones failed
	read   []client.Account
	readAt time.Time
	// seen is what Keymaster wanted on the hosts when they were read
	seen data
	// outdated is set if that was no longer so when it was to be written
	outdated    bool
	differences map[client.AccountId]client.Difference
	unreadErrs  map[client.AccountId]error
	// elsewhere are the findings of a verify about keys that count besides
	// the file that was compared, or instead of it
	elsewhere map[client.AccountId][]client.Finding
	view      string
	// skipped accounts stay as they are
	skipped map[client.AccountId]bool
	// toggled are the cards and rows opened or closed by hand
	toggled map[string]bool
	// said is, for each reason, the host whose words are open, 0 for none
	said map[client.Failure]client.AccountId
	// copied is the ID of the button whose errors are in the clipboard
	copied string

	// deployed are the accounts done since the hosts were read; failed the
	// errors of the last deploy.
	deployed map[client.AccountId]bool
	failed   map[client.AccountId]error
}

func newFlow(kind Kind, cl client.Client, accounts []client.Account, onDone func(*gg.Window)) *flow {
	return &flow{kind: kind, cl: cl, picked: accounts, onDone: onDone, all: kind == Verify, view: viewAccounts,
		deployed: map[client.AccountId]bool{}}
}

// enter shows step s from its top, with the focus on its heading.
func (f *flow) enter(w *gg.Window, s step) {
	f.step = s
	leaf := stage.HeadingID
	if s == comparing || s == deploying {
		leaf = CancelID
	}
	w.SetFocus(frames[s] + ":" + leaf)
	f.animate(w)
	if !f.loaded && !f.loading {
		f.load(w)
	}
	w.InvalidateLayout()
}

// animation is the ID of the flow's one animation.
const animation = "deploy_flow"

// animate moves the pictures: as long as something runs, else for a short
// while only, to not wake the machine for decoration.
func (f *flow) animate(w *gg.Window) {
	const round, few = 3 * time.Second, 3
	at, most := f.step, 0
	f.dots.Stop(w, animation)
	switch at {
	case reviewing, finished:
		return
	case choosing:
		most = few
	}
	f.dots.Start(w, animation, round, most, 2*dotDelay, func(w *gg.Window) bool { return f.step == at && kit.Covered(w) == kit.Page(f) })
}

// close ends the task; a read under way is cancelled.
func (f *flow) close(w *gg.Window) {
	if f.step == deploying {
		return
	}
	f.giveUp()
	w.AnimationRemove(animation)
	kit.Uncover(w)
	if f.onDone != nil {
		f.onDone(w)
	}
}

func (f *flow) load(w *gg.Window) {
	f.loading = true
	kit.Load(w, f.fetch, func(_ *gg.Window, d data, err error) {
		f.loading, f.loaded, f.err = false, err == nil, err
		if err == nil {
			f.data = d
		}
	})
}

func (f *flow) fetch(ctx context.Context) (d data, err error) {
	if d.accounts, err = f.cl.ListAccounts(ctx); err != nil {
		return d, err
	}
	if d.dirty, err = f.cl.ListAccountsDirty(ctx); err != nil {
		return d, err
	}
	if d.tags, err = f.cl.ListTags(ctx); err != nil {
		return d, err
	}
	if d.keys, err = f.cl.ListPublicKeys(ctx); err != nil {
		return d, err
	}
	d.rules, err = f.cl.ListRules(ctx, true)
	return d, err
}

// chosen are the accounts to go on with.
func (f *flow) chosen() []client.Account {
	if f.picked != nil {
		return f.picked
	}
	return client.PickAccounts(f.data.accounts, f.data.dirty, f.all, f.tags)
}

// giveUp drops a read under way.
func (f *flow) giveUp() {
	if f.step == comparing || f.again {
		f.run++
		f.cancel()
	}
	f.again = false
}

// reread reads the hosts of the review once more. The review stays in
// sight: most of it will be the same.
func (f *flow) reread(w *gg.Window) {
	if f.again {
		return
	}
	f.again = true
	f.readHosts(w, f.read)
}

// compare reads the hosts of accounts and then shows what differs.
func (f *flow) compare(w *gg.Window, accounts []client.Account) {
	if len(accounts) == 0 {
		return
	}
	f.giveUp()
	f.outdated = false
	f.readHosts(w, accounts)
	f.enter(w, comparing)
}

func (f *flow) readHosts(w *gg.Window, accounts []client.Account) {
	var differences []client.Difference
	var seen data
	var health []client.AccountHealth
	op := func(ctx context.Context, ur client.UserRequester, progress chan<- client.ProgressAccounts, ids ...client.AccountId) (err error) {
		// before the hosts, so that nothing is taken for seen that was not
		if seen, err = f.fetch(ctx); err != nil {
			return err
		}
		// one deleted since has nothing to read, and would fail all others
		there := idsOf(seen.those(accounts))
		if len(there) == 0 {
			return i18n.NewError("errors.client.account_not_found", ids[0])
		}
		if differences, err = f.cl.CompareAccounts(ctx, ur, progress, there...); err != nil || f.kind != Verify {
			return err
		}
		// what was read stays worth showing after a cancel
		health, err = f.cl.ListAccountHealth(context.WithoutCancel(ctx))
		return err
	}
	f.start(w, op, accounts, func(w *gg.Window, res run.Result) {
		if res.Err == nil {
			accounts = seen.those(accounts)
		}
		f.read, f.readAt, f.runErr, f.seen = accounts, time.Now(), res.Err, seen
		f.differences = make(map[client.AccountId]client.Difference, len(differences))
		for _, d := range differences {
			f.differences[d.Account] = d
		}
		f.elsewhere = elsewhere(health, f.differences)
		f.unreadErrs = map[client.AccountId]error{}
		for id, p := range f.last.Accounts {
			f.unreadErrs[id] = p.Err
		}
		f.deployed, f.failed, f.copied = map[client.AccountId]bool{}, nil, ""
		// rules may have changed since
		f.load(w)
		if f.again {
			f.again = false
			w.InvalidateLayout()
			return
		}
		f.skipped, f.toggled = map[client.AccountId]bool{}, map[string]bool{}
		f.said = map[client.Failure]client.AccountId{}
		f.enter(w, reviewing)
	})
}

// elsewhereCodes are the findings [flow.elsewhere] is about.
var elsewhereCodes = []string{client.FindingKeysNotRead, client.FindingOtherKeys, client.FindingPossibleKeys}

// elsewhere picks the findings of elsewhereCodes of the accounts that were
// read.
func elsewhere(health []client.AccountHealth, read map[client.AccountId]client.Difference) map[client.AccountId][]client.Finding {
	found := map[client.AccountId][]client.Finding{}
	for _, h := range health {
		if _, ok := read[h.Account]; !ok {
			continue
		}
		for _, f := range h.Findings {
			if slices.Contains(elsewhereCodes, f.Code) {
				found[h.Account] = append(found[h.Account], f)
			}
		}
	}
	return found
}

// those are the ones of accounts that are in d, as they are there.
func (d data) those(accounts []client.Account) []client.Account {
	var there []client.Account
	for _, a := range accounts {
		if i := slices.IndexFunc(d.accounts, func(b client.Account) bool { return a.Id == b.Id }); i >= 0 {
			there = append(there, d.accounts[i])
		}
	}
	return there
}

func idsOf(accounts []client.Account) []client.AccountId {
	ids := make([]client.AccountId, len(accounts))
	for i, a := range accounts {
		ids[i] = a.Id
	}
	return ids
}

// errOutdated ends a deploy that would write something nobody has seen.
var errOutdated = errors.New("changed since the review")

// expects is what the keys, the rules and the settings of the accounts put on
// their hosts, and until when: two that are alike lead to the same files.
func (d data) expects(ids []client.AccountId) string {
	accounts := slices.DeleteFunc(slices.Clone(d.accounts), func(a client.Account) bool { return !slices.Contains(ids, a.Id) })
	slices.SortFunc(accounts, func(a, b client.Account) int { return cmp.Compare(a.Id, b.Id) })
	access := client.ResolveAccess(client.AccessData{Keys: d.keys, Rules: d.rules}, accounts, time.Time{}, true)
	var b strings.Builder
	for _, a := range accounts {
		fmt.Fprintf(&b, "%d %q %d %v %s\n", a.Id, a.Address(), a.Serial, a.IsActive, a.Connector)
		for _, field := range a.ConnectorSecret {
			// how the line of the system key is restricted, among others; what
			// is sensitive has no value here
			if !field.Sensitive {
				fmt.Fprintf(&b, "\t%s=%q\n", field.Key, field.Value)
			}
		}
		for _, x := range access[a.Id] {
			fmt.Fprintf(&b, "\t%s %s %q %d\n", x.PublicKey.Algorithm, x.PublicKey.Data, x.PublicKey.Comment, x.ExpiresAt.Unix())
		}
	}
	return b.String()
}

// deploy writes to accounts, which the user has seen the differences of. If
// someone else has changed what goes there since, it shows that first.
func (f *flow) deploy(w *gg.Window, accounts []client.Account) {
	if len(accounts) == 0 {
		return
	}
	seen := f.seen
	op := func(ctx context.Context, ur client.UserRequester, progress chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		now, err := f.fetch(ctx)
		if err != nil {
			return err
		}
		if now.expects(ids) != seen.expects(ids) {
			return errOutdated
		}
		return f.cl.DeployAccounts(ctx, ur, progress, ids...)
	}
	f.start(w, op, accounts, func(w *gg.Window, res run.Result) {
		if errors.Is(res.Err, errOutdated) {
			f.compare(w, accounts)
			f.outdated = true
			return
		}
		f.outdated = false
		f.runErr, f.failed = res.Err, map[client.AccountId]error{}
		for _, a := range accounts {
			switch p := f.last.Accounts[a.Id]; {
			case p != nil && p.Err != nil:
				f.failed[a.Id] = p.Err
			case p != nil && (res.Err == nil || p.Progress >= 1):
				f.deployed[a.Id] = true
			}
		}
		f.load(w)
		f.enter(w, finished)
	})
	f.enter(w, deploying)
}

// atLeast is how long a run is shown: one that is over at once would only
// flash. A variable for the tests.
var atLeast = 700 * time.Millisecond

// shownEnough tells when a run that began then was shown for that long.
var shownEnough = func(began time.Time) <-chan time.Time { return time.After(atLeast - time.Since(began)) }

// start runs op; the results of a run that was given up are dropped.
func (f *flow) start(w *gg.Window, op client.Operation, accounts []client.Account, done func(*gg.Window, run.Result)) {
	f.run++
	current := f.run
	f.targets, f.last, f.cancelled = accounts, client.ProgressAccounts{}, false
	ids := idsOf(accounts)
	slow := func(ctx context.Context, ur client.UserRequester, progress chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		began := time.Now()
		err := op(ctx, ur, progress, ids...)
		select {
		case <-ctx.Done():
		case <-shownEnough(began):
		}
		return err
	}
	f.cancel = run.Background(w, f.text("running"), slow, ids, func(_ *gg.Window, p client.ProgressAccounts) {
		if f.run == current {
			f.last = p
		}
	}, func(w *gg.Window, res run.Result) {
		if f.run == current {
			done(w, res)
		}
	})
}

// stop cancels the run. Reading is given up at once; a deploy ends with the
// hosts it is at, and then tells which are done.
func (f *flow) stop(w *gg.Window) {
	f.cancelled = true
	f.cancel()
	if f.step == comparing {
		f.run++
		f.enter(w, choosing)
	}
}

// Escape goes a step back, and from the first and the last out of the flow. A
// deploy that runs takes a deliberate press.
func (f *flow) Escape(w *gg.Window) {
	switch f.step {
	case choosing, finished:
		f.close(w)
	case comparing:
		f.stop(w)
	case reviewing:
		f.back(w)
	}
}

// back returns to the choice of the accounts.
func (f *flow) back(w *gg.Window) {
	f.giveUp()
	if f.step == finished {
		f.picked = nil
	}
	f.enter(w, choosing)
}

// next goes on from the review. After a verify the hosts are read again as
// the first step of a deploy, so that shows its changes first.
func (f *flow) next(w *gg.Window) {
	if f.keeping || f.again {
		return
	}
	accounts := f.selected()
	if f.kind == Deploy {
		f.deploy(w, accounts)
		return
	}
	f.kind, f.picked, f.all, f.view = Deploy, accounts, false, viewAccounts
	f.compare(w, accounts)
}

// where returns the read accounts that ok holds for.
func (f *flow) where(ok func(client.Account) bool) []client.Account {
	var out []client.Account
	for _, a := range f.read {
		if ok(a) {
			out = append(out, a)
		}
	}
	return out
}

// differing are the read accounts that do not match, unread those whose
// host could not be read.
func (f *flow) differing() []client.Account {
	return f.where(func(a client.Account) bool { d, ok := f.differences[a.Id]; return ok && !d.InSync })
}

func (f *flow) matching() []client.Account {
	return f.where(func(a client.Account) bool { return f.differences[a.Id].InSync })
}

func (f *flow) unread() []client.Account {
	return f.where(func(a client.Account) bool { _, ok := f.differences[a.Id]; return !ok })
}

// selected are the differing accounts to go on with.
func (f *flow) selected() []client.Account {
	return slices.DeleteFunc(f.differing(), func(a client.Account) bool { return f.skipped[a.Id] })
}

// done counts the targets the run is through with.
func (f *flow) done() int {
	n := 0
	for _, a := range f.targets {
		if f.state(a) >= succeeded {
			n++
		}
	}
	return n
}

// state is how far the run is with an account.
type state int

const (
	waiting state = iota
	busy
	succeeded
	broken
)

func (f *flow) state(a client.Account) state {
	p := f.last.Accounts[a.Id]
	switch {
	case p == nil:
		return waiting
	case p.Err != nil && !client.OutOfSync(p.Err):
		return broken
	case p.Progress >= 1:
		return succeeded
	case p.Progress > 0:
		return busy
	}
	if s, ok := p.Status.(interface{ MessageID() string }); ok && s.MessageID() == "client.status.not_started" {
		return waiting
	}
	return busy
}
