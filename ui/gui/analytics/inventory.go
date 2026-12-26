// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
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
)

// The next expiries shown, and of them the ones already past.
const (
	mostExpiries = 5
	mostExpired  = 2
)

// expiryGroups are the values of the "expiry" filter of the public keys, in
// the order of the entries of the expiry section.
var expiryGroups = []string{"expired", "soon", "later", "never"}

// inventory is what there is today: expiries, servers and keys.
func (p *Page) inventory(s *stage.Stage, width float32, d *data) gg.View {
	views := []gg.View{s.Section(i18n.T("analytics.inventory"))}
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

func panel(s *stage.Stage, width float32, title string, end gg.View, views ...gg.View) gg.ContainerCfg {
	head := []gg.View{s.Text(title, s.Colors.Text, stage.SizeText, true), stage.Gap()}
	if end != nil {
		head = append(head, end)
	}
	c := s.Card(width, append([]gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: width - 32, Height: 24, Sizing: gg.FixedFixed, VAlign: gg.VAlignMiddle, Content: head}))}, views...)...)
	c.Padding, c.Spacing = gg.PadAll(16), gg.SpacingPx(8)
	return c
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

func (p *Page) expiries(s *stage.Stage, width float32, d *data) gg.ContainerCfg {
	inner := width - 32
	const pad = 8
	link := s.Button(stage.Button{ID: AllKeysID, Label: i18n.T("analytics.all_keys"), Kind: stage.Link,
		Do: func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "publickeys"}) }})
	now := timeNow()
	var rows []gg.View
	for i, k := range nextExpiries(d.keys) {
		if i > 0 {
			rows = append(rows, s.Line())
		}
		tone := stage.ToneMuted
		switch client.KeyExpiry(k, now) {
		case client.ExpiryPast:
			tone = stage.ToneBad
		case client.ExpirySoon:
			tone = stage.ToneWarn
		}
		date := insight.Date(k.ExpiresAt)
		full := k.Comment
		if full == "" {
			full = k.Description
		}
		if full == "" {
			full = k.Algorithm
		}
		id := strconv.FormatInt(int64(k.Id), 10)
		name := s.Short(full, stage.SizeText, false, inner-2*12-s.PillWidth(date))
		row := s.RowButton("expiry_"+id, full+": "+date, inner+2*pad, 36, false, func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "publickeys", Key: id}) },
			s.Text(name, s.Colors.Text, stage.SizeText, false), stage.Gap(), s.Badge(date, tone))
		if name != full {
			row = insight.Hover(s, "expiry_"+id+"_tip", full, row)
		}
		rows = append(rows, stage.Outset(inner, pad, row))
	}
	if len(rows) == 0 {
		rows = []gg.View{s.Paragraph(i18n.T("analytics.no_expiries"), s.Muted, stage.SizeText, false, inner)}
	}
	views := []gg.View{stage.Column(inner, 0, rows...)}
	// how many there are of each kind of expiry, leading to those keys
	var groups []gg.View
	for j, e := range d.sections[secExpiry].Entries {
		if e.Count == 0 || j >= len(expiryGroups) {
			continue
		}
		group := expiryGroups[j]
		groups = append(groups, s.Button(stage.Button{ID: RowID(secExpiry, j), Label: i18n.T("analytics.group."+group, e.Count), Kind: stage.Quiet,
			Do: func(w *gg.Window) {
				kit.GoTo(w, kit.Place{Page: "publickeys", Filters: map[string][]string{"expiry": {group}}})
			}}))
	}
	if len(groups) > 0 {
		views = append(views, stage.Gap(), stage.Outset(inner, 12, stage.Flow(inner+24, 4, groups...)))
	}
	return panel(s, width, i18n.T("analytics.expiries"), link, views...)
}

// bar is a count with its share of the largest one.
type bar struct {
	id, label, note, tip string
	n                    int
	color                gg.Color
	do                   func(*gg.Window)
}

// bars are rows of label, bar and count; a row leads to what it counts.
func bars(s *stage.Stage, width float32, list []bar) gg.View {
	const pad, spacing, number = 8, 12, 32
	most, label := 0, float32(0)
	for _, b := range list {
		most = max(most, b.n)
		label = max(label, s.TextWidth(strings.TrimSpace(b.label+" "+b.note), stage.SizeText, false)+2)
	}
	label = min(label, width*.45)
	room := width - 2*spacing - label - number
	width += 2 * pad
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
			fill = append(fill, gg.Row(stage.Bare(gg.ContainerCfg{Width: max(4, room*float32(b.n)/float32(most)), Height: 14, Sizing: gg.FixedFixed, Color: b.color, Radius: gg.RadiusPx(3)})))
		}
		cell := func(w float32, align gg.HorizontalAlign, content ...gg.View) gg.View {
			return gg.Row(stage.Bare(gg.ContainerCfg{Width: w, Height: 16, Sizing: gg.FixedFixed, HAlign: align, VAlign: gg.VAlignMiddle, Content: content}))
		}
		content := []gg.View{cell(label, gg.HAlignLeft, s.Text(short, s.Colors.Text, stage.SizeText, false)), cell(room, gg.HAlignLeft, fill...),
			cell(number, gg.HAlignRight, s.Text(strconv.Itoa(b.n), s.Colors.Text, stage.SizeText, false))}
		var row gg.View
		if b.do == nil {
			row = gg.Row(stage.Bare(gg.ContainerCfg{ID: b.id, Width: width, Height: 32, Sizing: gg.FixedFixed, Padding: gg.PadVH(8, pad), Spacing: gg.SpacingPx(spacing), VAlign: gg.VAlignMiddle, Content: content}))
		} else {
			row = s.RowButton(b.id, full+": "+strconv.Itoa(b.n), width, 32, false, b.do, content...)
		}
		if tip != "" {
			row = insight.Hover(s, b.id+"_tip", tip, row)
		}
		views[i] = row
	}
	return stage.Outset(width-2*pad, pad, stage.Column(width, 0, views...))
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
		b.note = i18n.T("analytics.n_weak", e.Weak)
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
	content := bars(s, width-32, list)
	if len(list) == 0 {
		content = s.Paragraph(i18n.T("dashboard.no_servers"), s.Muted, stage.SizeText, false, width-32)
	}
	return panel(s, width, i18n.T("analytics.servers.title"), nil, content)
}

// keys are the user keys by algorithm and the system keys by type.
func (p *Page) keys(s *stage.Stage, width float32, d *data) gg.ContainerCfg {
	inner := width - 32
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
	content := []gg.View{bars(s, inner, users)}
	if len(users) == 0 {
		content = []gg.View{s.Paragraph(i18n.T("analytics.no_user_keys"), s.Muted, stage.SizeText, false, inner)}
	}
	switch {
	case len(system) == 1:
		e := entries[0]
		label, count := i18n.T("analytics.system_all", e.Label), strconv.Itoa(e.Count)
		content = append(content, s.Line(), stage.Outset(inner, 8, s.RowButton(RowID(secSystemKeys, 0), label+": "+count, inner+16, 32, false, func(*gg.Window) { p.open(e) },
			s.Text(label, s.Muted, stage.SizeText, false), stage.Gap(), s.Text(count, s.Colors.Text, stage.SizeText, false))))
	case len(system) > 1:
		content = append(content, s.Line(), s.Text(i18n.T("analytics.system_keys.title"), s.Colors.Text, stage.SizeText, true), bars(s, inner, system))
	}
	return panel(s, width, i18n.T("analytics.user_keys.title"), nil, content...)
}
