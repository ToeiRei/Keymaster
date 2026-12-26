// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package help is the help page: short answers, the documentation and the
// prefilled bug and feature reports, opened in the system browser.
package help

import (
	"context"
	"runtime"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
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
	// CopyDocsID copies the address of the documentation.
	CopyDocsID = "help_copy_docs"
	// QuestionPrefix, followed by the question's name, opens or closes it.
	QuestionPrefix = "help_question_"
)

// the link dialog and the line of the link in it
const (
	linkDialog = 560
	linkWidth  = linkDialog - 64
)

// sideBySide is the room the answers and the links need beside each other.
const sideBySide = 700

// questions are the names of the short answers, help.q_<name> and
// help.a_<name>.
var questions = []string{"install", "change", "keys", "verify"}

// openURL opens a URL in the system browser; tests replace it.
var openURL = issuereport.OpenBrowser

// Page is the help page.
type Page struct {
	version, database string
	// open are the questions whose answer shows
	open   map[string]bool
	copied bool
}

// New is the help page of the given Keymaster version and database type, both
// filled into reports.
func New(version, database string) *Page {
	return &Page{version: version, database: database, open: map[string]bool{questions[0]: true}}
}

// View is the answers with, beside or below them, what opens in the browser.
func (p *Page) View(w *gg.Window) gg.View {
	s, room := stage.New(w), kit.Room(w)
	left, right := room, room
	wide := room >= sideBySide
	if wide {
		left = float32(int((room - 16) * .52))
		right = room - 16 - left
	}
	parts := []gg.View{p.answers(s, left), p.links(s, right)}
	content := stage.Column(room, 24, parts...)
	if wide {
		content = gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(16), Content: parts}))
	}
	return kit.PageScroll(w, "help_scroll", content)
}

// answers are the questions, each opening its answer below itself.
func (p *Page) answers(s *stage.Stage, width float32) gg.View {
	views := []gg.View{s.Section(i18n.T("help.quick"))}
	for i, q := range questions {
		if i > 0 {
			views = append(views, s.Line())
		}
		views = append(views, p.question(s, q, width))
		if p.open[q] {
			views = append(views, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, 8, 14, 8),
				Content: []gg.View{s.Paragraph(i18n.T("help.a_"+q), s.Muted, stage.SizeText, false, width-48)}})))
		}
	}
	return stage.Column(width, 0, views...)
}

// question is the line that shows or hides an answer.
func (p *Page) question(s *stage.Stage, name string, width float32) gg.View {
	id, title := QuestionPrefix+name, i18n.T("help.q_"+name)
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		icon, state := stage.IconDown, gg.AccessStateNone
		if p.open[name] {
			icon, state = stage.IconUp, gg.AccessStateExpanded
		}
		c := stage.Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, ClickOnEnter: true,
			A11YRole: gg.AccessRoleDisclosure, A11YState: state, A11YCfg: gg.A11YCfg{A11YLabel: title},
			Width: width, MinHeight: 44, Sizing: gg.FixedFit, Padding: gg.PadVH(12, 8), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle,
			Radius: gg.RadiusPx(8), Hover: gg.HoverStyle{Color: s.Hover},
			OnClick: func(ctx gg.EventCtx) {
				ctx.Consume()
				p.open[name] = !p.open[name]
			}})
		if stage.Focused(w, w.EffID(id)) {
			// inside the line, where the scrolling page does not cut it
			c.SizeBorder, c.ColorBorder, c.Padding = gg.BorderPx(2), s.Accent, gg.PadVH(10, 6)
		}
		c.Content = []gg.View{
			stage.Column(width-16-28, 0, s.Paragraph(title, s.Colors.Text, stage.SizeText, true, width-16-28)),
			s.Icon(icon, 16, s.Muted),
		}
		return gg.Row(c)
	})
}

// links are what opens in the browser, the address of the documentation to
// copy and the version.
func (p *Page) links(s *stage.Stage, width float32) gg.View {
	row := func(id, icon, title, sub string, do func(*gg.Window)) gg.View {
		// the icons, the spaces between and the padding of the row
		text := width - 18 - 16 - 2*12 - 2*8
		return s.RowButton(id, title, width, 60, false, do,
			s.Icon(icon, 18, s.Muted),
			stage.Column(text, 2,
				s.Paragraph(title, s.Colors.Text, stage.SizeText, true, text),
				s.Paragraph(sub, s.Muted, stage.SizeSmall, false, text)),
			s.Icon(stage.IconLink, 16, s.Muted))
	}
	copyIcon, copyLabel := stage.IconCopy, i18n.T("help.copy_docs")
	if p.copied {
		copyIcon, copyLabel = stage.IconCheck, i18n.T("link.copied")
	}
	return stage.Column(width, 8,
		s.Section(i18n.T("help.browser")),
		row(DocsID, stage.IconFile, i18n.T("help.docs"), i18n.T("help.docs_sub"), doc(issuereport.DocumentationURL, "help.docs")),
		row(FAQID, stage.IconHelp, i18n.T("help.faq"), i18n.T("help.faq_sub"), doc(issuereport.FAQURL, "help.faq")),
		row(BugID, stage.IconBug, i18n.T("report.bug"), i18n.T("help.draft_sub"), p.report("bug")),
		row(FeatureID, stage.IconPlus, i18n.T("report.feature"), i18n.T("help.draft_sub"), p.report("feature")),
		stage.Row(width, 0, kit.Button(CopyDocsID, copyLabel, func(w *gg.Window) {
			w.SetClipboard(issuereport.DocumentationURL)
			p.copied = true
		}, kit.Icon(copyIcon))),
		s.Text("Keymaster "+p.version, s.Muted, stage.SizeSmall, false),
	)
}

// doc opens the page at url.
func doc(url, title string) func(*gg.Window) {
	return func(w *gg.Window) {
		open(w, url, i18n.T(title), "help.page_opening", "help.page_opened", "gui.link_manual")
	}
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
		Width:      linkDialog,
		FocusID:    CloseID,
		CustomView: func(*gg.Window) gg.View {
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: []gg.View{
				kit.Wrapped(status),
				kit.Muted(i18n.T(manual)),
				// a link has no spaces to wrap at: one line, cut at the edge;
				// the button copies all of it
				gg.Row(stage.Bare(gg.ContainerCfg{Width: linkWidth, Sizing: gg.FixedFit, Clip: true, Content: []gg.View{
					gg.Text(gg.TextCfg{Text: url, TextStyle: gg.CurrentTheme().TextStyleCode}),
				}})),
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
