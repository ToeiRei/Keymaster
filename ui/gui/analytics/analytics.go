// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package analytics is the statistics page: each card groups accounts or
// keys by one property; a row lists them, with deploy and rotate for
// accounts.
package analytics

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// IDs of the page's own controls.
const (
	ReloadID = "analytics_reload"
	OpenID   = "analytics_open"
	BackID   = "analytics_back"
)

// RowID is the ID of row j of card i.
func RowID(i, j int) string { return "analytics_row_" + strconv.Itoa(i) + "_" + strconv.Itoa(j) }

// timeNow is the clock, a seam for tests.
var timeNow = time.Now

// Page shows the sections as cards, explains the selected row and lists
// what it counts on request.
type Page struct {
	cl       client.Client
	sections []stats.Section
	err      error
	loading  bool
	gen      int
	sec, row int
	// list is the open list of a row, nil for the cards
	list kit.Page
}

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

// New is the analytics page.
func New(cl client.Client) *Page { return &Page{cl: cl} }

// Refresh loads the data again, and the open list.
func (p *Page) Refresh(w *gg.Window) {
	if r, ok := p.list.(kit.Refresher); ok {
		r.Refresh(w)
	}
	p.gen++
	gen := p.gen
	p.loading = true
	kit.Load(w, func(ctx context.Context) ([]stats.Section, error) { return stats.LoadSections(ctx, p.cl, timeNow()) },
		func(_ *gg.Window, s []stats.Section, err error) {
			if gen != p.gen {
				return
			}
			p.loading, p.err = false, err
			if err == nil {
				p.sections = s
				p.clamp()
			}
		})
}

// clamp keeps the selection on an existing row.
func (p *Page) clamp() {
	if len(p.sections) == 0 {
		p.sec, p.row = 0, 0
		return
	}
	p.sec = min(max(p.sec, 0), len(p.sections)-1)
	p.row = min(max(p.row, 0), len(p.sections[p.sec].Entries)-1)
}

func (p *Page) selected() (stats.Entry, bool) {
	if p.sec >= len(p.sections) || p.row < 0 || p.row >= len(p.sections[p.sec].Entries) {
		return stats.Entry{}, false
	}
	return p.sections[p.sec].Entries[p.row], true
}

// Actions is the reload button beside the title, while the cards show.
func (p *Page) Actions(*gg.Window) []gg.View {
	if p.list != nil {
		return nil
	}
	return []gg.View{kit.Button(ReloadID, i18n.T("crud.reload"), p.Refresh, kit.Disabled(p.loading))}
}

// View is the open list, or the cards over the explanation.
func (p *Page) View(w *gg.Window) gg.View {
	if p.list != nil {
		return p.list.View(w)
	}
	if p.sections == nil && p.err == nil && !p.loading {
		p.Refresh(w)
	}
	t := gg.CurrentTheme()
	var content []gg.View
	switch {
	case p.err != nil:
		content = append(content, kit.Styled(i18n.T("crud.error_loading", i18n.T("menu.analytics"), p.err), t.TextStyleError))
	case p.sections == nil:
		content = append(content, kit.Muted(i18n.T("crud.loading", i18n.T("menu.analytics"))))
	}
	if p.sections != nil {
		cards := make([]gg.View, len(p.sections))
		for i, s := range p.sections {
			// a card that lists anything counts all its rows, also those at 0
			counts := slices.ContainsFunc(s.Entries, opens)
			rows := make([]gg.View, len(s.Entries))
			for j, e := range s.Entries {
				rows[j] = p.rowView(i, j, e, counts)
			}
			cards[i] = kit.Card(s.Title, rows...)
		}
		content = append(content, kit.Cards(cards...), p.explanation())
	}
	return kit.Scroll(w, "analytics_scroll", 120, content...)
}

// opens tells whether e lists accounts or keys.
func opens(e stats.Entry) bool { return e.Accounts != nil || e.Keys != nil }

func (p *Page) rowView(i, j int, e stats.Entry, counts bool) gg.View {
	t := gg.CurrentTheme()
	label := []gg.View{gg.Text(gg.TextCfg{Text: e.Label, TextStyle: toneStyle(e.Tone), Mode: gg.TextModeWrap, Sizing: gg.FillFit})}
	if e.Weak > 0 {
		label = append(label, gg.Text(gg.TextCfg{Text: i18n.T("analytics.weak_note", e.Weak), TextStyle: t.TextStyleWarning}))
	}
	if e.Count > 0 || counts {
		label = append(label, gg.Text(gg.TextCfg{Text: strconv.Itoa(e.Count)}))
	}
	cfg := gg.ContainerCfg{
		ID:           RowID(i, j),
		Sizing:       gg.FillFit,
		Padding:      gg.PaddingSmall,
		Spacing:      gg.SpacingSmall,
		Radius:       gg.RadiusSmall,
		Focusable:    true,
		ClickOnSpace: true,
		Hover:        gg.HoverStyle{Color: t.ColorHover},
		A11YCfg:      gg.A11YCfg{A11YLabel: fmt.Sprintf("%s: %d", e.Label, e.Count)},
		OnClick: func(ctx gg.EventCtx) {
			p.sec, p.row = i, j
			ctx.Consume()
		},
		Content: label,
	}
	if i == p.sec && j == p.row {
		cfg.Color = t.ColorAccentSubtle
	}
	return gg.Row(cfg)
}

func toneStyle(tone stats.Tone) gg.TextStyle {
	t := gg.CurrentTheme()
	switch tone {
	case stats.Good:
		return t.TextStyleSuccess
	case stats.Muted:
		return t.TextStyleSecondary
	case stats.Warn:
		return t.TextStyleWarning
	case stats.Bad:
		return t.TextStyleError
	}
	return t.TextStyleDef
}

// explanation says what the selected row means and offers its list.
func (p *Page) explanation() gg.View {
	e, ok := p.selected()
	content := []gg.View{kit.Title(i18n.T("analytics.explain_title"))}
	if ok && e.Explain != "" {
		content = append(content, kit.Wrapped(e.Explain))
	}
	content = append(content, kit.Muted(i18n.T("gui.analytics_legend")))
	if ok && opens(e) {
		content = append(content, gg.Row(gg.ContainerCfg{Padding: gg.NoPadding, Content: []gg.View{
			kit.PrimaryButton(OpenID, i18n.T("gui.analytics_open", e.Label), func(w *gg.Window) { p.open(w, e) }),
		}}))
	}
	return gg.Column(gg.ContainerCfg{
		Sizing:   gg.FillFit,
		MaxWidth: 3*kit.CardWidth + 40,
		Color:    gg.CurrentTheme().ColorPanel,
		Radius:   gg.RadiusMedium,
		Padding:  gg.PaddingMedium,
		Spacing:  gg.SpacingSmall,
		Content:  content,
	})
}

// open lists what e counts.
func (p *Page) open(w *gg.Window, e stats.Entry) {
	back := func(*gg.Window) { p.list = nil }
	switch {
	case e.Accounts != nil:
		p.list = newAccounts(p.cl, e, back, p.Refresh)
	case e.Keys != nil:
		p.list = newKeys(p.cl, e, back)
	}
}
