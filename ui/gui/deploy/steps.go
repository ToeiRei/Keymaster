// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the controls.
const (
	CloseID   = "flow_close"
	ScopeID   = "flow_scope"
	TagsID    = "flow_tags"
	StartID   = "flow_start"
	CancelID  = "flow_cancel"
	BackID    = "flow_back"
	NextID    = "flow_next"
	ViewID    = "flow_view"
	ReloadID  = "flow_reload"
	RetryID   = "flow_retry"
	KeepID    = "flow_keep"
	DoneID    = "flow_done"
	RestID    = "flow_rest"
	releaseID = "flow_release"
	resetID   = "flow_reset"
	listID    = "flow_list"
	spinnerID = "flow_spinner"
)

// Values of the scope: accounts with changes, or all.
const (
	ScopeDirty = "dirty"
	ScopeAll   = "all"
)

// text is the text called name of the flow's kind.
func (f *flow) text(name string, args ...any) string {
	if f.kind == Verify {
		return i18n.T("gui.flow.verify_"+name, args...)
	}
	return i18n.T("gui.flow.deploy_"+name, args...)
}

// count is the text called name for n things: name_one or name_many.
func count(name string, n int) string {
	if n == 1 {
		return i18n.T(name + "_one")
	}
	return i18n.T(name+"_many", n)
}

func accountCount(n int) string { return count("gui.flow.accounts", n) }

// names joins the names of accounts, at most a few.
func names(accounts []client.Account) string {
	const most = 12
	var out []string
	for _, a := range accounts[:min(most, len(accounts))] {
		out = append(out, accountTitle(a))
	}
	if more := len(accounts) - most; more > 0 {
		out = append(out, "+"+strconv.Itoa(more))
	}
	return strings.Join(out, ", ")
}

// *[flow] implements [kit.Page]
var _ kit.Page = (*flow)(nil)

// View is the whole window.
func (f *flow) View(w *gg.Window) gg.View {
	s := stage.New(w)
	frame := stage.Frame{
		ID:      frames[f.step],
		Title:   "Keymaster",
		Steps:   []string{f.text("step1"), f.text("step2"), f.text("step3")},
		Width:   min(s.Width-48, 560),
		Spacing: 24,
		OnClick: stage.ClosePopups,
	}
	if f.step != deploying {
		frame.Close = stage.Button{ID: CloseID, Label: i18n.T("gui.flow.close"), Do: f.close}
	}
	switch f.step {
	case choosing:
		frame.Content = f.chooseView(s, frame.Width)
	case comparing:
		frame.Step = 1
		frame.Content = f.runView(s, frame.Width)
	case reviewing:
		frame.Step = 1
		if f.kind == Verify {
			frame.Step = 3
		}
		frame.Width, frame.Spacing = min(s.Width-48, 760), 16
		frame.Content = f.reviewView(s, frame.Width)
		frame.Foot = s.Foot(f.footView(s, frame.Width))
	case deploying:
		frame.Step = 2
		frame.Content = f.runView(s, frame.Width)
	case finished:
		frame.Step = 3
		if slices.ContainsFunc(f.targets, func(a client.Account) bool { return !f.deployed[a.Id] }) {
			frame.Step = 2
		}
		frame.Content = f.finishedView(s, frame.Width)
	}
	return s.Frame(frame)
}

// chooseView asks for the accounts.
func (f *flow) chooseView(s *stage.Stage, width float32) []gg.View {
	head := s.Heading(width, f.startPicture(s), f.text("choose_title"), f.text("choose_text"))
	if f.err != nil {
		return []gg.View{s.Heading(width, donePicture(s, bad), i18n.T("gui.flow.load_failed"), f.err.Error()),
			s.Button(stage.Button{ID: RetryID, Label: i18n.T("gui.flow.retry"), Do: f.load})}
	}
	if !f.loaded && f.picked == nil {
		return []gg.View{head, s.Text(i18n.T("crud.loading", i18n.T("menu.accounts")), s.Muted, stage.SizeText, false)}
	}
	accounts := f.chosen()
	filter := f.filterView(s, width)
	if len(accounts) == 0 {
		title, text, reset := f.text("clean_title"), f.text("clean_text"), gg.View(nil)
		picture := good
		switch {
		case len(f.tags) > 0:
			picture = warn
			title, text = i18n.T("gui.flow.no_tagged_title"), i18n.T("gui.flow.no_tagged_text")
			reset = s.Button(stage.Button{ID: resetID, Label: i18n.T("gui.flow.reset_tags"), Do: func(*gg.Window) { f.tags = nil }})
		case len(f.data.accounts) == 0:
			picture = warn
			title, text = i18n.T("gui.flow.no_accounts_title"), i18n.T("gui.flow.no_accounts_text")
		}
		return present(filter, s.Heading(width, donePicture(s, picture), title, text), reset)
	}
	n := accountCount(len(accounts))
	label := i18n.T("gui.flow.deploy_start")
	if f.kind == Verify {
		label = count("gui.flow.verify_start", len(accounts))
	}
	return []gg.View{head, filter, f.accountList(s, accounts, width),
		stage.Row(width, 8, s.Text(n, s.Muted, stage.SizeText, false), stage.Gap(),
			s.Button(stage.Button{ID: StartID, Label: label, Kind: stage.Primary, Do: func(w *gg.Window) { f.compare(w, f.chosen()) }}))}
}

// present are the views that are not nil.
func present(views ...gg.View) []gg.View {
	return slices.DeleteFunc(views, func(v gg.View) bool { return v == nil })
}

// filterView chooses the accounts by scope and tags, or tells that they are
// chosen already.
func (f *flow) filterView(s *stage.Stage, width float32) gg.View {
	if f.picked != nil {
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Color: s.Selected, Radius: gg.RadiusPx(8), Padding: gg.NewPadding(6, 6, 6, 16), VAlign: gg.VAlignMiddle, Content: []gg.View{
			s.Text(i18n.T("gui.flow.your_choice"), s.Colors.Text, stage.SizeText, true), stage.Gap(),
			s.Button(stage.Button{ID: releaseID, Label: i18n.T("gui.flow.other_accounts"), Kind: stage.Quiet, Do: func(*gg.Window) { f.picked = nil }})}}))
	}
	scopes := []stage.Option{
		{Value: ScopeDirty, Label: i18n.T("gui.flow.scope_dirty", len(f.data.dirty))},
		{Value: ScopeAll, Label: i18n.T("gui.flow.scope_all", len(f.data.accounts))},
	}
	scope := ScopeDirty
	if f.all {
		scope = ScopeAll
	}
	segment := s.Segment(ScopeID, scopes, scope, width, func(_ *gg.Window, v string) { f.all = v == ScopeAll })
	// tags only keys have would find nothing
	var options []stage.Option
	for _, t := range f.data.tags {
		if t.Accounts == 0 {
			continue
		}
		hue, _ := kit.Hue(client.TagColor(t.Name, t.Color))
		options = append(options, stage.Option{Value: t.Name, Label: t.Name, Color: hue, Note: strconv.Itoa(t.Accounts)})
	}
	if len(options) == 0 {
		return segment
	}
	menu := func(width float32) gg.View {
		return s.Picker(stage.Picker{ID: TagsID, Label: i18n.T("menu.tags"), Empty: i18n.T("gui.flow.all_tags"), Icon: stage.IconTag, Options: options, Values: f.tags, Many: true, Search: len(options) > 8, Width: width,
			Pick: func(_ *gg.Window, tags []string) { f.tags = tags }})
	}
	left := s.SegmentWidth(scopes)
	if width-left < 200 {
		return stage.Column(width, 8, segment, menu(width))
	}
	return stage.Row(width, 16, segment, menu(width-left-16))
}

// accountList shows what was chosen.
func (f *flow) accountList(s *stage.Stage, accounts []client.Account, width float32) gg.View {
	const rowHeight, tile, most = 60, 36, 5
	var rows []gg.View
	for i, a := range accounts {
		if i > 0 {
			rows = append(rows, s.Line())
		}
		inner := width - 32 - tile - 12
		lines := []gg.View{s.Text(s.Short(accountTitle(a), stage.SizeText, true, inner), s.Colors.Text, stage.SizeText, true)}
		if sub := accountSubtitle(a); sub != "" {
			lines = append(lines, s.Text(s.Short(sub, stage.SizeSmall, false, inner), s.Muted, stage.SizeSmall, false))
		}
		rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: rowHeight, Sizing: gg.FixedFixed, Padding: gg.PadVH(0, 16), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle,
			Content: []gg.View{s.Tile(stage.IconAccount, tile, s.Accent, s.Selected), stage.Column(inner, 2, lines...)}})))
	}
	card := s.Card(width, rows...)
	if len(accounts) > most {
		// half a row more shows that it goes on
		card = s.ScrollList(card, listID, rowHeight*most+4)
	}
	return gg.Column(card)
}

// accountTitle and accountSubtitle name an account: its address, and what
// else is known of it.
func accountTitle(a client.Account) string { return a.Address() }

func accountSubtitle(a client.Account) string {
	parts := slices.DeleteFunc([]string{a.Description, strings.Join(a.Tags, ", ")}, func(s string) bool { return s == "" })
	return strings.Join(parts, " · ")
}

// runView shows the progress of the run per host.
func (f *flow) runView(s *stage.Stage, width float32) []gg.View {
	total, done := len(f.targets), f.done()
	title, text, progress := f.text("compare_title"), f.text("compare_text"), i18n.T("gui.flow.read_of", done, total)
	if f.step == deploying {
		title, text, progress = count("gui.flow.deploying", total), i18n.T("gui.flow.deploying_text"), i18n.T("gui.flow.deployed_of", done, total)
	}
	if f.cancelled {
		progress = i18n.T("deploy.op_cancelling")
	}
	cancel := stage.Button{ID: CancelID, Label: i18n.T("crud.btn_cancel"), Do: f.stop}
	if f.step == comparing {
		// a deploy takes a deliberate press
		cancel.OnEscape = f.stop
	}
	if f.cancelled {
		cancel.Do = nil
	}
	return []gg.View{s.Heading(width, f.startPicture(s), title, text),
		stage.Column(width, 8, s.Text(progress, s.Colors.Text, stage.SizeText, false), s.Progress(width, title, done, total)),
		f.hostsView(s, width), s.Button(cancel)}
}

// hostsView lists the targets with their state, in two columns if there are
// many; of very many only those that are busy or failed.
func (f *flow) hostsView(s *stage.Stage, width float32) gg.View {
	const single, most = 6, 16
	hosts := f.targets
	if len(hosts) > most {
		hosts = nil
		for _, a := range f.targets {
			if st := f.state(a); (st == busy || st == broken) && len(hosts) < most {
				hosts = append(hosts, a)
			}
		}
	}
	two := len(f.targets) > single && width >= 480
	wide := min(width, 320)
	switch {
	case two:
		wide = (width - 24) / 2
	case len(f.targets) > single:
		wide = width
	}
	rows := make([]gg.View, len(hosts))
	for i, a := range hosts {
		st := f.state(a)
		c := s.Colors.Text
		var sign gg.View
		switch st {
		case succeeded:
			sign = s.Icon(stage.IconCheck, 18, s.Good)
		case broken:
			sign = s.Icon(stage.IconWarn, 18, s.Warn)
		case busy:
			sign = s.Spinner(fmt.Sprintf("%s_%d", spinnerID, a.Id), f.phase)
		default:
			sign, c = stage.Dot(s.Control), s.Muted
		}
		rows[i] = gg.Row(stage.Bare(gg.ContainerCfg{Width: wide, Height: 32, Sizing: gg.FixedFixed, Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle,
			Content: []gg.View{stage.Cell(18, sign), s.Text(s.Short(accountTitle(a), stage.SizeText, st == busy, wide-30), c, stage.SizeText, st == busy)}}))
	}
	if !two {
		return stage.Column(0, 0, rows...)
	}
	half := (len(rows) + 1) / 2
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(24), Content: []gg.View{stage.Column(wide, 0, rows[:half]...), stage.Column(wide, 0, rows[half:]...)}}))
}

// finishedView tells how the deploy went, account by account.
func (f *flow) finishedView(s *stage.Stage, width float32) []gg.View {
	all := f.where(func(a client.Account) bool {
		return f.deployed[a.Id] || slices.ContainsFunc(f.targets, func(t client.Account) bool { return t.Id == a.Id })
	})
	var rest []client.Account
	done := 0
	for _, a := range all {
		if f.deployed[a.Id] {
			done++
		} else {
			rest = append(rest, a)
		}
	}
	picture, title, text := good, count("gui.flow.finished", done), i18n.T("gui.flow.finished_text")
	switch {
	case f.cancelled && len(rest) > 0:
		picture, title, text = warn, i18n.T("gui.flow.stopped", done, len(all)), i18n.T("gui.flow.stopped_text")
	case len(rest) > 0:
		picture, title, text = warn, i18n.T("gui.flow.partly", done, len(all)), i18n.T("gui.flow.partly_text")
		if done == 0 {
			picture = bad
		}
	}
	rows := []gg.View{s.Line()}
	for _, a := range all {
		result, icon, c := changes(f.differences[a.Id]), stage.IconCheck, s.Good
		var problem string
		if !f.deployed[a.Id] {
			result, icon, c = i18n.T("gui.flow.not_deployed"), stage.IconDash, s.Muted
			if err := f.failed[a.Id]; err != nil && !f.wasCancelled(err) {
				icon, c, problem = stage.IconWarn, s.Bad, err.Error()
			}
		}
		inner := width - 18 - 12
		name := inner - 12 - s.TextWidth(result, stage.SizeSmall, false)
		lines := []gg.View{stage.Row(inner, 12, stage.Row(name, 0, s.Text(s.Short(accountTitle(a), stage.SizeText, true, name), s.Colors.Text, stage.SizeText, true)), s.Text(result, s.Muted, stage.SizeSmall, false))}
		if problem != "" {
			lines = append(lines, s.Paragraph(problem, s.Bad, stage.SizeSmall, false, inner))
		}
		rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, MinHeight: 44, Sizing: gg.FixedFit, Padding: gg.PadVH(12, 0), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle,
			Content: []gg.View{s.Icon(icon, 18, c), stage.Column(inner, 4, lines...)}})), s.Line())
	}
	views := []gg.View{s.Heading(width, donePicture(s, picture), title, text)}
	if f.runErr != nil && !f.wasCancelled(f.runErr) {
		views = append(views, s.Centered(f.runErr.Error(), s.Bad, stage.SizeText, false, width))
	}
	views = append(views, stage.Column(width, 0, rows...))
	if left := f.unread(); len(left) > 0 {
		views = append(views, f.unreadCard(s, width, left, func(w *gg.Window) { f.compare(w, left) }))
	}
	more := stage.Button{ID: BackID, Label: i18n.T("gui.flow.more"), Do: f.back}
	if len(rest) > 0 {
		return append(views, stage.Row(0, 8, s.Button(more), s.Button(stage.Button{ID: RestID, Label: i18n.T("gui.flow.rest"), Kind: stage.Primary, Icon: stage.IconUpload, Do: func(w *gg.Window) { f.deploy(w, rest) }})))
	}
	return append(views, stage.Row(0, 8, s.Button(more), s.Button(stage.Button{ID: DoneID, Label: i18n.T("gui.flow.done"), Kind: stage.Primary, Do: f.close})))
}

// wasCancelled reports whether err only says that the user cancelled.
func (f *flow) wasCancelled(err error) bool {
	return f.cancelled && (errors.Is(err, context.Canceled))
}
