// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"fmt"
	"slices"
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

// kindOf is a failure in a word: whether the host was reached at all.
func kindOf(failure client.Failure) string {
	switch failure {
	case client.FailureName, client.FailureTimeout, client.FailureRoute, client.FailureRefused:
		return i18n.T("gui.flow.unreachable")
	case client.FailureLogin, client.FailureHostKey:
		return i18n.T("gui.flow.no_access")
	}
	return i18n.T("gui.flow.failed")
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

// problemView is a reason over the hosts it applies to, a few at first.
func (f *flow) problemView(s *stage.Stage, width float32, card string, p problem, errs map[client.AccountId]error) gg.View {
	const pad, tile, gap, few = 16, 36, 12, 4
	name := string(p.failure)
	badge := kindOf(p.failure)
	beside := width - 2*pad - tile - gap
	text := beside - gap - s.PillWidth(badge)
	about := []gg.View{s.Paragraph(i18n.T("gui.failure."+name), s.Colors.Text, stage.SizeText, true, text)}
	if p.failure != client.FailureOther {
		about = append(about, s.Paragraph(i18n.T("gui.failure."+name+"_hint"), s.Muted, stage.SizeSmall, false, text))
	}
	views := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(pad, pad, 8, pad), Spacing: gg.SpacingPx(gap),
		Content: []gg.View{s.Tile(failureIcon(p.failure), tile, s.Warn, s.WarnArea), stage.Column(text, 2, about...), s.Badge(badge, stage.ToneWarn)}}))}

	id := card + "_more_" + name
	show := p.accounts
	if len(show) > few+1 && !f.toggled[id] {
		show = show[:few]
	}
	for _, a := range show {
		lines := []gg.View{s.Text(s.Short(accountTitle(a), stage.SizeText, false, beside), s.Colors.Text, stage.SizeText, false)}
		if err := errs[a.Id]; err != nil {
			said := strings.Join(strings.Fields(err.Error()), " ")
			short := s.Short(said, stage.SizeSmall, false, beside)
			line := s.Text(short, s.Muted, stage.SizeSmall, false)
			if short != said {
				line = s.Hint(fmt.Sprintf("%s_error_%d", card, a.Id), said, line)
			}
			lines = append(lines, line)
		}
		views = append(views, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, pad, 0, pad+tile+gap), Content: []gg.View{
			gg.Column(stage.Bare(gg.ContainerCfg{Width: beside, Sizing: gg.FixedFit, Padding: gg.PadVH(6, 0), Spacing: gg.SpacingPx(1), Content: lines}))}})))
	}
	if len(p.accounts) > few+1 {
		label := i18n.T("gui.flow.show_more", len(p.accounts)-few)
		if f.toggled[id] {
			label = i18n.T("gui.flow.show_less")
		}
		views = append(views, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, pad, 8, pad+tile+gap-4),
			Content: []gg.View{s.Button(stage.Button{ID: id, Label: label, Kind: stage.Link, Do: f.toggle(id)})}})))
	} else {
		views = append(views, stage.Row(width, 0, stage.Cell(6, stage.Row(0, 0))))
	}
	return stage.Column(width, 0, views...)
}
