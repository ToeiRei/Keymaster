// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package deploy holds the deploy and verify pages: pick the accounts, then
// watch the run in a popup.
package deploy

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/run"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

// Kind is what a run does to the accounts.
type Kind int

const (
	Deploy Kind = iota
	Verify
)

func (k Kind) title() string {
	if k == Verify {
		return "menu.verify"
	}
	return "menu.deploy"
}

func (k Kind) scopeLabel() string {
	if k == Verify {
		return "deploy.scope_label_verify"
	}
	return "deploy.scope_label_deploy"
}

func (k Kind) runTitle() string {
	if k == Verify {
		return "deploy.op_title_verify"
	}
	return "deploy.op_title_deploy"
}

func (k Kind) op(cl client.Client) run.Operation {
	if k == Verify {
		return cl.VerifyAccounts
	}
	return cl.DeployAccounts
}

// Scopes of a run.
const (
	ScopeDirty = "dirty"
	ScopeAll   = "all"
)

type start struct {
	Scope string   `form:"scope"`
	Tags  []string `form:"tags"`
}

type loaded struct {
	all, dirty []client.Account
	tags       []client.Tag
	err        error
}

// Page asks which accounts to run on and starts the run.
type Page struct {
	kind    Kind
	client  client.Client
	form    *form.Form[start]
	meta    tags.Meta
	all     []client.Account
	dirty   []client.Account
	loading bool
	err     error
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Handler]
var _ kit.Handler = (*Page)(nil)

// [Page] implements [kit.Mounter]
var _ kit.Mounter = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

func New(kind Kind, cl client.Client) *Page {
	p := &Page{kind: kind, client: cl}
	label := func(scope string) string { return i18n.T("deploy.scope_" + scope) }
	p.form = form.New[start](
		form.NewRadio("scope", i18n.Text(kind.scopeLabel()), []string{ScopeDirty, ScopeAll}, label),
		tags.Field("tags", &p.meta).Hint(i18n.Text("deploy.tags_hint")).
			Unmatched(func(string) string { return i18n.T("tags.form.unknown") }),
		form.Row(form.NewButton(i18n.Text("deploy.start"), form.Do(form.Submit))).Left(),
	).
		SetInitial(start{ScopeDirty, nil}).
		Compact().
		OnSubmit(p.start)
	return p
}

func (p *Page) Title() string { return i18n.T(p.kind.title()) }

func (p *Page) Mount(c *kit.Ctx) tea.Cmd { return p.load(c) }

func (p *Page) load(c *kit.Ctx) tea.Cmd {
	p.loading = true
	return c.Go(func(ctx context.Context) tea.Msg {
		all, err := p.client.ListAccounts(ctx)
		if err != nil {
			return loaded{nil, nil, nil, err}
		}
		dirty, err := p.client.ListAccountsDirty(ctx)
		if err != nil {
			return loaded{nil, nil, nil, err}
		}
		tagList, err := p.client.ListTags(ctx)
		return loaded{all, dirty, tagList, err}
	})
}

func (p *Page) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(loaded); ok {
		p.loading, p.err = false, msg.err
		p.all, p.dirty = msg.all, msg.dirty
		p.meta.Set(msg.tags)
	}
	return nil
}

// selected are the accounts of the chosen scope that have all the chosen
// tags.
func (p *Page) selected() []client.Account {
	data, _ := p.form.Get()
	accounts := p.dirty
	if data.Scope == ScopeAll {
		accounts = p.all
	}
	if len(data.Tags) == 0 {
		return accounts
	}
	var tagged []client.Account
	for _, a := range accounts {
		if client.HasTags(a.Tags, data.Tags) {
			tagged = append(tagged, a)
		}
	}
	return tagged
}

func (p *Page) start(c *kit.Ctx, data start, err error) tea.Cmd {
	if err != nil || p.loading || p.err != nil {
		return nil
	}
	accounts := p.selected()
	if len(accounts) == 0 {
		if len(data.Tags) > 0 {
			message.Open(c, message.Info, i18n.Text("deploy.op_no_accounts_tagged"), nil)
			return nil
		}
		message.Open(c, message.Info, i18n.Text("deploy.op_no_accounts_"+data.Scope), nil)
		return nil
	}
	dirty := make(map[client.AccountId]bool, len(p.dirty))
	for _, a := range p.dirty {
		dirty[a.Id] = true
	}
	Run(c, p.kind, p.client, accounts, func(id client.AccountId) bool { return dirty[id] }, func() tea.Cmd { return p.load(c) })
	return nil
}

// Run deploys to or verifies accounts in a progress popup, grouped by dirty,
// their state before the run. When it is closed the dashboard reloads and
// onDone runs.
func Run(c *kit.Ctx, kind Kind, cl client.Client, accounts []client.Account, dirty func(client.AccountId) bool, onDone func() tea.Cmd) {
	run.Open(c, i18n.Text(kind.runTitle()), kind.op(cl), accounts, func(run.Result) tea.Cmd {
		return tea.Batch(onDone(), c.Emit(dashboard.Reload{}))
	}, run.ByDirty(dirty))
}

func (p *Page) Children() []kit.Component   { return []kit.Component{p.form} }
func (p *Page) FocusedChild() kit.Component { return p.form }

// info is the line below the form: how many accounts the run would cover.
func (p *Page) info(c *kit.Ctx) string {
	st := c.Theme()
	switch {
	case p.err != nil:
		return st.Error.Render(i18n.T("deploy.op_list_accounts_failed", p.err))
	case p.loading && p.all == nil:
		return st.Muted.Render(i18n.T("crud.loading", i18n.T("menu.accounts")))
	}
	return st.Muted.Render(i18n.T("deploy.affected", len(p.selected())))
}

// Render puts the form at the top, the info line below it.
func (p *Page) Render(c *kit.Ctx, w, h int) string {
	fh := lipgloss.Height(c.Render(p.form, w, h))
	return lipgloss.JoinVertical(lipgloss.Left, c.RenderAt(p.form, 0, 0, w, fh), "", p.info(c))
}
