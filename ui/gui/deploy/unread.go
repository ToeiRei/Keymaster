// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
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

// failureIcon is a picture of a failure.
func failureIcon(failure client.Failure) string {
	switch failure {
	case client.FailureName:
		return stage.IconSearch
	case client.FailureTimeout:
		return stage.IconLog
	case client.FailureRoute, client.FailureRefused:
		return stage.IconOff
	case client.FailureLogin:
		return stage.IconKey
	case client.FailureHostKey:
		return stage.IconVerify
	}
	return stage.IconWarn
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

// Parts of a problem: hosts shown at first, the least width of one, and the
// circle of a step of the way.
const (
	fewHosts  = 6
	hostWidth = 210
	stepSize  = 32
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
	if at := brokenAt(p.failure); at > 0 {
		parts = append(parts, wayView(s, inner, at, failureIcon(p.failure)))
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
		label := i18n.T("gui.flow.show_more", len(p.accounts)-fewHosts)
		if f.toggled[more] {
			label = i18n.T("gui.flow.show_less")
		}
		parts = append(parts, s.Button(stage.Button{ID: more, Label: label, Kind: stage.Link, FlushLeft: true, Do: f.toggle(more)}))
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

// brokenAt is the step of [wayView] a failure happened at, 0 if unknown.
func brokenAt(failure client.Failure) int {
	switch failure {
	case client.FailureName:
		return 1
	case client.FailureTimeout, client.FailureRoute:
		return 2
	case client.FailureRefused, client.FailureHostKey:
		return 3
	case client.FailureLogin:
		return 4
	}
	return 0
}

// wayView draws the way from Keymaster to a host: the steps that went well,
// the one at which it broke, with icon, and those it never came to.
func wayView(s *stage.Stage, width float32, at int, icon string) gg.View {
	steps := []struct{ icon, label string }{
		{stage.IconHome, "Keymaster"},
		{stage.IconSearch, i18n.T("gui.way.name")},
		{stage.IconGlobe, i18n.T("gui.way.network")},
		{stage.IconAccount, "SSH"},
		{stage.IconKey, i18n.T("gui.way.login")},
	}
	each := width / float32(len(steps))
	// a line is drawn in one piece: halves would show where they meet
	length := each - stepSize - 8
	line := func(c gg.Color, broken bool) gg.View {
		if !broken {
			return gg.Row(stage.Bare(gg.ContainerCfg{Width: length, Height: 2, Sizing: gg.FixedFixed, Color: c, Radius: gg.RadiusPx(1)}))
		}
		var dashes []gg.View
		for range int(length / 8) {
			dashes = append(dashes, gg.Row(stage.Bare(gg.ContainerCfg{Width: 4, Height: 2, Sizing: gg.FixedFixed, Color: c, Radius: gg.RadiusPx(1)})))
		}
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: length, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(4), HAlign: gg.HAlignCenter, Content: dashes}))
	}

	var way, labels []gg.View
	for i, step := range steps {
		circle := stage.Bare(gg.ContainerCfg{Width: stepSize, Height: stepSize, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(stepSize / 2), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle})
		fg, label := s.Muted, s.Muted
		switch {
		case i < at:
			circle.Color, fg, step.icon = s.GoodArea, s.Good, cmp.Or(map[bool]string{true: stage.IconCheck}[i > 0], step.icon)
		case i == at:
			circle.Color, circle.ColorBorder, circle.SizeBorder, fg, label, step.icon = s.WarnArea, s.Warn, gg.BorderPx(1.5), s.Warn, s.Colors.Text, icon
		default:
			circle.ColorBorder, circle.SizeBorder = s.Colors.Line, gg.BorderPx(1)
		}
		circle.Content = []gg.View{s.Icon(step.icon, 16, fg)}
		if i > 0 {
			c := s.Colors.Line
			switch {
			case i < at:
				c = s.Good
			case i == at:
				c = s.Warn
			}
			way = append(way, line(c, i == at))
		}
		way = append(way, gg.Row(circle))
		labels = append(labels, gg.Row(stage.Bare(gg.ContainerCfg{Width: each, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Content: []gg.View{
			s.Text(s.Short(step.label, stage.SizeSmall, i == at, each), label, stage.SizeSmall, i == at)}})))
	}
	return stage.Column(width, 6,
		gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(4), Content: way})),
		gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.NoSpacing, Content: labels})))
}
