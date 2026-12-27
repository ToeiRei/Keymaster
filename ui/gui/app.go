// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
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
	"github.com/toeirei/keymaster/v2/ui/gui/person"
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
var testPage = page{"test", "", stage.IconSliders, "gui.menu.group_system"}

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
	{"accounts", "menu.accounts", stage.IconAccount, "gui.menu.group_access"},
	{"publickeys", "menu.public_keys", stage.IconKey, "gui.menu.group_access"},
	{"rules", "menu.rules", stage.IconRule, "gui.menu.group_access"},
	{"tags", "menu.tags", stage.IconTag, "gui.menu.group_access"},
	{"deploy", "menu.deploy", stage.IconUpload, "gui.menu.group_work"},
	{"verify", "menu.verify", stage.IconVerify, "gui.menu.group_work"},
	{"analytics", "menu.analytics", stage.IconChart, "gui.menu.group_system"},
	{"auditlog", "menu.auditlog", stage.IconLog, "gui.menu.group_system"},
	{"database", "menu.database", stage.IconData, "gui.menu.group_system"},
	{"devices", "menu.devices", stage.IconDevice, "gui.menu.group_system"},
}

// aside are the pages in the menu of who uses Keymaster.
var aside = []page{
	{"settings", "menu.settings", stage.IconSliders, ""},
	{"help", "menu.help", stage.IconHelp, ""},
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
	// person is who uses it
	person *person.Store
	// covered is how far the opening hides the buttons of the window
	covered float32
	history history
	// opening is the profile that is being opened, "" for none
	opening string
	// opened is it once it is open, until nothing is in front of the pages
	opened *Opened
	// title is that of the window, which follows the name of the profile
	title string
	// sounds plays a WAV file, see [sound.Play]; nil is silent
	sounds func([]byte) func() (time.Duration, bool)
	// restarting is set once the program is to start again
	restarting bool
}

func newApp(o Options) *app {
	a := &app{opts: o, page: pages[0].id, seen: map[string]bool{}}
	a.build()
	a.pages["settings"] = settings.New(o.Prefs, o.SavePrefs, a.applied,
		settings.Env{Profiles: o.Profiles, ConfigFile: o.ConfigFile, LogFile: o.LogFile})
	dir := ""
	if o.ConfigFile != "" {
		dir = filepath.Dir(o.ConfigFile)
	}
	a.person = person.New(dir, func() person.Person { return a.settings().Prefs().Person }, func(w *gg.Window, p person.Person) error {
		return a.settings().Change(w, func(prefs *Prefs) { prefs.Person = p })
	})
	return a
}

func (a *app) settings() *settings.Page { return a.pages["settings"].(*settings.Page) }

// hints keeps the closed hints with the settings.
func (a *app) hints() kit.Hints {
	return kit.Hints{Hidden: func(name string) bool { return a.settings().Prefs().Hidden(name) }, Hide: func(w *gg.Window, name string) {
		err := a.settings().Change(w, func(p *Prefs) {
			if !p.Hidden(name) {
				p.HiddenHints = strings.TrimPrefix(p.HiddenHints+","+name, ",")
			}
		})
		if err != nil {
			kit.Error(w, tr("menu.settings"), errors.New(i18n.T("settings.save_failed", err)))
		}
	}}
}

// change works on the database of the profile name from now on. What was
// begun on the one before goes on there.
func (a *app) change(w *gg.Window, name string) {
	if a.opening != "" || name == a.opts.Profile {
		return
	}
	a.opening = name
	kit.Load(w, func(context.Context) (Opened, error) { return a.opts.Open(name) }, func(w *gg.Window, o Opened, err error) {
		if err != nil {
			a.opening = ""
			kit.Error(w, i18n.T("gui.profile_failed", a.opts.shown(name)), err)
			return
		}
		client.OnPassword(o.Client, askPassword(w))
		a.opened = &o
		w.InvalidateLayout()
	})
}

// arrive goes over to the database that was opened. While a flow or a dialog
// is in front it waits: that still works on the one before, and the window
// must not name another.
func (a *app) arrive(w *gg.Window) {
	if a.opened == nil || kit.Covered(w) != nil || w.DialogIsVisible() || kit.Waits(w) {
		return
	}
	o := *a.opened
	a.opening, a.opened = "", nil
	a.opts.Client, a.opts.Database, a.opts.Profile = o.Client, o.Database, o.Profile
	a.build()
	a.settings().Refresh(w)
}

// renamed takes the name of the profile in use, which can be changed in the
// settings.
func (a *app) renamed() {
	if a.opts.Profiles == nil || a.opening != "" {
		return
	}
	// an unreadable list tells why where one manages it
	ps, _ := a.opts.Profiles.List()
	if i := slices.IndexFunc(ps, func(p Profile) bool { return p.Running }); i >= 0 {
		a.opts.Profile = ps[i].Name
	}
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
	a.seen, a.history = map[string]bool{}, history{}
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
	a := gg.State[app](w)
	a.arrive(w)
	a.renamed()
	kit.UseDatabase(w, a.opts.shown(a.opts.Profile))
	if title := windowTitle(a.opts); title != a.title {
		a.title = title
		w.SetTitle(title)
	}
	stage.UseBackdrop(w, a.opts.Prefs.Background)
	stage.PlaceLogo(w, logoAt(w), buildvars.Version)
	person.Use(w, a.person)
	kit.UseHints(w, a.hints())
	lights := lightsEnd(w)
	if p := kit.Covered(w); p != nil {
		return kit.Leaving(w, stage.TitleBar(w, lights, a.title, nil, kit.Arriving(w, p.View(w))))
	}
	kit.OnGoTo(w, a.goTo)
	a.track()
	return kit.Leaving(w, stage.WithMenu(w, stage.TitleBar(w, lights, a.title, a.titleTools(w), kit.Arriving(w, gg.Row(gg.ContainerCfg{
		Sizing:     gg.FillFill,
		SizeBorder: gg.NoBorder,
		Padding:    gg.NoPadding,
		Spacing:    gg.NoSpacing,
		Content:    []gg.View{navView(w), pageView(w)},
	})))))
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
	stage.HideSecrets(w)
	a.refresh(w)
	// not only a click leads here, which draws the window anyway
	w.InvalidateLayout()
}

// enter is [app.show] for the navigation, which leads to the page as it opens:
// from the details of a record back to the list.
func (a *app) enter(w *gg.Window, id string) {
	if t, ok := a.pages[id].(kit.Traced); ok && t.Trace() != "" {
		t.Retrace(w, "")
		w.InvalidateLayout()
	}
	a.show(w, id)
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
