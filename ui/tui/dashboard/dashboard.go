// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package dashboard shows what needs attention, the deployment state, the
// inventory, the SSH servers and recent activity as tiles. It takes no keys,
// so it is never focused; its owner reloads it with the [Reload] event.
package dashboard

import (
	"context"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// Reload asks every mounted dashboard to reload, e.g. after a deploy.
type Reload struct{}

type loaded struct {
	data stats.Overview
	err  error
}

type Dashboard struct {
	client   client.Client
	activity func() client.AuditFilter
	data     *stats.Overview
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
		data, err := stats.LoadOverview(ctx, d.client, d.activity())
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
