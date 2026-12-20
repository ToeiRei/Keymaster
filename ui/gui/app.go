// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/account"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/publickey"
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
	{"settings", "menu.settings"},
	{"help", "menu.help"},
}

// app is the window state.
type app struct {
	opts Options
	page string
	// views are the pages built so far, by id
	views map[string]func(*gg.Window) gg.View
}

func newApp(o Options) *app {
	return &app{o, pages[0].id, map[string]func(*gg.Window) gg.View{
		"accounts":   account.New(o.Client).View,
		"publickeys": publickey.New(o.Client).View,
	}}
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
	options := make([]gg.ListBoxOption, len(pages))
	for i, p := range pages {
		options[i] = gg.NewListBoxOption(p.id, tr(p.title), p.id)
	}
	return gg.Column(gg.ContainerCfg{
		Width:   navWidth,
		Sizing:  gg.FixedFill,
		Color:   gg.CurrentTheme().ColorPanel,
		Padding: gg.PaddingSmall,
		Content: []gg.View{
			gg.Text(gg.TextCfg{Text: "Keymaster", TextStyle: gg.CurrentTheme().TextStyleTitle}),
			gg.ListBox(gg.ListBoxCfg{
				ID:          navID,
				Sizing:      gg.FillFill,
				SelectedIDs: []string{a.page},
				Data:        options,
				A11YCfg:     gg.A11YCfg{A11YLabel: tr("menu.window_title")},
				OnSelect: func(ids []string, ctx gg.EventCtx) {
					if len(ids) == 1 {
						gg.State[app](ctx.Window).page = ids[0]
					}
				},
			}),
		},
	})
}

func pageView(w *gg.Window) gg.View {
	a := gg.State[app](w)
	title := a.page
	for _, p := range pages {
		if p.id == a.page {
			title = tr(p.title)
		}
	}
	body := kit.Muted(tr("gui.page_pending"))
	if view := a.views[a.page]; view != nil {
		body = view(w)
	}
	return gg.Column(gg.ContainerCfg{
		ID:      pageID,
		Sizing:  gg.FillFill,
		Padding: gg.PaddingLarge,
		Spacing: gg.SpacingMedium,
		Content: []gg.View{kit.Title(title), body},
	})
}
