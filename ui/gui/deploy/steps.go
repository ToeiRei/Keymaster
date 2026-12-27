// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the screens of a deploy or verify for choosing accounts,
// running and the final result.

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
	var back gg.View
	var hint string
	var next []gg.View
	switch f.step {
	case choosing:
		frame.Content = f.chooseView(s, frame.Width)
		frame.Fill = f.loaded && len(f.chosen()) > 0
		hint, next = f.chooseFoot(s)
	case comparing:
		frame.Step = 1
		frame.Content = f.runView(s, frame.Width)
		back = f.cancelButton(s)
	case reviewing:
		frame.Step = 1
		if f.kind == Verify {
			frame.Step = 3
		}
		if !f.silent() {
			frame.Width = min(s.Width-48, 760)
		}
		frame.Spacing = 16
		frame.Content = f.reviewView(s, frame.Width)
		back, hint, next = f.reviewFoot(s)
	case deploying:
		frame.Step = 2
		frame.Content = f.runView(s, frame.Width)
		back = f.cancelButton(s)
	case finished:
		frame.Step = 3
		if len(f.rest()) > 0 {
			frame.Step = 2
		}
		frame.Content = f.finishedView(s, frame.Width)
		back, next = f.finishedFoot(s)
	}
	frame.Foot = s.Foot(back, hint, next...)
	return s.Frame(frame)
}

// chooseView asks for the accounts.
func (f *flow) chooseView(s *stage.Stage, width float32) []gg.View {
	head := s.Heading(width, f.startPicture(s), f.text("choose_title"), f.text("choose_text"))
	if f.err != nil {
		return []gg.View{s.Heading(width, donePicture(s, bad), i18n.T("gui.flow.load_failed"), f.err.Error())}
	}
	if !f.loaded && f.picked == nil {
		return []gg.View{head, s.Loading("flow_loading", i18n.T("crud.loading", i18n.T("menu.accounts")), width)}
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
	return []gg.View{head, filter, f.accountList(s, accounts, width)}
}

// chooseFoot leads on from the choice.
func (f *flow) chooseFoot(s *stage.Stage) (hint string, next []gg.View) {
	if f.err != nil {
		return "", []gg.View{s.Button(stage.Button{ID: RetryID, Label: i18n.T("gui.flow.retry"), Kind: stage.Primary, Icon: stage.IconReload, Do: f.load})}
	}
	n := len(f.chosen())
	if n == 0 {
		return "", nil
	}
	label, hint := i18n.T("gui.flow.deploy_start"), accountCount(n)
	if f.kind == Verify {
		// the button has the number
		label, hint = count("gui.flow.verify_start", n), ""
	}
	return hint, []gg.View{s.Button(stage.Button{ID: StartID, Label: label, Kind: stage.Primary, Do: func(w *gg.Window) { f.compare(w, f.chosen()) }})}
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
		return s.Picker(stage.Picker{ID: TagsID, Label: i18n.T("menu.tags"), Empty: i18n.T("gui.flow.all_tags"), Icon: stage.IconTag, Options: options, Values: f.tags, Many: true, Search: len(options) > 8, SearchText: i18n.T("gui.search"), NoMatches: i18n.T("gui.no_matches"), Width: width,
			Pick: func(_ *gg.Window, tags []string) { f.tags = tags }})
	}
	left := s.SegmentWidth(scopes)
	if width-left < 200 {
		return stage.Column(width, 8, segment, menu(width))
	}
	return stage.Row(width, 16, segment, menu(width-left-16))
}

// accountList shows what was chosen. It is as high as its rows, or as what the
// window leaves for it, and then scrolls.
func (f *flow) accountList(s *stage.Stage, accounts []client.Account, width float32) gg.View {
	const rowHeight, tile, least = 60, 36, 3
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
	whole := float32(len(accounts))*(rowHeight+1) - 1
	card = s.ScrollList(card, listID, whole)
	card.Sizing, card.MinHeight, card.MaxHeight = gg.FixedFill, min(whole, rowHeight*least), whole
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
	return []gg.View{s.Heading(width, f.startPicture(s), title, text),
		stage.Column(width, 8, s.Text(progress, s.Colors.Text, stage.SizeText, false), s.Progress(width, title, done, total)),
		f.hostsView(s, width)}
}

// cancelButton stops the run.
func (f *flow) cancelButton(s *stage.Stage) gg.View {
	cancel := stage.Button{ID: CancelID, Label: i18n.T("crud.btn_cancel"), Do: f.stop}
	if f.cancelled {
		cancel.Do = nil
	}
	return s.Button(cancel)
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
		// how it ended comes in once it did
		ended := float32(0)
		if st == succeeded || st == broken {
			ended = 1
		}
		ended = stage.Move(s.W, fmt.Sprintf("flow_%p_%d_%d", f, f.step, a.Id), ended, stage.Swift)
		var sign gg.View
		switch st {
		case succeeded:
			sign = entering(ended, s.Icon(stage.IconCheck, 18, s.Good))
		case broken:
			sign = entering(ended, s.Icon(stage.IconWarn, 18, s.Warn))
		case busy:
			phase, _ := f.dots.Pass(0)
			sign = s.Spinner(fmt.Sprintf("%s_%d", spinnerID, a.Id), phase)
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

// entering is the sign v of how a host ended, as far as it has come in.
func entering(p float32, v gg.View) gg.View {
	c := stage.Bare(gg.ContainerCfg{Content: []gg.View{v}})
	stage.Enter(&c, p, 0, .6)
	return gg.Row(c)
}

// attempted are the accounts of the last deploy and those done before it; rest are
// the ones among them that are not deployed.
func (f *flow) attempted() []client.Account {
	return f.where(func(a client.Account) bool {
		return f.deployed[a.Id] || slices.ContainsFunc(f.targets, func(t client.Account) bool { return t.Id == a.Id })
	})
}

func (f *flow) rest() []client.Account {
	return slices.DeleteFunc(f.attempted(), func(a client.Account) bool { return f.deployed[a.Id] })
}

// finishedView tells how the deploy went: what failed and why, then what is
// done.
func (f *flow) finishedView(s *stage.Stage, width float32) []gg.View {
	all, rest := f.attempted(), f.rest()
	done := len(all) - len(rest)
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
	views := []gg.View{s.Heading(width, donePicture(s, picture), title, text)}
	if f.runErr != nil && !f.wasCancelled(f.runErr) {
		views = append(views, s.Centered(f.runErr.Error(), s.Bad, stage.SizeText, false, width))
	}
	// those cancelled have no reason of their own
	var failed []client.Account
	for _, a := range rest {
		if err := f.failed[a.Id]; err != nil && !f.wasCancelled(err) {
			failed = append(failed, a)
		}
	}
	if len(failed) > 0 {
		views = append(views, f.problemCard(s, width, copyWritingID, count("gui.flow.unwritten", len(failed)), failed, f.failed, nil))
	}
	var rows []gg.View
	for _, a := range all {
		if slices.ContainsFunc(failed, func(b client.Account) bool { return a.Id == b.Id }) {
			continue
		}
		result, icon, c := changes(f.differences[a.Id]), stage.IconCheck, s.Good
		if !f.deployed[a.Id] {
			result, icon, c = i18n.T("gui.flow.not_deployed"), stage.IconDash, s.Muted
		}
		if len(rows) > 0 {
			rows = append(rows, s.Line())
		}
		inner := width - 32 - 18 - 12
		name := inner - 12 - s.TextWidth(result, stage.SizeSmall, false)
		rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: 48, Sizing: gg.FixedFixed, Padding: gg.PadVH(0, 16), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle,
			Content: []gg.View{s.Icon(icon, 18, c), stage.Row(name, 0, s.Text(s.Short(accountTitle(a), stage.SizeText, true, name), s.Colors.Text, stage.SizeText, true)), s.Text(result, s.Muted, stage.SizeSmall, false)}})))
	}
	if len(rows) > 0 {
		views = append(views, gg.Column(s.Card(width, rows...)))
	}
	if left := f.unread(); len(left) > 0 {
		views = append(views, f.unreadCard(s, width, left, func(w *gg.Window) { f.compare(w, left) }))
	}
	return views
}

// finishedFoot leads to other accounts and, if some are left, to those.
func (f *flow) finishedFoot(s *stage.Stage) (back gg.View, next []gg.View) {
	back = s.Button(stage.Button{ID: BackID, Label: i18n.T("gui.flow.more"), Do: f.back})
	button := stage.Button{ID: DoneID, Label: i18n.T("gui.flow.done"), Kind: stage.Primary, Do: f.close}
	if rest := f.rest(); len(rest) > 0 {
		button = stage.Button{ID: RestID, Label: i18n.T("gui.flow.rest"), Kind: stage.Primary, Icon: stage.IconUpload, Do: func(w *gg.Window) { f.deploy(w, rest) }}
	}
	return back, []gg.View{s.Button(button)}
}

// wasCancelled reports whether err only says that the user cancelled.
func (f *flow) wasCancelled(err error) bool {
	return f.cancelled && (errors.Is(err, context.Canceled))
}
