// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package run is the popup that runs a connector operation: progress per
// target in a scrolling table, connector questions as popups above it,
// cancel with esc.
package run

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
)

const runWidth = 80

// Operation runs over accounts, e.g. client.DeployAccounts.
type Operation = func(context.Context, client.UserRequester, chan<- client.ProgressAccounts, ...client.AccountId) error

// Single runs on one target, e.g. client.DecommissionAccount.
type Single = func(context.Context, client.UserRequester, chan<- client.ProgressAccount) error

// Result is how a run ended. Cancelled is only set if the cancel took effect:
// an operation past its point of no return still succeeds. Failed are the
// accounts that ended with an error.
type Result struct {
	Err       error
	Cancelled bool
	Failed    []client.AccountId
}

// target is a row of the popup.
type target struct {
	id    client.AccountId
	name  string
	group widget.GroupKey
}

type (
	progressed struct{ p client.ProgressAccounts }
	asked      struct{ req request }
	finished   struct{ err error }
)

// Run runs an operation and shows the progress per target. Connector
// questions open popups above it; esc cancels the run.
type Run struct {
	title   fmt.Stringer
	targets []target
	op      Operation
	// single closes the popup as soon as the run ends
	single    bool
	group     func(client.Account) widget.GroupKey
	order     func(a, b client.Account) int
	last      client.ProgressAccounts
	done      bool
	cancelled bool
	err       error
	cancel    context.CancelFunc
	req       *requester
	listen    func() tea.Cmd
	bar       *widget.ProgressBar
	table     *widget.Table[target]
	running   *widget.Buttons
	closing   *widget.Buttons
	// onButtons has the focus on the buttons instead of the table
	onButtons bool
}

// [Run] implements [kit.Component]
var _ kit.Component = (*Run)(nil)

// [Run] implements [kit.Container]
var _ kit.Container = (*Run)(nil)

// [Run] implements [kit.Handler]
var _ kit.Handler = (*Run)(nil)

// [Run] implements [kit.Mounter]
var _ kit.Mounter = (*Run)(nil)

// [Run] implements [kit.Unmounter]
var _ kit.Unmounter = (*Run)(nil)

// [Run] implements [kit.Titled]
var _ kit.Titled = (*Run)(nil)

// [Run] implements [kit.Keyed]
var _ kit.Keyed = (*Run)(nil)

// Option changes how [Open] shows the targets.
type Option func(*Run)

// ByDirty groups the targets by whether they had pending changes before
// the run, those with changes first.
func ByDirty(dirty func(client.AccountId) bool) Option {
	return func(r *Run) {
		r.group = func(a client.Account) widget.GroupKey {
			if dirty(a.Id) {
				return widget.GroupKey{"dirty", i18n.Text("run.group_dirty"), ""}
			}
			return widget.GroupKey{"clean", i18n.Text("run.group_clean"), ""}
		}
		r.order = func(a, b client.Account) int {
			return widget.CompareBool(func(a client.Account) bool { return !dirty(a.Id) })(a, b)
		}
	}
}

// Open runs op over accounts in a popup; onDone runs once the user closed it.
func Open(c *kit.Ctx, title fmt.Stringer, op Operation, accounts []client.Account, onDone func(Result) tea.Cmd, opts ...Option) kit.LayerID {
	var r Run
	for _, o := range opts {
		o(&r)
	}
	if r.order != nil {
		accounts = slices.SortedStableFunc(slices.Values(accounts), r.order)
	}
	targets := make([]target, len(accounts))
	for i, a := range accounts {
		targets[i] = target{a.Id, a.String(), widget.GroupKey{}}
		if r.group != nil {
			targets[i].group = r.group(a)
		}
	}
	run := newRun(title, op, targets)
	if r.group != nil {
		run.group = r.group
		run.table.Groups(func(t target) []widget.GroupKey { return []widget.GroupKey{t.group} })
		run.table.SetItems(targets)
		// on the first target, not its group: enter then shows its error
		run.table.SetCursor(0)
	}
	return kit.OpenFor(c, run, onDone)
}

// Each turns an operation on one account, e.g. client.RotateAccountKey, into
// one over many: the accounts run one after another, a failed one does not
// stop the others, cancelling does.
func Each(op func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error) Operation {
	return func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		state := make(map[client.AccountId]client.ProgressAccountWithError, len(ids))
		for _, id := range ids {
			state[id] = client.ProgressAccountWithError{}
		}
		send := func() {
			snap := make(map[client.AccountId]*client.ProgressAccountWithError, len(state))
			for id, p := range maps.All(state) {
				snap[id] = &p
			}
			select {
			case pc <- client.ProgressAccounts{Accounts: snap}:
			case <-ctx.Done():
			}
		}
		send()
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return err
			}
			one := make(chan client.ProgressAccount)
			forwarded := make(chan struct{})
			go func() {
				defer close(forwarded)
				for p := range one {
					state[id] = client.ProgressAccountWithError{ProgressAccount: p}
					send()
				}
			}()
			err := op(ctx, ur, one, id)
			close(one)
			<-forwarded
			p := state[id]
			p.Err, p.Progress = err, 1
			state[id] = p
			send()
		}
		// a cancel during the last account must not read as success
		return ctx.Err()
	}
}

// OpenSingle runs op on the target called name in a popup that closes when
// the run ends; onDone then decides what follows.
func OpenSingle(c *kit.Ctx, title fmt.Stringer, name string, op Single, onDone func(Result) tea.Cmd) kit.LayerID {
	multi := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccounts, _ ...client.AccountId) error {
		one := make(chan client.ProgressAccount)
		forwarded := make(chan struct{})
		go func() {
			defer close(forwarded)
			for p := range one {
				pc <- client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{0: {p, nil}}}
			}
		}()
		err := op(ctx, ur, one)
		close(one)
		<-forwarded
		return err
	}
	r := newRun(title, multi, []target{{0, name, widget.GroupKey{}}})
	r.single = true
	return kit.OpenFor(c, r, onDone)
}

func newRun(title fmt.Stringer, op Operation, targets []target) *Run {
	r := &Run{title: title, targets: targets, op: op, bar: widget.NewProgressBar()}
	r.bar.MaxWidth = 0
	nameW := lipgloss.Width(i18n.T("run.col_account"))
	for _, t := range targets {
		nameW = max(nameW, lipgloss.Width(t.name))
	}
	r.table = widget.NewTable(
		widget.Column[target]{i18n.Text("run.col_account"), layout.Fixed(min(nameW, runWidth/2) + 1), func(t target) string { return t.name }, nil, nil},
		widget.Column[target]{i18n.Text("run.col_status"), layout.Flex(1), r.status, nil, nil},
	).ID(func(t target) string { return fmt.Sprint(t.id) }).OnActivate(r.details).ActivateKey(keys.Details())
	r.table.SetItems(targets)
	r.running = widget.NewButtons(widget.Button{
		Label: i18n.Text("crud.btn_cancel"),
		Keys:  []key.Binding{keys.Cancel()},
		Press: func(*kit.Ctx) tea.Cmd { r.stop(); return nil },
	})
	r.closing = widget.NewButtons(widget.Button{
		Label:        i18n.Text("popup.ok"),
		Keys:         []key.Binding{keys.Close()},
		ClickOutside: true,
		Press:        func(c *kit.Ctx) tea.Cmd { c.Resolve(r.result()); return nil },
	})
	return r
}

func (r *Run) Title() string { return r.title.String() }

func (r *Run) result() Result { return Result{r.err, r.aborted(), r.failedIDs()} }

// failedIDs are the targets that ended with an error, by id; a target
// stopped by a cancel did not fail.
func (r *Run) failedIDs() []client.AccountId {
	var ids []client.AccountId
	for id, p := range r.last.Accounts {
		if p != nil && p.Err != nil && !errors.Is(p.Err, context.Canceled) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// failed counts the targets that ended with an error, a cancel included.
func (r *Run) failed() int {
	n := 0
	for _, p := range r.last.Accounts {
		if p != nil && p.Err != nil {
			n++
		}
	}
	return n
}

// aborted reports whether cancelling kept the run from completing.
func (r *Run) aborted() bool {
	return errors.Is(r.err, context.Canceled) || r.cancelled && (r.err != nil || r.failed() > 0)
}

func (r *Run) Mount(c *kit.Ctx) tea.Cmd {
	ctx, cancel := context.WithCancel(c.Context())
	r.cancel = cancel
	r.req = newRequester(ctx)
	ids := make([]client.AccountId, len(r.targets))
	for i, t := range r.targets {
		ids[i] = t.id
	}

	// The operation's error is read after pc closed, which orders the access.
	pc := make(chan client.ProgressAccounts)
	var opErr error
	start := c.Go(func(context.Context) tea.Msg {
		opErr = r.op(ctx, r.req, pc, ids...)
		close(pc)
		return nil
	})
	r.listen = func() tea.Cmd {
		return c.Go(func(context.Context) tea.Msg {
			select {
			case p, ok := <-pc:
				if !ok {
					return finished{opErr}
				}
				return progressed{p}
			case req := <-r.req.requests:
				return asked{req}
			}
		})
	}
	return tea.Batch(start, r.listen())
}

func (r *Run) Unmount(*kit.Ctx) {
	if r.cancel != nil {
		r.cancel()
	}
}

func (r *Run) stop() {
	r.cancelled = true
	r.cancel()
}

func (r *Run) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case progressed:
		r.last = msg.p
		if len(msg.p.Accounts) > 0 {
			r.bar.Percent = msg.p.Progress()
		}
		return r.listen()
	case asked:
		r.ask(c, msg.req)
		return r.listen()
	case finished:
		r.done, r.err = true, msg.err
		r.cancel()
		// with nothing to look into, enter closes
		r.onButtons = r.err == nil && r.failed() == 0
		if r.single {
			c.Resolve(r.result())
		}
	}
	return nil
}

// ask opens a popup for a connector question; cancelling it aborts the
// connector's step with the sentinel reply.
func (r *Run) ask(c *kit.Ctx, req request) {
	reply := func(v any) tea.Cmd { return func() tea.Msg { r.req.reply(v); return nil } }
	if req.choices != nil {
		choices := make([]choice.Choice, 0, len(req.choices)+1)
		for i, label := range req.choices {
			choices = append(choices, choice.Choice{Label: label, Do: func() tea.Cmd { return reply(i) }})
		}
		choices = append(choices, choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, Do: func() tea.Cmd { return reply(-1) }})
		choice.Open(c, cmp.Or[fmt.Stringer](req.prompt, i18n.Text("deploy.op_connector_choice")), choices...)
		return
	}
	type answer struct {
		Text string `form:"answer"`
	}
	f := form.New[answer](
		form.NewText("answer", req.prompt),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("deploy.op_submit"), form.Do(form.Submit), keys.Save()),
		).Right(),
	).Compact().
		WindowTitle(r.title).
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return reply("") }).
		OnSubmit(func(c *kit.Ctx, a answer, err error) tea.Cmd { c.Close(); return reply(a.Text) })
	c.Open(f)
}

func (r *Run) buttons() *widget.Buttons {
	if r.done {
		return r.closing
	}
	return r.running
}

func (r *Run) Children() []kit.Component { return []kit.Component{r.table, r.buttons()} }

func (r *Run) FocusedChild() kit.Component {
	if r.onButtons {
		return r.buttons()
	}
	return r.table
}

// Bindings switch between table and buttons, cancel the run, and close the
// popup once it ended; the table keeps the arrows and enter.
func (r *Run) Bindings(*kit.Ctx) []kit.Binding {
	toggle := func(*kit.Ctx) tea.Cmd { r.onButtons = !r.onButtons; return nil }
	bs := []kit.Binding{{Key: keys.Next(), Do: toggle}, {Key: keys.Prev(), Do: toggle}}
	if !r.done {
		return append(bs, kit.Binding{Key: keys.Cancel(), Do: func(*kit.Ctx) tea.Cmd { r.stop(); return nil }})
	}
	return append(bs, kit.Binding{Key: keys.Close(), Do: func(c *kit.Ctx) tea.Cmd { c.Resolve(r.result()); return nil }, ClickOutside: true})
}

// details shows the full error of a failed target.
func (r *Run) details(c *kit.Ctx, ts []target) tea.Cmd {
	if len(ts) == 1 {
		if p := r.last.Accounts[ts[0].id]; p != nil && p.Err != nil {
			message.Open(c, message.Error, i18n.RawText(ts[0].name+": "+p.Err.Error()), nil)
		}
	}
	return nil
}

// tableHeight is what the table needs: a header, the groups and the targets.
func (r *Run) tableHeight() int {
	groups := map[string]bool{}
	if r.group != nil {
		for _, t := range r.targets {
			groups[t.group.Key] = true
		}
	}
	return 1 + len(groups) + len(r.targets)
}

func (r *Run) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	width := min(w, runWidth)
	head := lipgloss.JoinVertical(lipgloss.Left, st.Title.Render(r.Title()), "", c.Render(r.bar, width, 1), "")
	var foot []string
	if s, style := r.summary(); s != "" {
		foot = append(foot, "", style(st).Width(width).Render(s))
	}
	foot = append(foot, "")
	footH := lipgloss.Height(lipgloss.JoinVertical(lipgloss.Left, foot...)) + 1
	headH := lipgloss.Height(head)
	tableH := max(1, min(r.tableHeight(), h-headH-footH))
	table := c.RenderAt(r.table, 0, headH, width, tableH)
	top := lipgloss.JoinVertical(lipgloss.Left, append([]string{head, table}, foot...)...)
	return lipgloss.JoinVertical(lipgloss.Left, top, c.RenderAt(r.buttons(), 0, lipgloss.Height(top), width, 1))
}

// status is the status column of t: a mark and the state or error.
func (r *Run) status(t target) string {
	p := r.last.Accounts[t.id]
	switch {
	case p == nil:
		return "…"
	case p.Err != nil:
		return "✗ " + p.Err.Error()
	case r.done && r.err == nil && !r.aborted():
		return "✓ " + i18n.T("deploy.op_success")
	case p.Status != nil:
		return p.Status.String()
	}
	return "…"
}

type styleFn func(st *theme.Styles) lipgloss.Style

// summary describes the end of the run, or the cancelling in progress.
func (r *Run) summary() (string, styleFn) {
	failed := r.failed()
	switch {
	case !r.done && r.cancelled:
		return i18n.T("deploy.op_cancelling"), muted
	case !r.done:
		return "", muted
	case r.aborted():
		return i18n.T("deploy.op_cancelled"), warning
	case r.err != nil:
		return i18n.T("deploy.op_failed", r.err), errorStyle
	case failed > 0:
		return i18n.T("deploy.op_some_failed", failed, len(r.targets)), errorStyle
	}
	return i18n.T("deploy.op_all_succeeded", len(r.targets)), success
}

func muted(st *theme.Styles) lipgloss.Style      { return st.Muted }
func success(st *theme.Styles) lipgloss.Style    { return st.Success }
func warning(st *theme.Styles) lipgloss.Style    { return st.Warning }
func errorStyle(st *theme.Styles) lipgloss.Style { return st.Error }
