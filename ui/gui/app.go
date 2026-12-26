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
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/publickey"
	"github.com/toeirei/keymaster/v2/ui/gui/settings"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

const pageID = "page"

// page is an entry of the navigation, with the TUI menu's IDs and texts, its
// icon and the title of its group, "" for none.
type page struct {
	id, title, icon, group string
}

// testPage is the developer entry behind --test, untranslated like the TUI's.
var testPage = page{"test", "", stage.IconSliders, "menu.group_system"}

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
	{"dashboard", "menu.dashboard", stage.IconHome, ""},
	{"accounts", "menu.accounts", stage.IconAccount, "menu.group_access"},
	{"publickeys", "menu.public_keys", stage.IconKey, "menu.group_access"},
	{"rules", "menu.rules", stage.IconRule, "menu.group_access"},
	{"tags", "menu.tags", stage.IconTag, "menu.group_access"},
	{"deploy", "menu.deploy", stage.IconUpload, "menu.group_work"},
	{"verify", "menu.verify", stage.IconVerify, "menu.group_work"},
	{"analytics", "menu.analytics", stage.IconChart, "menu.group_system"},
	{"auditlog", "menu.auditlog", stage.IconLog, "menu.group_system"},
	{"database", "menu.database", stage.IconData, "menu.group_system"},
	{"devices", "menu.devices", stage.IconDevice, "menu.group_system"},
	{"settings", "menu.settings", stage.IconSliders, "menu.group_system"},
	{"help", "menu.help", stage.IconHelp, "menu.group_system"},
}

// flows are the entries that cover the window instead of being a page: one
// comes back from them to the page one left.
var flows = map[string]deploy.Kind{"verify": deploy.Verify, "deploy": deploy.Deploy}

// app is the window state.
type app struct {
	opts Options
	page string
	// cursor is the navigation entry the keyboard is on
	cursor string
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

// mainView is the navigation beside the current page, or what covers them.
func mainView(w *gg.Window) gg.View {
	stage.FreshSave(w)
	if p := kit.Covered(w); p != nil {
		return p.View(w)
	}
	kit.OnGoTo(w, gg.State[app](w).goTo)
	return stage.WithMenu(w, gg.Row(gg.ContainerCfg{
		Sizing:     gg.FillFill,
		SizeBorder: gg.NoBorder,
		Padding:    gg.NoPadding,
		Spacing:    gg.NoSpacing,
		Content:    []gg.View{navView(w), pageView(w)},
	}))
}

// show switches to page id, refreshing it if it was shown before, or opens
// the flow id over the page.
func (a *app) show(w *gg.Window, id string) {
	if kind, ok := flows[id]; ok {
		focus := w.FocusID()
		deploy.Open(w, kind, a.opts.Client, func(w *gg.Window) {
			w.SetFocus(focus)
			a.refresh(w)
		})
		return
	}
	if id == a.page {
		return
	}
	a.page = id
	a.refresh(w)
}

// goTo is [app.show] with something to show there.
func (a *app) goTo(w *gg.Window, p kit.Place) {
	a.show(w, p.Page)
	if placed, ok := a.pages[a.page].(kit.Placed); ok && a.page == p.Page {
		placed.Place(w, p)
	}
}

// refresh loads the page again if it was shown before.
func (a *app) refresh(w *gg.Window) {
	if r, ok := a.pages[a.page].(kit.Refresher); ok && a.seen[a.page] {
		r.Refresh(w)
	}
}
