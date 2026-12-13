// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package run is the popup that runs a connector operation: progress per
// target, connector questions as popups above it, cancel with esc.
package run

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
)

const runWidth = 80

// Operation runs over accounts, e.g. client.DeployAccounts.
type Operation = func(context.Context, client.UserRequester, chan<- client.ProgressAccounts, ...client.AccountId) error

// Single runs on one target, e.g. client.DecommissionAccount.
type Single = func(context.Context, client.UserRequester, chan<- client.ProgressAccount) error

// Result is how a run ended. Cancelled is only set if the cancel took effect:
// an operation past its point of no return still succeeds.
type Result struct {
	Err       error
	Cancelled bool
}

// target is a line of the popup.
type target struct {
	id   client.AccountId
	name string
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
	last      client.ProgressAccounts
	done      bool
	cancelled bool
	err       error
	cancel    context.CancelFunc
	req       *requester
	listen    func() tea.Cmd
	bar       *widget.ProgressBar
	running   *widget.Buttons
	closing   *widget.Buttons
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

// Open runs op over accounts in a popup; onDone runs once the user closed it.
func Open(c *kit.Ctx, title fmt.Stringer, op Operation, accounts []client.Account, onDone func(Result) tea.Cmd) kit.LayerID {
	targets := make([]target, len(accounts))
	for i, a := range accounts {
		targets[i] = target{a.Id, a.String()}
	}
	return kit.OpenFor(c, newRun(title, op, targets), onDone)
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
	r := newRun(title, multi, []target{{0, name}})
	r.single = true
	return kit.OpenFor(c, r, onDone)
}

func newRun(title fmt.Stringer, op Operation, targets []target) *Run {
	r := &Run{title: title, targets: targets, op: op, bar: widget.NewProgressBar()}
	r.bar.MaxWidth = 0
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

func (r *Run) result() Result { return Result{r.err, r.aborted()} }

// failed counts the targets that ended with an error.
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

func (r *Run) Children() []kit.Component   { return []kit.Component{r.buttons()} }
func (r *Run) FocusedChild() kit.Component { return r.buttons() }

func (r *Run) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	width := min(w, runWidth)
	nameW := 0
	for _, t := range r.targets {
		nameW = max(nameW, ansi.StringWidth(t.name))
	}
	nameW = min(nameW, width/2)

	lines := []string{st.Title.Render(r.Title()), "", c.Render(r.bar, width, 1), ""}
	for _, t := range r.targets {
		name := lipgloss.NewStyle().Width(nameW).Render(ansi.Truncate(t.name, nameW, "…"))
		line, style := r.targetLine(t.id)
		lines = append(lines, style(st).Render(ansi.Truncate(name+"  "+line, width, "…")))
	}
	if s, style := r.summary(); s != "" {
		lines = append(lines, "", style(st).Width(width).Render(s))
	}
	top := lipgloss.JoinVertical(lipgloss.Left, lines...) + "\n"
	return lipgloss.JoinVertical(lipgloss.Left, top, c.RenderAt(r.buttons(), 0, lipgloss.Height(top), width, 1))
}

type styleFn func(st *theme.Styles) lipgloss.Style

func (r *Run) targetLine(id client.AccountId) (string, styleFn) {
	p := r.last.Accounts[id]
	switch {
	case p == nil:
		return "…", muted
	case p.Err != nil:
		return p.Err.Error(), errorStyle
	case r.done && r.err == nil && !r.aborted():
		return i18n.T("deploy.op_success"), success
	case p.Status != nil:
		return p.Status.String(), text
	}
	return "…", muted
}

// summary describes the end of the run, or the cancelling in progress.
func (r *Run) summary() (string, styleFn) {
	failed := r.failed()
	switch {
	case !r.done && r.cancelled:
		return i18n.T("deploy.op_cancelling"), muted
	case !r.done:
		return "", text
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
func text(st *theme.Styles) lipgloss.Style       { return st.Text }
func success(st *theme.Styles) lipgloss.Style    { return st.Success }
func warning(st *theme.Styles) lipgloss.Style    { return st.Warning }
func errorStyle(st *theme.Styles) lipgloss.Style { return st.Error }
