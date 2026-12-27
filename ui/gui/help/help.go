// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package help is the help page: the documentation, the FAQ and drafts of
// bug reports and feature requests, opened in the browser.
package help

import (
	"context"
	"runtime"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/util/issuereport"
)

// IDs of the page's controls.
const (
	DocsID    = "help_docs"
	FAQID     = "help_faq"
	BugID     = "help_bug"
	FeatureID = "help_feature"
	CopyID    = "help_copy"
	CloseID   = "help_close"
)

// openURL opens a link in the browser, a seam for tests.
var openURL = issuereport.OpenBrowser

// Page offers the help links.
type Page struct {
	version, database string
}

// New is the help page; version and database go into issue drafts.
func New(version, database string) *Page { return &Page{version, database} }

// View is the help buttons.
func (p *Page) View(*gg.Window) gg.View {
	page := func(url, title string) func(*gg.Window) {
		return func(w *gg.Window) {
			open(w, url, i18n.T(title), "help.page_opening", "help.page_opened", "gui.link_manual")
		}
	}
	content := []gg.View{
		kit.Card(i18n.T("menu.help"),
			kit.Button(DocsID, i18n.T("help.docs"), page(issuereport.DocumentationURL, "help.docs")),
			kit.Button(FAQID, i18n.T("help.faq"), page(issuereport.FAQURL, "help.faq")),
		),
		kit.Card(i18n.T("report.title"),
			kit.Button(BugID, i18n.T("report.bug"), p.report("bug")),
			kit.Button(FeatureID, i18n.T("report.feature"), p.report("feature")),
		),
	}
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: []gg.View{
		kit.Cards(content...),
		kit.Muted("Keymaster " + p.version),
	}})
}

// report opens a draft for an issue of kind, see [issuereport.URL].
func (p *Page) report(kind string) func(*gg.Window) {
	return func(w *gg.Window) {
		url, err := issuereport.URL(kind, p.version, runtime.GOOS+"/"+runtime.GOARCH, p.database)
		if err != nil {
			kit.Message(w, i18n.T("report.title"), i18n.T("report.failed", err))
			return
		}
		open(w, url, i18n.T("report.title"), "report.opening", "report.opened", "gui.report_manual")
	}
}

// open opens url in the browser and shows it with how that went, to copy
// it if the browser does not come up.
func open(w *gg.Window, url, title, opening, opened, manual string) {
	status := i18n.T(opening)
	kit.Dialog(w, gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      title,
		Width:      560,
		FocusID:    CloseID,
		CustomView: func(*gg.Window) gg.View {
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: []gg.View{
				kit.Wrapped(status),
				kit.Muted(i18n.T(manual)),
				kit.Styled(url, gg.CurrentTheme().TextStyleCode),
				kit.Buttons(
					kit.Button(CopyID, i18n.T("link.btn_copy"), func(w *gg.Window) {
						w.SetClipboard(url)
						status = i18n.T("link.copied")
					}),
					kit.PrimaryButton(CloseID, i18n.T("crud.close"), func(w *gg.Window) { w.DialogDismiss() }),
				),
			}})
		},
	})
	kit.Go(w, func(context.Context) error { return openURL(url) }, func(_ *gg.Window, err error) {
		status = i18n.T(opened)
		if err != nil {
			status = i18n.T("link.browser_failed", err)
		}
	})
}
