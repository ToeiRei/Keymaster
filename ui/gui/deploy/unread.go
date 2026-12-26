// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the card of the unread hosts.
const (
	detailsID = "flow_details"
	copyID    = "flow_copy"
)

// problem is a reason and the hosts it keeps from being read.
type problem struct {
	failure  client.Failure
	accounts []client.Account
}

// problems groups accounts by why they could not be read.
func (f *flow) problems(accounts []client.Account) []problem {
	var out []problem
	for _, a := range accounts {
		failure := client.FailureOf(f.unreadErrs[a.Id])
		found := false
		for i := range out {
			if out[i].failure == failure {
				out[i].accounts, found = append(out[i].accounts, a), true
			}
		}
		if !found {
			out = append(out, problem{failure, []client.Account{a}})
		}
	}
	return out
}

// unreadCard tells which hosts could not be read and why, in plain words;
// the errors themselves are a click away. retry reads again.
func (f *flow) unreadCard(s *stage.Stage, width float32, accounts []client.Account, retry func(*gg.Window)) gg.View {
	const pad, most = 16, 6
	again := stage.Button{ID: RetryID, Label: i18n.T("gui.flow.retry"), Icon: stage.IconReload, Do: retry}
	if f.again {
		again.Label, again.Busy = i18n.T("gui.flow.retrying"), true
	}
	// the wider of the two labels, so the title does not move
	beside := 24 + max(s.ButtonWidth(i18n.T("gui.flow.retry")), s.ButtonWidth(i18n.T("gui.flow.retrying")))
	inner := width - 2*pad - 36 - 12
	title := count("gui.flow.unread", len(accounts))
	head := []gg.View{s.Tile(stage.IconWarn, 36, s.Warn, s.WarnArea)}
	if width < 480 {
		head = append(head, stage.Column(inner, 8, s.Paragraph(title, s.Colors.Text, stage.SizeText, true, inner), s.Button(again)))
	} else {
		head = append(head, stage.Row(inner-beside-24, 0, s.Paragraph(title, s.Colors.Text, stage.SizeText, true, inner-beside-24)), stage.Gap(), s.Button(again))
	}
	views := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadAll(pad), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: head}))}

	for _, p := range f.problems(accounts) {
		text := []gg.View{s.Paragraph(i18n.T("gui.failure."+string(p.failure)), s.Colors.Text, stage.SizeText, true, inner)}
		if p.failure != client.FailureOther {
			text = append(text, s.Paragraph(i18n.T("gui.failure."+string(p.failure)+"_hint"), s.Muted, stage.SizeSmall, false, inner))
		}
		var chips []gg.View
		for _, a := range p.accounts[:min(most, len(p.accounts))] {
			chips = append(chips, s.Label(s.Short(accountTitle(a), stage.SizeSmall, false, inner-20)))
		}
		if more := p.accounts[len(chips):]; len(more) > 0 {
			chips = append(chips, s.Pill("flow_more_"+string(p.failure), "+"+strconv.Itoa(len(more)), names(more), s.Muted, s.Soft))
		}
		text = append(text, gg.Wrap(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, Padding: gg.NewPadding(6, 0, 0, 0), Spacing: gg.SpacingPx(6), Content: chips})))
		views = append(views, s.Line(), gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(12, pad, 14, pad+48), Content: []gg.View{stage.Column(inner, 2, text...)}})))
	}

	open := f.toggled[detailsID]
	views = append(views, s.Line(), s.Disclosure(detailsID, "", i18n.T("gui.flow.details"), width, open, f.toggle(detailsID)))
	if open {
		views = append(views, f.errorsView(s, width, accounts))
	}
	return gg.Column(s.Card(width, views...))
}

// errorsView shows the errors as they came, to read, or to copy for whoever
// looks after the hosts.
func (f *flow) errorsView(s *stage.Stage, width float32, accounts []client.Account) gg.View {
	inner := width - 32
	var views []gg.View
	var plain strings.Builder
	for _, a := range accounts {
		err := f.unreadErrs[a.Id]
		if err == nil {
			continue
		}
		plain.WriteString(accountTitle(a) + ": " + err.Error() + "\n")
		views = append(views, stage.Column(inner, 2, s.Text(s.Short(accountTitle(a), stage.SizeSmall, true, inner), s.Colors.Text, stage.SizeSmall, true),
			s.Paragraph(err.Error(), s.Muted, stage.SizeSmall, false, inner)))
	}
	label := i18n.T("gui.flow.copy")
	if f.copied {
		label = i18n.T("gui.flow.copied")
	}
	views = append(views, s.Button(stage.Button{ID: copyID, Label: label, Icon: stage.IconCopy, Do: func(w *gg.Window) {
		w.SetClipboard(plain.String())
		f.copied = true
	}}))
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Color: s.Soft, Radius: gg.NoRadius, Padding: gg.PadAll(16), Spacing: gg.SpacingPx(12), Content: views}))
}
