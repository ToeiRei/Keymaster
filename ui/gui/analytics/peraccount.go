// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows how many deploys and verifies each account had, as bars
// with the busiest first.
package analytics

import (
	"cmp"
	"slices"
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// mostAccounts is how many accounts are listed before the rest is unfolded.
const mostAccounts = 30

// perRow is an account with its operations; deleted accounts share one row.
type perRow struct {
	id   client.AccountId
	name string
	n    int
	// hint tells that the host did not answer lately, see [insight.NotReached]
	hint string
}

// perRows counts the operations of the chosen kind by account, most first.
func (p *Page) perRows(d *data, ops []insight.Op) []perRow {
	hints := map[client.AccountId]string{}
	for _, h := range d.health {
		hints[h.Account] = insight.NotReached(h)
	}
	n := map[string]int{}
	for _, op := range ops {
		if ofKind(op, p.kind) {
			n[op.Account]++
		}
	}
	rows := make([]perRow, 0, len(d.accounts)+1)
	for _, a := range d.accounts {
		key := insight.AccountKey(a.Id)
		rows = append(rows, perRow{a.Id, a.Address(), n[key], hints[a.Id]})
		delete(n, key)
	}
	slices.SortStableFunc(rows, func(a, b perRow) int {
		return cmp.Or(cmp.Compare(b.n, a.n), cmp.Compare(a.name, b.name))
	})
	gone := 0
	for _, c := range n {
		gone += c
	}
	if gone > 0 {
		rows = append(rows, perRow{name: i18n.T("gui.analytics.deleted"), n: gone})
	}
	return rows
}

// perAccount is the operations of each account as bars, in two columns. A
// click shows one account alone, or all again.
func (p *Page) perAccount(s *stage.Stage, width float32, d *data, ops []insight.Op) gg.View {
	rows := p.perRows(d, ops)
	most := 0
	for _, r := range rows {
		most = max(most, r.n)
	}
	total := len(rows)
	if !p.allAccounts && total > mostAccounts {
		rows = rows[:mostAccounts]
	}
	const between = 24
	columns, each := 1, width
	if width >= 700 {
		columns, each = 2, (width-between)/2
	}
	bar := insight.Colors(s).Series1
	if p.kind == kindFailed {
		bar = insight.Colors(s).Bad
	}
	// the names get the room they need, the bars the rest
	name := float32(0)
	for _, r := range rows {
		name = max(name, s.TextWidth(r.name, stage.SizeText, false)+2)
	}
	name = min(name, each-3*perSpacing-perMark-perNumber-leastBar)
	half := (len(rows) + columns - 1) / columns
	lists := make([]gg.View, columns)
	for c := range lists {
		var views []gg.View
		for i, r := range rows[min(c*half, len(rows)):min((c+1)*half, len(rows))] {
			views = append(views, p.perAccountRow(s, each+2*perPad, name, r, most, bar, stage.Grow(s.W, "per_account", i)))
		}
		lists[c] = stage.Outset(each, perPad, stage.Column(each+2*perPad, 0, views...))
	}
	views := []gg.View{s.Text(i18n.T("gui.analytics.per_account"), s.Colors.Text, stage.SizeText, true),
		gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(between), Content: lists}))}
	if total > len(rows) {
		views = append(views, s.Button(stage.Button{ID: AllAccountsID, Label: i18n.T("gui.analytics.show_all", total), Kind: stage.Quiet,
			Do: func(*gg.Window) { p.allAccounts = true }}))
	}
	return stage.Column(width, 8, views...)
}

// The parts of a row of the list; the bar is at least leastBar wide.
const (
	perPad, perSpacing, perMark, perNumber = 8, 8, 16, 28
	leastBar                               = 40
)

// grown is how much of the bar is there yet.
func (p *Page) perAccountRow(s *stage.Stage, width, name float32, r perRow, most int, bar gg.Color, grown float32) gg.View {
	room := width - 2*perPad - 3*perSpacing - name - perMark - perNumber
	text := s.Colors.Text
	if r.n == 0 {
		text = s.Muted
	}
	short := s.Short(r.name, stage.SizeText, false, name)
	cell := func(w float32, align gg.HorizontalAlign, views ...gg.View) gg.View {
		c := stage.Bare(gg.ContainerCfg{Width: w, Height: 16, Sizing: gg.FixedFixed, HAlign: align, VAlign: gg.VAlignMiddle, Content: views})
		stage.Seen(&c, "per_account")
		return gg.Row(c)
	}
	var fill []gg.View
	if r.n > 0 {
		fill = append(fill, gg.Row(stage.Bare(gg.ContainerCfg{Width: max(4, room*grown*float32(r.n)/float32(most)), Height: 8, Sizing: gg.FixedFixed, Color: bar, Radius: gg.RadiusPx(3)})))
	}
	var sign []gg.View
	if r.hint != "" {
		sign = append(sign, insight.Hover(s, "per_"+insight.AccountKey(r.id)+"_off", r.hint, s.Icon(stage.IconOff, perMark-2, s.Muted)))
	}
	count := strconv.Itoa(r.n)
	views := []gg.View{cell(name, gg.HAlignLeft, s.Text(short, text, stage.SizeText, false)), cell(room, gg.HAlignLeft, fill...), cell(perMark, gg.HAlignCenter, sign...),
		cell(perNumber, gg.HAlignRight, s.Text(count, text, stage.SizeText, false))}
	var row gg.View
	if r.id == 0 {
		row = gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Height: 32, Padding: gg.PadVH(8, perPad), Spacing: gg.SpacingPx(perSpacing), VAlign: gg.VAlignMiddle, Content: views}))
	} else {
		id := r.id
		row = s.RowButton("per_"+insight.AccountKey(id), r.name+": "+count, width, 32, p.account == id, func(*gg.Window) {
			if p.account == id {
				p.account = 0
			} else {
				p.account = id
			}
		}, stage.Row(width-2*perPad, perSpacing, views...))
	}
	if short != r.name {
		row = insight.Hover(s, "per_"+insight.AccountKey(r.id)+"_tip", r.name, row)
	}
	return row
}
