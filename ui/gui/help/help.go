// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package help is the help page: short answers, the documentation and the
// prefilled bug and feature reports, opened in the system browser.
package help

import (
	"cmp"
	"context"
	"runtime"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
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
var questions = []string{"install", "change", "verify"}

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
	parts := []gg.View{
		stage.Column(left, 16, p.answers(s, left), tags.Intro(s, left, nil), p.shortcuts(s, left)),
		stage.Column(right, 16, p.links(s, right), p.about(s, right)),
	}
	content := stage.Column(room, 16, parts...)
	if wide {
		content = gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(16), Content: parts}))
	}
	return kit.PageScroll(w, "help_scroll", content)
}

// answers are the questions, each opening its answer below itself.
func (p *Page) answers(s *stage.Stage, width float32) gg.View {
	rows := make([]gg.View, len(questions))
	for i, q := range questions {
		rows[i] = p.question(s, q, width)
	}
	return gg.Column(s.Sheet(width, i18n.T("gui.help.quick"), nil, rows...))
}

// question is a line that shows or hides its answer; both are one button.
func (p *Page) question(s *stage.Stage, name string, width float32) gg.View {
	title, icon := i18n.T("gui.help.q_"+name), stage.IconDown
	if p.open[name] {
		icon = stage.IconUp
	}
	inner := width - 2*stage.Pad
	text := inner - 16 - 12
	parts := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, MinHeight: 32, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: []gg.View{
		stage.Column(text, 0, s.Paragraph(title, s.Colors.Text, stage.SizeText, true, text)), s.Icon(icon, 16, s.Muted)}}))}
	if p.open[name] {
		parts = append(parts, gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, 0, 8, 0), Content: []gg.View{s.Paragraph(i18n.T("gui.help.a_"+name), s.Muted, stage.SizeText, false, text)}})))
	}
	return s.ListRow(QuestionPrefix+name, title, width, 48, func(*gg.Window) { p.open[name] = !p.open[name] }, stage.Column(inner, 0, parts...))
}

// shortcuts are the keys that save a way with the mouse.
func (p *Page) shortcuts(s *stage.Stage, width float32) gg.View {
	keys := func(names ...string) []gg.View {
		out := make([]gg.View, len(names))
		for i, n := range names {
			out[i] = s.Key(n)
		}
		return out
	}
	of := func(cs ...kit.Command) []gg.View {
		names := make([]string, len(cs))
		for i, c := range cs {
			names[i] = kit.ShortcutOf(c)
		}
		return keys(names...)
	}
	var rows []gg.View
	for _, r := range []struct {
		text string
		keys []gg.View
	}{
		{"open", keys(i18n.T("gui.help.key_enter"))},
		{"back", keys("Esc")},
		{"history", of(kit.Back, kit.Forward)},
		{"sidebar", of(kit.Sidebar)},
		{"move", append(keys("↑", "↓"), of(kit.Up, kit.Down)...)},
		{"page", of(kit.PageUp, kit.PageDown)},
		{"ends", of(kit.First, kit.Last)},
		{"select", keys(i18n.T("gui.help.key_shift"), i18n.T("gui.help.key_ctrl"))},
		{"toggle", keys(i18n.T("gui.help.key_space"))},
		{"search", of(kit.Search)},
		{"new", of(kit.New)},
		{"edit", of(kit.Edit)},
		{"duplicate", of(kit.Duplicate)},
		{"delete", of(kit.Delete)},
		{"menu", append(of(kit.Menu), keys(i18n.T("gui.help.key_right"))...)},
		{"sort", of(kit.SortNext, kit.SortNextDown)},
		{"options", of(kit.Options)},
		{"reload", of(kit.Reload)},
		{"default", of(kit.Default)},
		{"save", of(kit.Save)},
		{"restart", of(kit.Restart)},
		{"help", of(kit.Help)},
		{"quit", of(kit.Quit)},
	} {
		text := i18n.T("gui.help.shortcut_" + r.text)
		rows = append(rows, stage.ListLine(width, 40, s.Text(s.Short(text, stage.SizeText, false, width*.6), s.Colors.Text, stage.SizeText, false), stage.Gap(), stage.Row(0, 6, r.keys...)))
	}
	return gg.Column(s.Sheet(width, i18n.T("gui.help.shortcuts"), nil, rows...))
}

// links are what opens in the browser, and the address of the documentation to
// copy.
func (p *Page) links(s *stage.Stage, width float32) gg.View {
	const tile = 36
	row := func(id, icon string, t stage.Tone, title, sub string, do func(*gg.Window)) gg.View {
		fg, area := s.Accent, s.Selected
		if t != stage.ToneNone {
			fg, area = s.Tone(t)
		}
		text := width - 2*stage.Pad - tile - 16 - 2*12
		return s.ListRow(id, title, width, 64, do, s.Tile(icon, tile, fg, area),
			stage.Column(text, 2,
				s.Paragraph(title, s.Colors.Text, stage.SizeText, true, text),
				s.Paragraph(sub, s.Muted, stage.SizeSmall, false, text)),
			s.Icon(stage.IconLink, 16, s.Muted))
	}
	copyIcon, copyLabel := stage.IconCopy, i18n.T("gui.help.copy_docs")
	if p.copied {
		copyIcon, copyLabel = stage.IconCheck, i18n.T("link.copied")
	}
	return gg.Column(s.Sheet(width, i18n.T("gui.help.browser"), nil,
		row(DocsID, stage.IconFile, stage.ToneNone, i18n.T("help.docs"), i18n.T("gui.help.docs_sub"), doc(issuereport.DocumentationURL, "help.docs")),
		row(FAQID, stage.IconHelp, stage.ToneNone, i18n.T("help.faq"), i18n.T("gui.help.faq_sub"), doc(issuereport.FAQURL, "help.faq")),
		row(BugID, stage.IconBug, stage.ToneBad, i18n.T("report.bug"), i18n.T("gui.help.draft_sub"), p.report("bug")),
		row(FeatureID, stage.IconPlus, stage.ToneGood, i18n.T("report.feature"), i18n.T("gui.help.draft_sub"), p.report("feature")),
		stage.ListLine(width, 56, kit.Button(CopyDocsID, copyLabel, func(w *gg.Window) {
			w.SetClipboard(issuereport.DocumentationURL)
			p.copied = true
		}, kit.Icon(copyIcon)))))
}

// about is what one runs, as reports name it.
func (p *Page) about(s *stage.Stage, width float32) gg.View {
	return gg.Column(s.Sheet(width, i18n.T("gui.help.about"), nil, s.Facts(width,
		[2]string{i18n.T("gui.help.version"), "Keymaster " + p.version},
		[2]string{i18n.T("gui.help.system"), runtime.GOOS + "/" + runtime.GOARCH},
		[2]string{i18n.T("menu.database"), cmp.Or(p.database, "–")})))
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
		Title:   title,
		Width:   linkDialog,
		FocusID: CloseID,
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
	}, kit.ClickAway)
	kit.Go(w, func(context.Context) error { return openURL(url) }, func(_ *gg.Window, err error) {
		status = i18n.T(opened)
		if err != nil {
			status = i18n.T("link.browser_failed", err)
		}
	})
}
