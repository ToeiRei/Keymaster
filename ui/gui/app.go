// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/gui/account"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics"
	"github.com/toeirei/keymaster/v2/ui/gui/auditlog"
	"github.com/toeirei/keymaster/v2/ui/gui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/gui/database"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/devices"
	"github.com/toeirei/keymaster/v2/ui/gui/help"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/gallery"
	"github.com/toeirei/keymaster/v2/ui/gui/publickey"
	"github.com/toeirei/keymaster/v2/ui/gui/settings"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

const (
	navID    = "nav"
	pageID   = "page"
	navWidth = 220
)

// page is an entry of the navigation, with the TUI menu's IDs and texts.
type page struct {
	id, title string
}

// testPage is the developer entry behind --test, untranslated like the TUI's.
var testPage = page{"test", ""}

// name is the entry's text.
func (p page) name() string {
	if p == testPage {
		return "Test"
	}
	return tr(p.title)
}

// nav are the navigation entries, with the test entry if asked for.
func (a *app) nav() []page {
	if a.opts.Test {
		return append(slices.Clip(pages), testPage)
	}
	return pages
}

// pages are the navigation entries in menu order.
var pages = []page{
	{"dashboard", "menu.dashboard"},
	{"publickeys", "menu.public_keys"},
	{"accounts", "menu.accounts"},
	{"analytics", "menu.analytics"},
	{"tags", "menu.tags"},
	{"rules", "menu.rules"},
	{"verify", "menu.verify"},
	{"deploy", "menu.deploy"},
	{"auditlog", "menu.auditlog"},
	{"database", "menu.database"},
	{"devices", "menu.devices"},
	{"settings", "menu.settings"},
	{"help", "menu.help"},
}

// app is the window state.
type app struct {
	opts Options
	page string
	// pages are the pages built so far, by id
	pages map[string]kit.Page
	// seen are the pages shown before; showing one again refreshes it
	seen map[string]bool
}

func newApp(o Options) *app {
	a := &app{opts: o, page: pages[0].id, seen: map[string]bool{}}
	a.build()
	a.pages["settings"] = settings.New(o.Prefs, o.SavePrefs, a.applied,
		settings.Env{Profiles: o.Profiles, ConfigFile: o.ConfigFile, LogFile: o.LogFile})
	return a
}

// build makes the pages but the settings, in the language set now.
func (a *app) build() {
	o := a.opts
	settings := a.pages["settings"]
	a.pages = map[string]kit.Page{
		"dashboard":  dashboard.New(o.Client, a.activity),
		"publickeys": publickey.New(o.Client),
		"accounts":   account.New(o.Client),
		"analytics":  analytics.New(o.Client),
		"tags":       tags.New(o.Client),
		"rules":      tags.NewRules(o.Client),
		"verify":     deploy.NewPage(deploy.Verify, o.Client),
		"deploy":     deploy.NewPage(deploy.Deploy, o.Client),
		"auditlog":   auditlog.New(o.Client),
		"database":   database.New(o.Client, o.Migrate),
		"devices":    devices.New(o.Client),
		"help":       help.New(o.Version, o.Database),
	}
	if o.Test {
		a.pages["test"] = gallery.New()
	}
	if settings != nil {
		a.pages["settings"] = settings
	}
	a.seen = map[string]bool{}
}

// applied takes changed settings: a new language rebuilds the pages.
func (a *app) applied(_ *gg.Window, p Prefs) {
	lang := a.opts.Prefs.Language
	a.opts.Prefs = p
	if p.Language != lang {
		a.build()
	}
}

// activity is the dashboard's audit filter; unset shows everything.
func (a *app) activity() client.AuditFilter {
	if f := a.opts.Prefs.Activity; f.Valid() {
		return f
	}
	return client.AuditAll
}

// mainView is the navigation beside the current page.
func mainView(w *gg.Window) gg.View {
	return gg.Row(gg.ContainerCfg{
		Sizing:  gg.FillFill,
		Padding: gg.NoPadding,
		Spacing: gg.NoSpacing,
		Content: []gg.View{navView(w), pageView(w)},
	})
}

func navView(w *gg.Window) gg.View {
	a := gg.State[app](w)
	nav := a.nav()
	options := make([]gg.ListboxOption, len(nav))
	for i, p := range nav {
		options[i] = gg.NewListboxOption(p.id, p.name(), p.id)
	}
	return gg.Column(gg.ContainerCfg{
		Width:   navWidth,
		Sizing:  gg.FixedFill,
		Color:   gg.CurrentTheme().ColorPanel,
		Padding: gg.PaddingSmall,
		Content: []gg.View{
			gg.Text(gg.TextCfg{Text: "Keymaster", TextStyle: gg.CurrentTheme().TextStyleTitle}),
			gg.Listbox(gg.ListboxCfg{
				ID:          navID,
				Sizing:      gg.FillFill,
				SelectedIDs: []string{a.page},
				Data:        options,
				A11YCfg:     gg.A11YCfg{A11YLabel: tr("menu.window_title")},
				OnSelect: func(ids []string, ctx gg.EventCtx) {
					if len(ids) == 1 {
						gg.State[app](ctx.Window).show(ctx.Window, ids[0])
					}
				},
			}),
		},
	})
}

func pageView(w *gg.Window) gg.View {
	a := gg.State[app](w)
	title := a.page
	for _, p := range a.nav() {
		if p.id == a.page {
			title = p.name()
		}
	}
	body := kit.Muted(tr("gui.pending"))
	var actions []gg.View
	if p := a.pages[a.page]; p != nil {
		a.seen[a.page] = true
		body = p.View(w)
		if h, ok := p.(kit.Headed); ok {
			actions = h.Actions(w)
		}
	}
	return gg.Column(gg.ContainerCfg{
		ID:      pageID,
		Sizing:  gg.FillFill,
		Padding: gg.PaddingLarge,
		Spacing: gg.SpacingMedium,
		Content: []gg.View{kit.Header(title, actions...), body},
	})
}

// show switches to page id, refreshing it if it was shown before.
func (a *app) show(w *gg.Window, id string) {
	if id == a.page {
		return
	}
	a.page = id
	if r, ok := a.pages[id].(kit.Refresher); ok && a.seen[id] {
		r.Refresh(w)
	}
}
