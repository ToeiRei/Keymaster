// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package analytics is the statistics page: where the accounts stand, the
// hosts that stand out, what was deployed and verified over time and what
// there is today. Counts lead to the accounts and keys behind them.
package analytics

import (
	"context"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the page's own controls.
const (
	ReloadID = "analytics_reload"
	// OpenID lists the accounts of the opened host finding.
	OpenID  = "analytics_open"
	BackID  = "analytics_back"
	RetryID = "analytics_retry"
	// the activity: whose, when and what kind
	AccountID = "analytics_account"
	PeriodID  = "analytics_period"
	FromID    = "analytics_from"
	ToID      = "analytics_to"
	KindID    = "analytics_kind"
	// LastID shows the period of the last activity.
	LastID = "analytics_last"
	// FirstDeployID and FirstAccountID are offered while there is nothing.
	FirstDeployID  = "analytics_first_deploy"
	FirstAccountID = "analytics_first_account"
	// AllAccountsID unfolds the whole list of operations per account.
	AllAccountsID = "analytics_all_accounts"
	// AllKeysID goes to the public keys.
	AllKeysID = "analytics_all_keys"
)

// RowID is the ID of row j of section i of [stats.Sections].
func RowID(i, j int) string { return "analytics_row_" + strconv.Itoa(i) + "_" + strconv.Itoa(j) }

// The sections of [stats.Sections].
const (
	secHosts = iota
	secServers
	secSystemKeys
	secUserKeys
	secExpiry
)

// timeNow is the clock, a seam for tests.
var timeNow = time.Now

// data is what one load brings, but the audit log.
type data struct {
	accounts, dirty []client.Account
	health          []client.AccountHealth
	keys            []client.PublicKey
	sections        []stats.Section
}

// Page shows the analysis, or the list behind one of its counts.
type Page struct {
	cl      client.Client
	data    *data
	err     error
	loading bool
	gen     int
	// list is the open list, nil for the analysis
	list kit.Page
	// expanded is the opened host finding
	expanded string

	// the activity shown
	account client.AccountId
	period  string
	kind    string
	// from and to are the own period, fromText and toText its fields
	from, to         time.Time
	fromText, toText string
	allAccounts      bool

	history     insight.History
	histErr     error
	histLoading bool
	histGen     int
}

// *[Page] implements these
var (
	_ kit.Refresher = (*Page)(nil)
	_ kit.Placed    = (*Page)(nil)
	_ kit.Backed    = (*Page)(nil)
)

// New is the analytics page.
func New(cl client.Client) *Page { return &Page{cl: cl, period: periodYear, kind: kindAll} }

// Refresh loads the data again, and the open list.
func (p *Page) Refresh(w *gg.Window) {
	if r, ok := p.list.(kit.Refresher); ok {
		r.Refresh(w)
	}
	p.histErr = nil
	// what is read stays on screen until it is read again
	if p.history.Read > 0 || p.history.Complete {
		from, _ := p.span(timeNow())
		p.readLog(w, insight.History{}, from)
	}
	p.gen++
	gen := p.gen
	p.loading = true
	kit.Load(w, func(ctx context.Context) (data, error) { return load(ctx, p.cl, timeNow()) },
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

func load(ctx context.Context, cl client.Client, now time.Time) (d data, err error) {
	if d.accounts, err = cl.ListAccounts(ctx); err != nil {
		return d, err
	}
	if d.dirty, err = cl.ListAccountsDirty(ctx); err != nil {
		return d, err
	}
	if d.health, err = cl.ListAccountHealth(ctx); err != nil {
		return d, err
	}
	servers, err := cl.ListServers(ctx)
	if err != nil {
		return d, err
	}
	if d.keys, err = cl.ListPublicKeys(ctx); err != nil {
		return d, err
	}
	d.sections = stats.Sections(d.health, servers, d.keys, now)
	return d, nil
}

// Place opens the finding named by the place's key.
func (p *Page) Place(_ *gg.Window, place kit.Place) {
	p.list = nil
	if place.Key != "" {
		p.expanded = place.Key
	}
}

// Actions is the reload button beside the title.
func (p *Page) Actions(w *gg.Window) []gg.View {
	if p.list != nil {
		return nil
	}
	s := stage.New(w)
	return []gg.View{s.Button(stage.Button{ID: ReloadID, Label: i18n.T("crud.reload"), Icon: stage.IconReload, Busy: p.loading && p.data != nil, Do: p.Refresh})}
}

// Header is the way back and the title of the open list.
func (p *Page) Header(w *gg.Window) gg.View {
	l, ok := p.list.(interface {
		head() (string, func(*gg.Window))
	})
	if !ok {
		return nil
	}
	title, back := l.head()
	s := stage.New(w)
	return gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: []gg.View{
		s.Button(stage.Button{ID: BackID, Label: i18n.T("gui.back"), Do: back}),
		s.Text(title, s.Colors.Text, stage.SizeTitle, true),
	}}))
}

// gap is between the parts of the page, within between those of a section.
const (
	gap    = 24
	within = 12
)

// View is the open list, or the analysis.
func (p *Page) View(w *gg.Window) gg.View {
	if p.list != nil {
		return p.list.View(w)
	}
	if p.data == nil && p.err == nil && !p.loading {
		p.Refresh(w)
	}
	s, width := stage.New(w), kit.Room(w)
	var content []gg.View
	if p.err != nil {
		content = append(content, s.Banner(width, stage.ToneBad, stage.IconWarn, i18n.T("analytics.error_title"), p.err.Error(),
			s.Button(stage.Button{ID: RetryID, Label: i18n.T("gui.flow.retry"), Icon: stage.IconReload, Busy: p.loading, Do: p.Refresh})))
	}
	switch d := p.data; {
	case d == nil && p.err == nil:
		content = append(content, skeleton(s, width))
	case d == nil:
	case len(d.accounts) == 0:
		content = append(content, noAccounts(s, width))
		if len(d.keys) > 0 {
			content = append(content, p.inventory(s, width, d))
		}
	default:
		states := insight.Classify(d.accounts, d.dirty, d.health)
		content = append(content, insight.StateBar(s, width, insight.CountStates(d.accounts, states)),
			p.hosts(s, width, d), p.activity(w, s, width, d), p.inventory(s, width, d))
	}
	return kit.PageScroll(w, "analytics_scroll", stage.Column(width, gap, content...))
}

// skeleton holds the places of the cards while they load.
func skeleton(s *stage.Stage, width float32) gg.View {
	box := func(height float32) gg.View {
		c := s.Card(width, s.Centered(i18n.T("crud.loading", i18n.T("menu.analytics")), s.Muted, stage.SizeText, false, width-32))
		c.Height, c.Sizing, c.HAlign, c.VAlign = height, gg.FixedFixed, gg.HAlignCenter, gg.VAlignMiddle
		return gg.Column(c)
	}
	return stage.Column(width, gap, box(124), box(260))
}

func noAccounts(s *stage.Stage, width float32) gg.View {
	c := s.Card(width, s.Empty(width-2, insight.ActivityPicture(s), i18n.T("dashboard.empty_title"), i18n.T("analytics.empty_text"),
		s.Button(stage.Button{ID: FirstAccountID, Label: i18n.T("dashboard.empty_account"), Kind: stage.Primary, Icon: stage.IconPlus,
			Do: func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "accounts", New: true}) }})))
	c.Padding = gg.PadVH(24, 0)
	return gg.Column(c)
}

// card is a box of the page with its usual room.
func card(s *stage.Stage, width float32, views ...gg.View) gg.View {
	c := s.Card(width, views...)
	c.Padding, c.Spacing = gg.PadAll(16), gg.SpacingPx(within)
	return gg.Column(c)
}
