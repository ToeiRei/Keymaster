// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/account"
	"github.com/toeirei/keymaster/v2/ui/tui/analytics"
	"github.com/toeirei/keymaster/v2/ui/tui/auditlog"
	"github.com/toeirei/keymaster/v2/ui/tui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/database"
	"github.com/toeirei/keymaster/v2/ui/tui/demo"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/help"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/menu"
	"github.com/toeirei/keymaster/v2/ui/tui/publickey"
	"github.com/toeirei/keymaster/v2/ui/tui/settings"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
	"github.com/toeirei/keymaster/v2/util/issuereport"
)

const (
	menuMin      = 15
	menuMax      = 40
	menuCollapse = 50
)

// content is the menu beside a router. Menu pages replace each other through
// the router's guard; popup entries leave the page alone. The dashboard takes
// no keys, so the menu keeps focus while it is shown.
type content struct {
	opts   Options
	stack  *layout.Stack
	menu   *menu.Menu
	router *layout.Router
	demos  []demo.Entry
}

// [content] implements [kit.Component]
var _ kit.Component = (*content)(nil)

// [content] implements [kit.Container]
var _ kit.Container = (*content)(nil)

// [content] implements [kit.Keyed]
var _ kit.Keyed = (*content)(nil)

func newContent(o Options) *content {
	items := []menu.Item{
		menu.Entry("dashboard", i18n.Text("menu.dashboard")),
		menu.Entry("publickeys", i18n.Text("menu.public_keys")),
		menu.Entry("accounts", i18n.Text("menu.accounts")),
		menu.Entry("analytics", i18n.Text("menu.analytics"),
			menu.Entry("analytics.attention", i18n.Text("analytics.attention.plural")),
			menu.Entry("analytics.servers", i18n.Text("analytics.servers.plural")),
			menu.Entry("analytics.system_keys", i18n.Text("analytics.system_keys.plural")),
			menu.Entry("analytics.user_keys", i18n.Text("analytics.user_keys.plural")),
			menu.Entry("analytics.expiry", i18n.Text("analytics.expiry.plural")),
		),
		menu.Entry("tags", i18n.Text("menu.tags")),
		menu.Entry("rules", i18n.Text("menu.rules")),
		menu.Entry("verify", i18n.Text("menu.verify")),
		menu.Entry("deploy", i18n.Text("menu.deploy")),
		menu.Entry("auditlog", i18n.Text("menu.auditlog")),
		menu.Entry("settings", i18n.Text("menu.settings")),
		menu.Entry("help", i18n.Text("menu.help")),
	}
	ct := &content{opts: o}
	if o.Test {
		ct.demos = demo.Entries()
		sub := make([]menu.Item, len(ct.demos))
		for i, e := range ct.demos {
			sub[i] = menu.Entry(fmt.Sprintf("test.%d", i), i18n.RawText(e.Name))
		}
		items = append(items, menu.Entry("", i18n.RawText("Test"), sub...))
	}

	ct.menu = menu.New(items...)
	ct.menu.Current = []int{0}
	ct.menu.OnSelect = ct.selected
	ct.router = layout.NewRouter(dashboard.New(o.Client, ct.activity))
	ct.router.Guard = crud.DiscardGuard
	ct.stack = layout.NewStack(layout.Horizontal,
		layout.Item{Comp: ct.menu, Size: layout.Func(ct.menuWidth)},
		layout.Item{Comp: ct.router, Size: layout.Flex(1)},
	).FocusFn(func(focus int) int {
		switch {
		case ct.router.Depth() > 1:
			return 1
		case ct.onDashboard():
			return 0
		}
		return focus
	})
	return ct
}

func (ct *content) menuFocused() bool { return ct.stack.FocusedChild() == ct.menu }

func (ct *content) onDashboard() bool {
	_, ok := ct.router.Top().(*dashboard.Dashboard)
	return ok && ct.router.Depth() == 1
}

// menuWidth fits the entries within menuMin and menuMax; beside a focused
// page on a narrow screen the menu collapses.
func (ct *content) menuWidth(remaining, _ int) int {
	if !ct.menuFocused() && remaining <= menuCollapse {
		return 0
	}
	return max(menuMin, min(ct.menu.NaturalWidth(), menuMax, remaining))
}

func (ct *content) Children() []kit.Component   { return []kit.Component{ct.stack} }
func (ct *content) FocusedChild() kit.Component { return ct.stack }

func (ct *content) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(ct.stack, 0, 0, w, h) }

func (ct *content) Bindings(c *kit.Ctx) []kit.Binding {
	var bs []kit.Binding
	if ct.onDashboard() {
		bs = append(bs, kit.Binding{Key: keys.Reload(), Do: func(c *kit.Ctx) tea.Cmd { return c.Emit(dashboard.Reload{}) }})
	}
	switch {
	case ct.menuFocused():
		bs = append(bs, kit.Binding{Key: keys.Quit(), Do: func(c *kit.Ctx) tea.Cmd {
			return ct.router.Leave(c, func() tea.Cmd { return tea.Quit })
		}})
	case ct.router.Depth() == 1:
		bs = append(bs, kit.Binding{Key: keys.LeftBack(), Do: func(*kit.Ctx) tea.Cmd { ct.stack.Focus = 0; return nil }})
	}
	return bs
}

// show replaces the page, asking first if the current one has unsaved changes.
func (ct *content) show(c *kit.Ctx, page kit.Component) tea.Cmd {
	path := slices.Clone(ct.menu.Active)
	if slices.Equal(path, ct.menu.Current) && ct.router.Depth() == 1 {
		ct.focusPage()
		return nil
	}
	return ct.router.Leave(c, func() tea.Cmd {
		ct.router.Reset(page)
		ct.menu.Current = path
		ct.focusPage()
		return nil
	})
}

// focusPage focuses the page unless it takes no keys (the dashboard).
func (ct *content) focusPage() {
	ct.stack.Focus = 1
	if ct.onDashboard() {
		ct.stack.Focus = 0
	}
}

func (ct *content) selected(c *kit.Ctx, item menu.Item) tea.Cmd {
	switch item.ID {
	case "dashboard":
		return ct.show(c, dashboard.New(ct.opts.Client, ct.activity))
	case "publickeys":
		return ct.show(c, publickey.New(ct.opts.Client))
	case "accounts":
		return ct.show(c, account.New(ct.opts.Client, clipboard.WriteAll))
	case "analytics.attention":
		return ct.show(c, analytics.Attention(ct.opts.Client))
	case "analytics.servers":
		return ct.show(c, analytics.Servers(ct.opts.Client))
	case "analytics.system_keys":
		return ct.show(c, analytics.SystemKeys(ct.opts.Client))
	case "analytics.user_keys":
		return ct.show(c, analytics.UserKeys(ct.opts.Client))
	case "analytics.expiry":
		return ct.show(c, analytics.Expiry(ct.opts.Client))
	case "tags":
		return ct.show(c, tags.New(ct.opts.Client))
	case "rules":
		return ct.show(c, tags.Rules(ct.opts.Client))
	case "auditlog":
		return ct.show(c, auditlog.New(ct.opts.Client))
	case "settings":
		return ct.show(c, settings.New(c.App().Theme(), ct.activity(), ct.savePrefs))
	case "help":
		var showDatabase func(c *kit.Ctx) tea.Cmd
		if ct.opts.Test {
			showDatabase = func(c *kit.Ctx) tea.Cmd { return ct.show(c, database.New(ct.opts.Client, ct.opts.Migrate)) }
		}
		help.Open(c, help.Env{ct.opts.Version, ct.opts.Database, issuereport.OpenBrowser, clipboard.WriteAll, showDatabase})
		return nil
	case "verify":
		return ct.show(c, deploy.New(deploy.Verify, ct.opts.Client))
	case "deploy":
		return ct.show(c, deploy.New(deploy.Deploy, ct.opts.Client))
	}
	if i, err := strconv.Atoi(strings.TrimPrefix(item.ID, "test.")); err == nil && i < len(ct.demos) {
		if e := ct.demos[i]; e.Page != nil {
			return ct.show(c, e.Page())
		} else {
			e.Popup(c)
		}
	}
	return nil
}

// activity is the dashboard's audit filter; unset shows everything.
func (ct *content) activity() client.AuditFilter {
	if f := ct.opts.Prefs.Activity; f.Valid() {
		return f
	}
	return client.AuditAll
}

// savePrefs applies the language and persists the prefs; on failure they
// stay active for the session.
func (ct *content) savePrefs(p Prefs) error {
	i18n.SetLang(p.Language)
	ct.opts.Prefs = p
	if ct.opts.SavePrefs == nil {
		return nil
	}
	return ct.opts.SavePrefs(p)
}
