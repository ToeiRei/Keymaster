// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package dashboard is the start page: the state of the accounts, what needs
// attention with the action for it, and recent activity.
package dashboard

import (
	"context"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the page's own controls. A thing to do has the ID "todo_" and its
// kind, its button the same with "_open".
const (
	ReloadID     = "dashboard_reload"
	AddID        = "dashboard_add"
	AddAccountID = "dashboard_add_account"
	AddKeyID     = "dashboard_add_key"
	AddRuleID    = "dashboard_add_rule"
	DeployID     = "dashboard_deploy"
	VerifyID     = "dashboard_verify"
	AuditID      = "dashboard_audit"
	RetryID      = "dashboard_retry"
	// FirstAccountID and FirstKeyID are the buttons of the empty database.
	FirstAccountID = "dashboard_first_account"
	FirstKeyID     = "dashboard_first_key"
)

// timeNow is the clock, a seam for tests.
var timeNow = time.Now

// weeks the activity chart shows, and entries the recent activity.
const (
	weeks  = 6
	recent = 5
	// more are read, as some are left out of the short list
	recentRead = 25
)

// data is what one load brings.
type data struct {
	accounts, dirty []client.Account
	health          []client.AccountHealth
	keys            []client.PublicKey
	logs            []client.AuditLog
	history         insight.History
	format          auditdisplay.Formatter
}

// Page is the dashboard.
type Page struct {
	// greeted is set once it is known whether there are accounts
	greeted bool

	cl       client.Client
	activity func() client.AuditFilter
	data     *data
	err      error
	loading  bool
	gen      int
}

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

// New shows the recent activity that activity selects.
func New(cl client.Client, activity func() client.AuditFilter) *Page {
	return &Page{cl: cl, activity: activity}
}

// Refresh loads the data again.
func (p *Page) Refresh(w *gg.Window) {
	p.gen++
	gen := p.gen
	p.loading = true
	filter, from := p.activity(), insight.Monday(timeNow()).AddDate(0, 0, -7*(weeks-1))
	kit.Load(w, func(ctx context.Context) (data, error) { return load(ctx, p.cl, filter, from) },
		func(_ *gg.Window, d data, err error) {
			if gen != p.gen {
				return
			}
			p.loading, p.err = false, err
			if err == nil {
				p.data = &d
			}
		})
}

func load(ctx context.Context, cl client.Client, filter client.AuditFilter, from time.Time) (d data, err error) {
	if d.accounts, err = cl.ListAccounts(ctx); err != nil {
		return d, err
	}
	if d.dirty, err = cl.ListAccountsDirty(ctx); err != nil {
		return d, err
	}
	if d.health, err = cl.ListAccountHealth(ctx); err != nil {
		return d, err
	}
	if d.keys, err = cl.ListPublicKeys(ctx); err != nil {
		return d, err
	}
	if d.logs, err = client.ListFilteredAuditLogs(ctx, cl, filter, 0, recentRead); err != nil {
		return d, err
	}
	if d.history, err = insight.ReadHistory(ctx, cl, insight.History{}, from); err != nil {
		return d, err
	}
	d.format = auditdisplay.New(d.accounts, d.keys)
	return d, nil
}

// Actions are the reload button and the menu to add something.
func (p *Page) Actions(w *gg.Window) []gg.View {
	s := stage.New(w)
	add := func(page string) func(*gg.Window) {
		return func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: page, New: true}) }
	}
	return []gg.View{
		kit.SymbolButton(ReloadID, stage.IconReload, i18n.T("crud.reload"), p.Refresh, kit.Shortcut(kit.Reload), kit.Spinning(p.loading && p.data != nil)),
		s.MenuButton(stage.Button{ID: AddID, Label: i18n.T("gui.dashboard.add"), Icon: stage.IconPlus}, []stage.Item{
			{ID: AddAccountID, Icon: stage.IconAccount, Label: i18n.T("gui.dashboard.add_account"), Do: add("accounts")},
			{ID: AddKeyID, Icon: stage.IconKey, Label: i18n.T("gui.dashboard.add_key"), Do: add("publickeys")},
			{ID: AddRuleID, Icon: stage.IconRule, Label: i18n.T("gui.dashboard.add_rule"), Do: add("rules")},
		}),
	}
}

// gap is between the parts of the page.
const gap = 16

// View is the states of the accounts, what needs doing and the activity.
func (p *Page) View(w *gg.Window) gg.View {
	if p.data == nil && p.err == nil && !p.loading {
		p.Refresh(w)
	}
	s, width := stage.New(w), kit.Room(w)
	var content []gg.View
	if p.err != nil {
		content = append(content, s.Banner(width, stage.ToneBad, stage.IconWarn, i18n.T("dashboard.error_title"), p.err.Error(),
			s.Button(stage.Button{ID: RetryID, Label: i18n.T("gui.flow.retry"), Icon: stage.IconReload, Busy: p.loading, Do: p.Refresh})))
	}
	if p.data != nil && !p.greeted {
		p.greeted = true
		if len(p.data.accounts) == 0 {
			// the accounts welcome new users with the setup
			w.QueueCommand(func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "accounts"}) })
		}
	}
	switch d := p.data; {
	case d == nil && p.err == nil:
		content = append(content, skeleton(s, width))
	case d == nil:
	case len(d.accounts) == 0:
		content = append(content, emptyDatabase(s, width, len(d.keys)))
	default:
		states := insight.Classify(d.accounts, d.dirty, d.health)
		content = append(content, insight.StateBar(s, width, insight.CountStates(d.accounts, states)))
		content = append(content, gg.Column(p.todoList(s, width, d)))
		content = append(content, p.cards(s, width, d))
	}
	return kit.PageScroll(w, "dashboard_scroll", content...)
}

// skeleton holds the places of the cards while they load.
func skeleton(s *stage.Stage, width float32) gg.View {
	box := func(height float32, content ...gg.View) gg.View {
		c := s.Card(width, content...)
		c.Height, c.Sizing, c.HAlign, c.VAlign = height, gg.FixedFixed, gg.HAlignCenter, gg.VAlignMiddle
		return gg.Column(c)
	}
	return stage.Column(width, gap, box(124), box(260, s.Loading("dashboard_loading", i18n.T("crud.loading", i18n.T("menu.dashboard")), width-32)))
}

func emptyDatabase(s *stage.Stage, width float32, keys int) gg.View {
	goNew := func(page string) func(*gg.Window) {
		return func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: page, New: true}) }
	}
	c := s.Card(width, s.Empty(width-2, insight.AccountsPicture(s), i18n.T("gui.dashboard.empty_title"), i18n.T("gui.dashboard.empty_text"),
		s.Button(stage.Button{ID: FirstAccountID, Label: i18n.T("gui.dashboard.empty_account"), Kind: stage.Primary, Icon: stage.IconPlus, Do: goNew("accounts")}),
		s.Button(stage.Button{ID: FirstKeyID, Label: i18n.T("gui.dashboard.empty_key"), Icon: stage.IconKey, Do: goNew("publickeys")})))
	c.Padding = gg.PadVH(24, 0)
	views := []gg.View{gg.Column(c)}
	if keys > 0 {
		views = append(views, stage.Row(width, 0, stage.Gap(), s.Text(insight.Count("gui.dashboard.keys", keys), s.Muted, stage.SizeSmall, false), stage.Gap()))
	}
	return stage.Column(width, 8, views...)
}

// verify opens the flow to check hosts.
func (p *Page) verify(w *gg.Window) { deploy.Open(w, deploy.Verify, p.cl, p.Refresh) }
