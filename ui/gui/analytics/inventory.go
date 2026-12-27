// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows what there is today: coming key expiries, the servers and
// the kinds of keys.
package analytics

import (
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// The next expiries shown, and of them the ones already past.
const (
	mostExpiries = 5
	mostExpired  = 2
	// the height of a row of a list, and of a line of [Page.expiryCounts]
	rowHeight   = 40
	countHeight = 52
)

// expiryGroups are the values of the "expiry" filter of the public keys, in
// the order of the entries of the expiry section.
var expiryGroups = []string{"expired", "soon", "later", "never"}

// inventory is what there is today: expiries, servers and keys.
func (p *Page) inventory(s *stage.Stage, width float32, d *data) gg.View {
	views := []gg.View{s.Section(i18n.T("gui.analytics.inventory"))}
	if groups := p.expiryCounts(s, width, d); groups != nil {
		views = append(views, groups)
	}
	if width >= 620 {
		each := (width - within) / 2
		left, right := p.expiries(s, each, d), p.servers(s, each, d)
		left.Sizing, right.Sizing = gg.FixedFill, gg.FixedFill
		views = append(views, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(within), Content: []gg.View{gg.Column(left), gg.Column(right)}})))
	} else {
		views = append(views, gg.Column(p.expiries(s, width, d)), gg.Column(p.servers(s, width, d)))
	}
	views = append(views, gg.Column(p.keys(s, width, d)))
	return stage.Column(width, within, views...)
}

// nextExpiries are the keys that expire next, the newest expired ones first.
func nextExpiries(keys []client.PublicKey) []client.PublicKey {
	now := timeNow()
	var past, coming []client.PublicKey
	for _, k := range keys {
		switch client.KeyExpiry(k, now) {
		case client.ExpiryNever:
		case client.ExpiryPast:
			past = append(past, k)
		default:
			coming = append(coming, k)
		}
	}
	byDate := func(a, b client.PublicKey) int { return a.ExpiresAt.Compare(b.ExpiresAt) }
	slices.SortStableFunc(past, byDate)
	slices.SortStableFunc(coming, byDate)
	past = past[max(0, len(past)-mostExpired):]
	out := append(past, coming...)
	return out[:min(len(out), mostExpiries)]
}

// expiryCounts are how many keys there are of each kind of expiry, side by
// side, each leading to those keys; nil without keys.
func (p *Page) expiryCounts(s *stage.Stage, width float32, d *data) gg.View {
	entries := d.sections[secExpiry].Entries
	if len(d.keys) == 0 || len(entries) < len(expiryGroups) {
		return nil
	}
	columns := len(expiryGroups)
	if width < 620 {
		columns = 2
	}
	colors := []gg.Color{s.Bad, s.Warn, s.Colors.Text, s.Colors.Text}
	each := (width - float32(columns-1)) / float32(columns)
	var lines []gg.View
	for from := 0; from < len(expiryGroups); from += columns {
		var cells []gg.View
		for j := from; j < from+columns; j++ {
			group, n, color := expiryGroups[j], entries[j].Count, colors[j]
			if n == 0 {
				color = s.Muted
			}
			label := i18n.T("gui.analytics.group." + group)
			if j > from {
				cells = append(cells, s.LineDown(0))
			}
			views := []gg.View{s.Text(strconv.Itoa(n), color, 20, true), s.Text(s.Short(label, stage.SizeText, false, each-2*stage.Pad-12-s.TextWidth(strconv.Itoa(n), 20, true)), s.Muted, stage.SizeText, false)}
			if n == 0 {
				cells = append(cells, stage.ListLine(each, countHeight, views...))
				continue
			}
			cells = append(cells, s.ListRow(RowID(secExpiry, j), strconv.Itoa(n)+" "+label, each, countHeight, func(w *gg.Window) {
				kit.GoTo(w, kit.Place{Page: "publickeys", Filters: map[string][]string{"expiry": {group}}})
			}, views...))
		}
		lines = append(lines, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: countHeight, Sizing: gg.FixedFixed, Spacing: gg.NoSpacing, Content: cells})))
	}
	return gg.Column(s.Sheet(width, "", nil, lines...))
}

func (p *Page) expiries(s *stage.Stage, width float32, d *data) gg.ContainerCfg {
	inner := width - 32
	link := s.Button(stage.Button{ID: AllKeysID, Label: i18n.T("gui.analytics.all_keys"), Kind: stage.Link, Flush: true,
		Do: func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "publickeys"}) }})
	now := timeNow()
	var rows []gg.View
	for _, k := range nextExpiries(d.keys) {
		tone := stage.ToneMuted
		switch client.KeyExpiry(k, now) {
		case client.ExpiryPast:
			tone = stage.ToneBad
		case client.ExpirySoon:
			tone = stage.ToneWarn
		}
		date, _, _ := tags.ExpiryText(k.ExpiresAt)
		full := k.Comment
		if full == "" {
			full = k.Description
		}
		if full == "" {
			full = k.Algorithm
		}
		id := strconv.FormatInt(int64(k.Id), 10)
		name := s.Short(full, stage.SizeText, false, inner-2*12-s.PillWidth(date)-2)
		row := s.ListRow("expiry_"+id, full+": "+tags.ExpirySentence(k.ExpiresAt), width, rowHeight, func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "publickeys", Key: id}) },
			s.Text(name, s.Colors.Text, stage.SizeText, false), stage.Gap(), s.Hint("expiry_"+id+"_at", tags.Moment(k.ExpiresAt), s.Badge(date, tone)))
		if name != full {
			row = insight.Hover(s, "expiry_"+id+"_tip", full, row)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		rows = []gg.View{stage.Inset(width, 0, s.Paragraph(i18n.T("gui.analytics.no_expiries"), s.Muted, stage.SizeText, false, inner))}
	}
	return s.Sheet(width, i18n.T("gui.analytics.expiries"), link, rows...)
}

// bar is a count with its share of the largest one.
type bar struct {
	id, label, note, tip string
	n                    int
	color                gg.Color
	do                   func(*gg.Window)
}

// bars are rows of a card width wide, each a label, a bar and a count; a row
// leads to what it counts.
func bars(s *stage.Stage, width float32, list []bar) []gg.View {
	const spacing = 12
	most, label, number := 0, float32(0), float32(0)
	for _, b := range list {
		most = max(most, b.n)
		label = max(label, s.TextWidth(strings.TrimSpace(b.label+" "+b.note), stage.SizeText, false)+2)
		number = max(number, s.TextWidth(strconv.Itoa(b.n), stage.SizeText, false)+2)
	}
	inner := width - 2*stage.Pad
	label = min(label, inner*.45)
	room := inner - 2*spacing - label - number
	views := make([]gg.View, len(list))
	for i, b := range list {
		full := strings.TrimSpace(b.label + " " + b.note)
		short := s.Short(full, stage.SizeText, false, label)
		tip := b.tip
		if tip == "" && short != full {
			tip = full
		}
		var fill []gg.View
		if b.n > 0 {
			grown := stage.Grow(s.W, list[0].id, i)
			fill = append(fill, gg.Row(stage.Bare(gg.ContainerCfg{Width: max(4, room*grown*float32(b.n)/float32(most)), Height: 8, Sizing: gg.FixedFixed, Color: b.color, Radius: gg.RadiusPx(3)})))
		}
		cell := func(w float32, align gg.HorizontalAlign, content ...gg.View) gg.View {
			c := stage.Bare(gg.ContainerCfg{Width: w, Height: 16, Sizing: gg.FixedFixed, HAlign: align, VAlign: gg.VAlignMiddle, Content: content})
			stage.Seen(&c, list[0].id)
			return gg.Row(c)
		}
		content := []gg.View{cell(label, gg.HAlignLeft, s.Text(short, s.Colors.Text, stage.SizeText, false)), cell(room, gg.HAlignLeft, fill...),
			cell(number, gg.HAlignRight, s.Text(strconv.Itoa(b.n), s.Colors.Text, stage.SizeText, false))}
		row := stage.ListLine(width, rowHeight, content...)
		if b.do != nil {
			row = s.ListRow(b.id, full+": "+strconv.Itoa(b.n), width, rowHeight, b.do, content...)
		}
		if tip != "" {
			row = insight.Hover(s, b.id+"_tip", tip, row)
		}
		views[i] = row
	}
	return views
}

// entryBar is a row of a section as a bar that opens its list.
func (p *Page) entryBar(s *stage.Stage, id string, e stats.Entry) bar {
	colors := insight.Colors(s)
	b := bar{id: id, label: e.Label, n: e.Count, color: colors.Series1}
	if e.Tone == stats.Muted {
		b.color = colors.Inactive
	}
	if e.Tone == stats.Warn {
		// why it stands out; the bar keeps the color of its series
		b.tip = e.Explain
	}
	if e.Weak > 0 {
		b.note = i18n.T("gui.analytics.n_weak", e.Weak)
	}
	if e.Accounts != nil || e.Keys != nil {
		b.do = func(*gg.Window) { p.open(e) }
	}
	return b
}

func (p *Page) servers(s *stage.Stage, width float32, d *data) gg.ContainerCfg {
	var list []bar
	for j, e := range d.sections[secServers].Entries {
		if e.Accounts != nil {
			list = append(list, p.entryBar(s, RowID(secServers, j), e))
		}
	}
	content := bars(s, width, list)
	if len(list) == 0 {
		content = []gg.View{stage.Inset(width, 0, s.Paragraph(i18n.T("dashboard.no_servers"), s.Muted, stage.SizeText, false, width-2*stage.Pad))}
	}
	return s.Sheet(width, i18n.T("analytics.servers.title"), nil, content...)
}

// keys are the user keys by algorithm and the system keys by type.
func (p *Page) keys(s *stage.Stage, width float32, d *data) gg.ContainerCfg {
	var users, system []bar
	for j, e := range d.sections[secUserKeys].Entries {
		if e.Keys != nil {
			users = append(users, p.entryBar(s, RowID(secUserKeys, j), e))
		}
	}
	entries := d.sections[secSystemKeys].Entries
	for j, e := range entries {
		if e.Accounts != nil {
			system = append(system, p.entryBar(s, RowID(secSystemKeys, j), e))
		}
	}
	content := bars(s, width, users)
	if len(users) == 0 {
		content = []gg.View{stage.Inset(width, 8, s.Paragraph(i18n.T("gui.analytics.no_user_keys"), s.Muted, stage.SizeText, false, width-2*stage.Pad))}
	}
	switch {
	case len(system) == 1:
		e := entries[0]
		label, count := i18n.T("gui.analytics.system_all", e.Label), strconv.Itoa(e.Count)
		content = append(content, s.ListRow(RowID(secSystemKeys, 0), label+": "+count, width, rowHeight, func(*gg.Window) { p.open(e) },
			s.Text(label, s.Muted, stage.SizeText, false), stage.Gap(), s.Text(count, s.Colors.Text, stage.SizeText, false)))
	case len(system) > 1:
		content = append(append(content, s.SheetHead(width, i18n.T("analytics.system_keys.title"), nil)), bars(s, width, system)...)
	}
	return s.Sheet(width, i18n.T("analytics.user_keys.title"), nil, content...)
}
