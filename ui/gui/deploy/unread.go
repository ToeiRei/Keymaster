// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows which hosts could not be read or written, grouped by
// reason, with what helps.

package deploy

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// copyID copies the errors of reading, copyWritingID those of writing.
const (
	copyID        = "flow_copy"
	copyWritingID = "flow_copy_writing"
)

// problem is a reason and the hosts it kept from being reached.
type problem struct {
	failure  client.Failure
	accounts []client.Account
}

// problems groups accounts by why they failed, the most common reason first.
func problems(accounts []client.Account, errs map[client.AccountId]error) []problem {
	var out []problem
	for _, a := range accounts {
		failure := client.FailureOf(errs[a.Id])
		i := slices.IndexFunc(out, func(p problem) bool { return p.failure == failure })
		if i < 0 {
			i, out = len(out), append(out, problem{failure: failure})
		}
		out[i].accounts = append(out[i].accounts, a)
	}
	slices.SortStableFunc(out, func(a, b problem) int { return len(b.accounts) - len(a.accounts) })
	return out
}

// unreadCard tells which hosts could not be read and why; retry, if any, reads
// them again.
func (f *flow) unreadCard(s *stage.Stage, width float32, accounts []client.Account, retry func(*gg.Window)) gg.View {
	title := count("gui.flow.unread", len(accounts))
	if retry == nil {
		// the heading says so already
		title = ""
	}
	return f.problemCard(s, width, copyID, title, accounts, f.unreadErrs, retry)
}

// retryButton does retry; it is busy while the hosts are read again.
func (f *flow) retryButton(s *stage.Stage, kind stage.Kind, retry func(*gg.Window)) gg.View {
	b := stage.Button{ID: RetryID, Label: i18n.T("gui.flow.retry"), Kind: kind, Icon: stage.IconReload, Do: retry}
	if f.again {
		b.Label, b.Busy = i18n.T("gui.flow.retrying"), true
	}
	return s.Button(b)
}

// problemCard lists accounts that failed, by reason: what it means, what helps
// and, for each host, what it said. id is that of the button to copy it.
func (f *flow) problemCard(s *stage.Stage, width float32, id, title string, accounts []client.Account, errs map[client.AccountId]error, retry func(*gg.Window)) gg.View {
	const pad = 16
	inner := width - 2*pad
	var views []gg.View
	if title != "" {
		head := []gg.View{s.Text(s.Short(title, stage.SizeText, true, inner), s.Colors.Text, stage.SizeText, true), stage.Gap()}
		if retry != nil {
			head = append(head, f.retryButton(s, stage.Plain, retry))
		}
		views = append(views, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, MinHeight: 56, Sizing: gg.FixedFit, Padding: gg.PadVH(stage.Rest, pad), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: head})), s.Line())
	}
	for i, p := range problems(accounts, errs) {
		if i > 0 {
			views = append(views, s.Line())
		}
		views = append(views, f.problemView(s, width, id, p, errs))
	}
	label, icon := i18n.T("gui.flow.copy"), stage.IconCopy
	if f.copied == id {
		label, icon = i18n.T("gui.flow.copied"), stage.IconCheck
	}
	views = append(views, s.Line(), gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadVH(8, 8), HAlign: gg.HAlignEnd, Content: []gg.View{
		s.Button(stage.Button{ID: id, Label: label, Kind: stage.Quiet, Icon: icon, Do: func(w *gg.Window) {
			var plain strings.Builder
			for _, a := range accounts {
				if err := errs[a.Id]; err != nil {
					plain.WriteString(accountTitle(a) + ": " + err.Error() + "\n")
				}
			}
			w.SetClipboard(plain.String())
			f.copied = id
		}})}})))
	return gg.Column(s.Card(width, views...))
}

// Parts of a problem: hosts shown at first and the least width of one.
const (
	fewHosts  = 6
	hostWidth = 210
)

// problemView is a reason: how far Keymaster got, and the hosts it applies to.
// What a host said shows once one clicks it.
func (f *flow) problemView(s *stage.Stage, width float32, card string, p problem, errs map[client.AccountId]error) gg.View {
	inner, name := width-2*stage.Pad, string(p.failure)
	badge := accountCount(len(p.accounts))
	text := inner - 12 - s.PillWidth(badge)
	about := []gg.View{s.Paragraph(i18n.T("gui.failure."+name), s.Colors.Text, stage.SizeText, true, text)}
	if p.failure != client.FailureOther {
		about = append(about, s.Paragraph(i18n.T("gui.failure."+name+"_hint"), s.Muted, stage.SizeSmall, false, text))
	}
	parts := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(12),
		Content: []gg.View{stage.Column(text, 2, about...), s.Badge(badge, stage.ToneWarn)}}))}
	if way := run.WayTo(p.failure); way.Broken > 0 {
		parts = append(parts, way.View(s, inner))
	}

	more := card + "_more_" + name
	show := p.accounts
	if len(show) > fewHosts && !f.toggled[more] {
		show = show[:fewHosts]
	}
	parts = append(parts, f.hostGrid(s, inner, card, p, show))
	if a, ok := f.asked(p, show); ok && errs[a.Id] != nil {
		said := strings.Join(strings.Fields(errs[a.Id].Error()), " ")
		parts = append(parts, gg.Column(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, Color: s.Soft, Radius: gg.RadiusPx(8), Padding: gg.PadVH(10, 12), Spacing: gg.SpacingPx(2), Content: []gg.View{
			s.Text(s.Short(i18n.T("gui.flow.host_said", accountTitle(a)), stage.SizeSmall, true, inner-24), s.Colors.Text, stage.SizeSmall, true),
			s.Paragraph(said, s.Muted, stage.SizeSmall, false, inner-24)}})))
	}
	if len(p.accounts) > fewHosts {
		label, icon := i18n.T("gui.flow.show_more", len(p.accounts)-fewHosts), stage.IconDown
		if f.toggled[more] {
			label, icon = i18n.T("gui.flow.show_less"), stage.IconUp
		}
		parts = append(parts, s.Button(stage.Button{ID: more, Label: label, Icon: icon, Kind: stage.Link, FlushLeft: true, Do: f.toggle(more)}))
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadAll(stage.Pad), Spacing: gg.SpacingPx(16), Content: parts}))
}

// asked is the host of show whose words are open. Without a reason of its own
// a failure starts with those of the first.
func (f *flow) asked(p problem, show []client.Account) (client.Account, bool) {
	for _, a := range show {
		if f.said[p.failure] == a.Id {
			return a, true
		}
	}
	if _, chosen := f.said[p.failure]; !chosen && p.failure == client.FailureOther {
		return show[0], true
	}
	return client.Account{}, false
}

// hostGrid are the hosts side by side, each a button for what it said.
func (f *flow) hostGrid(s *stage.Stage, width float32, card string, p problem, accounts []client.Account) gg.View {
	const gap, tall = 8, 48
	columns := max(1, int((width+gap)/(hostWidth+gap)))
	each := (width - gap*float32(columns-1)) / float32(columns)
	open, isOpen := f.asked(p, accounts)
	var rows []gg.View
	for line := range slices.Chunk(accounts, columns) {
		var tiles []gg.View
		for _, a := range line {
			on := isOpen && open.Id == a.Id
			who := a.Username
			if a.Port != 0 && a.Port != 22 {
				who += " · " + strconv.Itoa(a.Port)
			}
			room := each - 2*12 - 18 - 10
			tiles = append(tiles, s.Choosable(fmt.Sprintf("%s_host_%d", card, a.Id), accountTitle(a), each, tall, on, func(*gg.Window) {
				if on {
					f.said[p.failure] = 0
				} else {
					f.said[p.failure] = a.Id
				}
			}, s.Icon(stage.IconAccount, 18, s.Warn), stage.Column(room, 0,
				s.Text(s.Short(a.Host, stage.SizeText, true, room), s.Colors.Text, stage.SizeText, true),
				s.Text(s.Short(who, stage.SizeSmall, false, room), s.Muted, stage.SizeSmall, false))))
		}
		rows = append(rows, stage.Row(width, gap, tiles...))
	}
	return stage.Column(width, gap, rows...)
}
