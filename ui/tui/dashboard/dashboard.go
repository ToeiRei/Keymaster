// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package dashboard shows what needs attention, the deployment state, the
// inventory, the SSH servers and recent activity as tiles. It takes no keys,
// so it is never focused; its owner reloads it with the [Reload] event.
package dashboard

import (
	"context"
	"slices"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/auditdisplay"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// Data is what the dashboard shows.
type Data struct {
	Accounts, ActiveAccounts            int
	PublicKeys, AllAccountsKeys         int
	ExpiredKeys, ExpiringKeys, WeakKeys int
	UpToDate, Outdated                  int
	// Findings count the accounts per finding, most serious first.
	Findings []Count
	// Releases are the known server releases, most accounts first;
	// UnknownServers counts the accounts whose server is not known.
	Releases       []Release
	UnknownServers int
	AuditLogs      []client.AuditLog
	Formatter      auditdisplay.Formatter
}

// Count is how many accounts have a finding.
type Count struct {
	Code string
	N    int
}

// Release is how many accounts run a server release.
type Release struct {
	Name, Version string
	Unusual       bool
	Accounts      int
}

// Reload asks every mounted dashboard to reload, e.g. after a deploy.
type Reload struct{}

type loaded struct {
	data Data
	err  error
}

type Dashboard struct {
	client   client.Client
	activity func() client.AuditFilter
	data     *Data
	err      error
	loading  bool
	spinner  *widget.Spinner
}

// [Dashboard] implements [kit.Component]
var _ kit.Component = (*Dashboard)(nil)

// [Dashboard] implements [kit.Container]
var _ kit.Container = (*Dashboard)(nil)

// [Dashboard] implements [kit.Handler]
var _ kit.Handler = (*Dashboard)(nil)

// [Dashboard] implements [kit.Mounter]
var _ kit.Mounter = (*Dashboard)(nil)

// [Dashboard] implements [kit.Titled]
var _ kit.Titled = (*Dashboard)(nil)

// New shows the recent activity that activity selects.
func New(c client.Client, activity func() client.AuditFilter) *Dashboard {
	return &Dashboard{client: c, activity: activity, spinner: widget.NewSpinner(spinner.Points)}
}

func (d *Dashboard) Title() string { return i18n.T("menu.dashboard") }

func (d *Dashboard) Mount(c *kit.Ctx) tea.Cmd { return d.reload(c) }

func (d *Dashboard) reload(c *kit.Ctx) tea.Cmd {
	if d.loading {
		return nil
	}
	d.loading = true
	return c.Go(func(ctx context.Context) tea.Msg {
		data, err := Load(ctx, d.client, d.activity())
		return loaded{data, err}
	})
}

func (d *Dashboard) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loaded:
		d.loading = false
		d.err = msg.err
		if msg.err == nil {
			d.data = &msg.data
		}
	case Reload:
		return d.reload(c)
	}
	return nil
}

func (d *Dashboard) Children() []kit.Component {
	if d.loading {
		return []kit.Component{d.spinner}
	}
	return nil
}

func (d *Dashboard) FocusedChild() kit.Component { return nil }

// Load gathers the dashboard data with the recent activity filter selects.
func Load(ctx context.Context, c client.Client, filter client.AuditFilter) (Data, error) {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return Data{}, err
	}
	publicKeys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return Data{}, err
	}
	dirty, err := c.ListAccountsDirty(ctx)
	if err != nil {
		return Data{}, err
	}
	rules, err := c.ListRules(ctx, false)
	if err != nil {
		return Data{}, err
	}
	logs, err := client.ListFilteredAuditLogs(ctx, c, filter, 0, 25)
	if err != nil {
		return Data{}, err
	}
	servers, err := c.ListServers(ctx)
	if err != nil {
		return Data{}, err
	}
	health, err := c.ListAccountHealth(ctx)
	if err != nil {
		return Data{}, err
	}

	d := Data{
		Accounts:   len(accounts),
		PublicKeys: len(publicKeys),
		UpToDate:   len(accounts) - len(dirty),
		Outdated:   len(dirty),
		AuditLogs:  logs,
		Formatter:  auditdisplay.New(accounts, publicKeys),
	}
	for _, a := range accounts {
		if a.IsActive {
			d.ActiveAccounts++
		}
	}
	now := time.Now()
	for _, k := range publicKeys {
		if ruleset.AllAccounts(rules, k, now) {
			d.AllAccountsKeys++
		}
		switch client.KeyExpiry(k, now) {
		case client.ExpiryPast:
			d.ExpiredKeys++
		case client.ExpirySoon:
			d.ExpiringKeys++
		}
		if client.WeakKey(k) {
			d.WeakKeys++
		}
	}
	for _, s := range servers {
		if s.Name == "" {
			d.UnknownServers += len(s.Accounts)
			continue
		}
		d.Releases = append(d.Releases, Release{s.Name, s.Version, s.Unusual, len(s.Accounts)})
	}
	d.Findings = countFindings(health)
	return d, nil
}

// countFindings counts the accounts per finding, ordered as
// client.FindingCodes.
func countFindings(health []client.AccountHealth) []Count {
	n := map[string]int{}
	for _, h := range health {
		for _, f := range h.Findings {
			n[f.Code]++
		}
	}
	var counts []Count
	for _, code := range client.FindingCodes {
		if n[code] > 0 {
			counts = append(counts, Count{code, n[code]})
		}
	}
	return counts
}

func (d *Dashboard) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	if d.err != nil {
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Error.Render(i18n.T("dashboard.error_title")),
			"",
			st.Muted.Width(w).Render(d.err.Error()),
		)
	}
	if d.data == nil {
		return c.Render(d.spinner, 4, 1) + " " + st.Muted.Render(i18n.T("crud.loading", i18n.T("menu.dashboard")))
	}
	spin := ""
	if d.loading {
		spin = c.Render(d.spinner, 4, 1)
	}
	return render(st, d.data, spin, w, h)
}

// recent returns the newest n of logs (newest first), oldest first.
func recent(logs []client.AuditLog, n int) []client.AuditLog {
	out := slices.Clone(logs[:min(n, len(logs))])
	slices.Reverse(out)
	return out
}
