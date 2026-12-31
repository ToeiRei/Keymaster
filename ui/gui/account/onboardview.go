// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the steps of the guided setup that adds an account over the
// whole window.

package account

import (
	"cmp"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/person"
)

// setupWidth is the width of a step's content, where the window allows it.
const setupWidth = 560

// frameIDs name the scrolling content of the steps, so each starts at its
// top.
var frameIDs = map[step]string{
	welcomeStep: "onboard_frame_welcome",
	personStep:  "onboard_frame_person",
	hostStep:    "onboard_frame_host",
	manualStep:  "onboard_frame_manual",
	reviewStep:  "onboard_frame_review",
	failedStep:  "onboard_frame_failed",
	doneStep:    "onboard_frame_done",
	addedStep:   "onboard_frame_added",
}

// *[onboarding] implements [kit.Page]
var _ kit.Page = (*onboarding)(nil)

// View is the current step over the whole window.
func (ob *onboarding) View(w *gg.Window) gg.View {
	s := stage.New(w)
	width := min(setupWidth, s.Width-48)
	connecting := ob.slow && (ob.running == inspecting || ob.running == writing)
	var content []gg.View
	var foot gg.View
	focus, at := HostID, 0
	switch {
	case connecting:
		content, focus, foot = ob.runningContent(s, width), StopID, s.Foot(ob.stopButton(s), "")
		if ob.running == writing {
			at = 1
		}
	case ob.step == welcomeStep:
		content, focus = ob.welcomeContent(w, s, width), StartID
	case ob.step == personStep:
		content, foot = ob.personContent(w, s, width)
		focus = person.NameID
	case ob.step == manualStep:
		content, foot = ob.manualContent(s, width)
		focus = CopyLineID
	case ob.step == reviewStep:
		content, foot = ob.reviewContent(w, s, width)
		focus, at = stage.HeadingID, 1
	case ob.step == failedStep:
		content, foot = ob.failedContent(s, width)
		focus = RetryID
	case ob.step == doneStep:
		content, focus, at, foot = ob.doneContent(w, s, width), LineOKID, 2, ob.onward(s)
	case ob.step == addedStep:
		content, focus, at, foot = ob.addedContent(w, s, width), LineOKID, 2, ob.onward(s)
	default:
		content, foot = ob.hostContent(w, s, width)
	}
	ob.focus.Focus(w, focus)

	frame := stage.Frame{ID: frameIDs[ob.step], Title: "Keymaster", Step: at, Width: width, Spacing: 24, Content: content, Foot: foot, OnClick: stage.ClosePopups}
	if ob.step != welcomeStep && ob.step != personStep {
		frame.Steps = []string{i18n.T("gui.onboarding.step_connect"), i18n.T("gui.onboarding.step_keys"), i18n.T("gui.onboarding.step_done")}
	}
	if ob.running != writing && ob.running != adding {
		label := i18n.T("crud.close")
		if ob.first && ob.step != doneStep && ob.step != addedStep {
			label = i18n.T("gui.onboarding.later")
		}
		frame.Close = stage.Button{ID: CloseSetupID, Label: label, Do: ob.close}
	}
	return s.Frame(frame)
}

// Escape goes a step back, and from the first and the last out of the setup. A
// host being written has to be waited for, or cancelled first.
func (ob *onboarding) Escape(w *gg.Window) {
	switch {
	case ob.running == writing || ob.running == adding:
	case ob.running != idle:
		if ob.stop != nil {
			ob.stop()
		}
	case ob.step == hostStep && ob.first || ob.step == personStep:
		ob.before(w)
	case ob.step == manualStep || ob.step == reviewStep || ob.step == failedStep:
		ob.toFields(w)
	default:
		ob.close(w)
	}
}

func centered(width float32, views ...gg.View) gg.View {
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(8), Content: views}))
}

// fields shows f in width.
func fields(w *gg.Window, width float32, f *form.Form) gg.View {
	return stage.Column(width, 0, kit.Within(w, width, func() gg.View { return f.View(w) }))
}

// quiet is a box around views that stays in the back.
func quiet(s *stage.Stage, width float32, views ...gg.View) gg.View {
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Color: s.Soft, Radius: gg.RadiusPx(8), Padding: gg.PadAll(16), Spacing: gg.SpacingPx(8), Content: views}))
}

func (ob *onboarding) message(s *stage.Stage, width float32, content []gg.View) []gg.View {
	if ob.status != "" {
		for line := range strings.Lines(ob.status) {
			content = append(content, s.Paragraph(strings.TrimSpace(line), s.Muted, stage.SizeSmall, false, width))
		}
	}
	if ob.err != "" {
		content = append(content, s.Banner(width, stage.ToneBad, stage.IconWarn, ob.err, ""))
	}
	return content
}

func (ob *onboarding) welcomeContent(w *gg.Window, s *stage.Stage, width float32) []gg.View {
	return []gg.View{
		centered(width, welcomePicture(s, min(440, width))),
		stage.Column(width, 8,
			gg.Row(stage.Bare(gg.ContainerCfg{ID: stage.HeadingID, Focusable: true, A11YRole: gg.AccessRoleHeading, A11YCfg: gg.A11YCfg{A11YLabel: i18n.T("gui.onboarding.welcome_title")},
				Width: width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Content: []gg.View{s.Centered(i18n.T("gui.onboarding.welcome_title"), s.Colors.Text, 28, true, width)}})),
			centered(width, s.Centered(i18n.T("gui.onboarding.welcome_text"), s.Muted, stage.SizeText, false, min(width, 460)))),
		stage.Column(width, 8,
			centered(width, s.Button(stage.Button{ID: StartID, Label: i18n.T("gui.onboarding.welcome_start"), Kind: stage.Primary, Do: ob.setOut})),
			centered(width, s.Button(stage.Button{ID: RestoreID, Label: i18n.T("gui.onboarding.welcome_restore"), Kind: stage.Quiet, Do: func(w *gg.Window) {
				ob.close(w)
				kit.GoTo(w, kit.Place{Page: "database"})
			}}))),
	}
}

// setOut leaves the welcome.
func (ob *onboarding) setOut(w *gg.Window) {
	if ob.personal {
		ob.enter(w, personStep)
	} else {
		ob.enter(w, hostStep)
	}
}

// before goes to the step before the current one, on the way in.
func (ob *onboarding) before(w *gg.Window) {
	if ob.step == hostStep && ob.personal {
		ob.enter(w, personStep)
	} else {
		ob.enter(w, welcomeStep)
	}
}

// personContent asks for a name and a picture; both can be left as they are.
func (ob *onboarding) personContent(w *gg.Window, s *stage.Stage, width float32) (content []gg.View, foot gg.View) {
	st := person.Of(w)
	next := func(w *gg.Window) {
		st.Commit(w)
		ob.enter(w, hostStep)
	}
	content = []gg.View{
		s.Heading(width, s.Avatar(st.Avatar(), 96), i18n.T("gui.person.setup_title"), i18n.T("gui.person.setup_text")),
		s.Labelled(i18n.T("gui.person.name"), st.NameField(s, width), "", "", width),
		s.Labelled(i18n.T("gui.person.picture"), st.Pictures(s, width), "", "", width),
	}
	return content, s.Foot(s.Button(stage.Button{ID: BackID, Label: i18n.T("onboarding.btn_back"), Do: ob.before}), "",
		s.Button(stage.Button{ID: PersonNextID, Label: i18n.T("gui.onboarding.person_next"), Kind: stage.Primary, Do: next}))
}

func (ob *onboarding) hostContent(w *gg.Window, s *stage.Stage, width float32) (content []gg.View, foot gg.View) {
	later := ob.o.Method == client.OnboardLater
	title, text := i18n.T("gui.onboarding.host_title"), i18n.T("gui.onboarding.host_text")
	switch {
	case later:
		title, text = i18n.T("gui.onboarding.later_title"), i18n.T("gui.onboarding.later_text")
	case ob.first:
		title = i18n.T("gui.onboarding.host_title_first")
	}
	content = []gg.View{s.Heading(width, connectPicture(s, min(240, width), -1), title, text)}

	// host, user and port in one row
	var target gg.View
	if width < 480 {
		target = stage.Column(width, 16, fields(w, width, ob.host), gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(12), VAlign: gg.VAlignTop,
			Content: []gg.View{fields(w, width-112, ob.user), fields(w, 100, ob.port)}})))
	} else {
		host := float32(int((width - 24) * .54))
		user := float32(int((width - 24) * .29))
		target = gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(12), VAlign: gg.VAlignTop,
			Content: []gg.View{fields(w, host, ob.host), fields(w, user, ob.user), fields(w, width-24-host-user, ob.port)}}))
	}
	content = append(content, target)

	if later {
		content = append(content, s.Banner(width, stage.ToneWarn, stage.IconWarn, i18n.T("onboarding.later_hint"), ""))
	} else {
		options := make([]stage.Option, 0, len(client.OnboardMethods))
		for _, m := range client.OnboardMethods {
			if m != client.OnboardLater {
				options = append(options, stage.Option{Value: string(m), Label: i18n.T("gui.onboarding.card_" + string(m)), Hint: i18n.T("gui.onboarding.hint_" + string(m))})
			}
		}
		columns := 2
		if width < 480 {
			columns = 1
		}
		content = append(content, s.Labelled(i18n.T("gui.onboarding.method_question"),
			s.Choices(MethodID, options, string(ob.o.Method), width, columns, func(_ *gg.Window, v string) { ob.o.Method = client.OnboardMethod(v) }), "", "", width))
		if ob.o.Method == client.OnboardPassword || ob.o.Method == client.OnboardKey {
			content = append(content, fields(w, width, ob.secret))
		}
	}

	label := i18n.T("gui.onboarding.more")
	if later {
		label = i18n.T("gui.onboarding.more_login")
	}
	more := []gg.View{s.Disclosure(MoreSetupID, "", label, width, ob.optional, func(*gg.Window) { ob.optional = !ob.optional })}
	if ob.optional {
		more = append(more, stage.Inset(width, 0, fields(w, width-2*stage.Pad, ob.more)))
	}
	content = append(content, gg.Column(s.Sheet(width, "", nil, more...)))
	content = ob.message(s, width, content)

	busy := ob.running != idle
	link := stage.Button{ID: LaterID, Label: i18n.T("gui.onboarding.later_link"), Kind: stage.Link, Do: func(*gg.Window) {
		ob.o.Method, ob.optional, ob.err = client.OnboardLater, true, ""
	}}
	submit := i18n.T("onboarding.btn_connect")
	if later {
		link.Label, submit = i18n.T("gui.onboarding.with_connection"), i18n.T("account.btn_add")
		link.Do = func(*gg.Window) { ob.o.Method, ob.err = client.OnboardAgent, "" }
	}
	leave := stage.Button{ID: OnboardCancelID, Label: i18n.T("crud.btn_cancel"), Do: ob.close}
	if ob.first {
		leave = stage.Button{ID: BackID, Label: i18n.T("onboarding.btn_back"), Do: ob.before}
	}
	return append(content, centered(width, s.Button(link))),
		s.Foot(s.Button(leave), "", s.Button(stage.Button{ID: NextID, Label: submit, Kind: stage.Primary, Busy: busy, Do: ob.next}))
}

// runningContent stands in for the step while a slow run goes on.
func (ob *onboarding) runningContent(s *stage.Stage, width float32) []gg.View {
	target := ob.o.Trimmed().Target()
	phase, moves := ob.dots.Pass(0)
	if !moves {
		phase = -1
	}
	title, text := i18n.T("onboarding.inspecting", target), i18n.T("gui.onboarding.inspecting_text")
	if ob.running == writing {
		title, text = i18n.T("onboarding.finishing"), i18n.T("gui.onboarding.finishing_text", target)
	}
	return []gg.View{s.Heading(width, connectPicture(s, min(320, width), phase), title, text)}
}

// stopButton ends what runs.
func (ob *onboarding) stopButton(s *stage.Stage) gg.View {
	return s.Button(stage.Button{ID: StopID, Label: i18n.T("crud.btn_cancel"), Do: func(*gg.Window) {
		if ob.stop != nil {
			ob.stop()
		}
	}})
}

// lineBox shows line to copy.
func (ob *onboarding) lineBox(s *stage.Stage, id, line string, width float32) []gg.View {
	views := []gg.View{
		s.Input(stage.Input{ID: id, Value: line, Label: i18n.T("gui.onboarding.line_label"), Multiline: true, ReadOnly: true, Mono: true, Width: width, Height: 84}),
		s.Button(stage.Button{ID: CopyLineID, Label: i18n.T("onboarding.btn_copy_line"), Icon: stage.IconCopy, Do: ob.copyLine(line)}),
	}
	if ob.status != "" {
		views = append(views, s.Text(ob.status, s.Muted, stage.SizeSmall, false))
	}
	return views
}

func (ob *onboarding) manualContent(s *stage.Stage, width float32) (content []gg.View, foot gg.View) {
	o := ob.o.Trimmed()
	text := strings.TrimSpace(i18n.T("onboarding.manual_instructions", o.User, o.Server(), ""))
	content = []gg.View{s.Heading(width, connectPicture(s, min(240, width), -1), i18n.T("gui.onboarding.manual_title"), text)}
	content = append(content, stage.Column(width, 8, ob.lineBox(s, "onboard_line", ob.bootstrap.AuthorizedKey, width)...))
	if ob.err != "" {
		content = append(content, s.Banner(width, stage.ToneBad, stage.IconWarn, ob.err, ""))
	}
	return content, s.Foot(s.Button(stage.Button{ID: BackID, Label: i18n.T("onboarding.btn_back"), Do: ob.toFields}), "",
		s.Button(stage.Button{ID: ConnectID, Label: i18n.T("onboarding.btn_connect"), Kind: stage.Primary, Busy: ob.running != idle, Do: ob.connect}))
}

func (ob *onboarding) failedContent(s *stage.Stage, width float32) (content []gg.View, foot gg.View) {
	f := ob.failed
	content = []gg.View{s.Heading(width, failedPicture(s, min(320, width)), f.title, f.text)}
	if len(f.checks) > 0 {
		list := make([]gg.View, len(f.checks))
		for i, check := range f.checks {
			list[i] = stage.ListLine(width, 44, stage.Dot(s.Control), s.Paragraph(check, s.Colors.Text, stage.SizeText, false, width-2*stage.Pad-24))
		}
		content = append(content, gg.Column(s.Sheet(width, "", nil, list...)))
	}
	if f.detail != "" {
		content = append(content, quiet(s, width, s.Paragraph(f.detail, s.Muted, stage.SizeSmall, false, width-32)))
	}
	var retry []gg.View
	if f.retry != nil {
		retry = append(retry, s.Button(stage.Button{ID: RetryID, Label: i18n.T("gui.flow.retry"), Icon: stage.IconReload, Kind: stage.Primary, Busy: ob.running != idle, Do: f.retry}))
	}
	return content, s.Foot(s.Button(stage.Button{ID: BackID, Label: i18n.T("gui.onboarding.edit_input"), Do: ob.toFields}), "", retry...)
}

// keyCard is a key found on the host, to keep or to drop.
func (ob *onboarding) keyCard(s *stage.Stage, i int, k client.PublicKey, width float32) gg.View {
	toggle := func(*gg.Window) {
		if ob.running == idle {
			ob.kept[i] = !ob.kept[i]
		}
	}
	tail := k.Data[max(0, len(k.Data)-8):]
	algorithm := k.Algorithm + " …" + tail
	inner := width - 24 - 24 - 12
	nameWidth := inner - s.TextWidth(algorithm, stage.SizeSmall, false) - 32
	id := "onboard_key_" + strconv.Itoa(i)
	state, tone := i18n.T("gui.onboarding.keeps"), s.Muted
	if !ob.kept[i] {
		state, tone = i18n.T("gui.onboarding.loses"), s.Bad
	}
	if ob.doubtful(i) {
		state += " · " + i18n.T("gui.onboarding.doubtful")
	}
	name := short(s, id+"_name", cmp.Or(k.Comment, i18n.T("gui.onboarding.unnamed")), s.Colors.Text, stage.SizeText, true, nameWidth)
	head := gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, VAlign: gg.VAlignMiddle, Content: []gg.View{name, stage.Gap(), s.Text(algorithm, s.Muted, stage.SizeSmall, false)}}))
	if nameWidth < 120 {
		head = stage.Column(inner, 2, short(s, id+"_name", cmp.Or(k.Comment, i18n.T("gui.onboarding.unnamed")), s.Colors.Text, stage.SizeText, true, inner), s.Text(algorithm, s.Muted, stage.SizeSmall, false))
	}
	// the kept ones are marked like a selection
	area, edge := s.Selected, s.Mark
	if !ob.kept[i] {
		area, edge = s.Colors.Card, s.Colors.Line
	}
	return gg.Row(gg.ContainerCfg{ID: id, Width: width, Sizing: gg.FixedFit, Color: area, ColorBorder: edge, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(stage.FieldRadius),
		Padding: gg.PadVH(8, 12), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle,
		OnClick: func(ctx gg.EventCtx) { toggle(ctx.Window); ctx.Consume() },
		Content: []gg.View{
			s.Checkbox(KeepID(i), client.KeyLabel(k), ob.kept[i], toggle),
			stage.Column(inner, 2, head, s.Paragraph(state, tone, stage.SizeSmall, false, inner)),
		}})
}

// skippedRow opens and closes the list of the lines that get dropped.
func (ob *onboarding) skippedRow(s *stage.Stage, label string, width float32) gg.View {
	// built at layout time, where the focus can be asked for by the leaf ID
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		arrow, state := stage.IconDown, gg.AccessStateNone
		if ob.skipped {
			arrow, state = stage.IconUp, gg.AccessStateExpanded
		}
		c := stage.Bare(gg.ContainerCfg{ID: SkippedID, Width: width, MinHeight: 44, Sizing: gg.FixedFit, Color: s.WarnArea, Radius: gg.RadiusPx(stage.CardRadius),
			Padding: gg.PadVH(10, 16), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Focusable: true, ClickOnEnter: true, ClickOnSpace: true,
			A11YRole: gg.AccessRoleButton, A11YState: state, A11YCfg: gg.A11YCfg{A11YLabel: label},
			OnClick: func(ctx gg.EventCtx) { ob.skipped = !ob.skipped; ctx.Consume() },
			Content: []gg.View{s.Icon(stage.IconWarn, 18, s.Warn), s.Paragraph(label, s.Warn, stage.SizeText, true, width-32-18-16-24-16), stage.Gap(), s.Icon(arrow, 16, s.Warn)}})
		c = stage.Edged(c, s.Warn)
		if stage.Focused(w, w.EffID(SkippedID)) {
			s.Ring(&c)
		}
		return gg.Row(c)
	})
}

// doubtful tells whether the i-th key is one not kept by default.
func (ob *onboarding) doubtful(i int) bool {
	for _, d := range ob.inspection.Doubtful {
		if d == i {
			return true
		}
	}
	return false
}

func (ob *onboarding) reviewContent(w *gg.Window, s *stage.Stage, width float32) (content []gg.View, foot gg.View) {
	in := ob.inspection
	if in == nil {
		return nil, nil
	}
	target := ob.o.Trimmed().Target()
	text := i18n.T("gui.onboarding.review_text", target)
	if len(in.Keys) == 0 {
		text = i18n.T("onboarding.review_none")
	}
	content = []gg.View{s.Heading(width, keysPicture(s, min(240, width)), i18n.T("gui.onboarding.review_title"), text)}
	kept := 0
	var cards []gg.View
	for i, k := range in.Keys {
		if ob.kept[i] {
			kept++
		}
		cards = append(cards, ob.keyCard(s, i, k, width))
	}
	if len(cards) > 0 {
		cards = append(cards, s.Paragraph(i18n.T("gui.onboarding.review_import"), s.Muted, stage.SizeSmall, false, width))
		content = append(content, stage.Column(width, 8, cards...))
		tone, icon, summary := stage.ToneGood, stage.IconCheck, i18n.T("gui.onboarding.all_keep", kept)
		switch lost := len(in.Keys) - kept; {
		case lost == 1:
			tone, icon, summary = stage.ToneBad, stage.IconOff, i18n.T("gui.onboarding.one_loses")
		case lost > 1:
			tone, icon, summary = stage.ToneBad, stage.IconOff, i18n.T("gui.onboarding.many_lose", lost)
		case kept == 1:
			summary = i18n.T("gui.onboarding.one_keeps")
		}
		content = append(content, s.Banner(width, tone, icon, summary, ""))
	}
	if n := len(in.Skipped); n > 0 {
		label := i18n.T("gui.onboarding.skipped_many", n)
		if n == 1 {
			label = i18n.T("gui.onboarding.skipped_one")
		}
		skipped := []gg.View{ob.skippedRow(s, label, width)}
		if ob.skipped {
			var lines []gg.View
			for _, line := range in.Skipped {
				lines = append(lines, s.Paragraph(line, s.Muted, stage.SizeSmall, false, width-32))
			}
			skipped = append(skipped, quiet(s, width, lines...))
		}
		content = append(content, stage.Column(width, 4, skipped...))
	}
	if len(in.NewKey) > 0 {
		facts := make([][2]string, len(in.NewKey))
		for i, info := range in.NewKey {
			facts[i] = [2]string{info.Label.String(), info.Value.String()}
		}
		content = append(content, gg.Column(s.Sheet(width, i18n.T("onboarding.new_key"), nil, s.Facts(width, facts...))))
	}
	if in.CanProbe {
		probe := s.Button(stage.Button{ID: ProbeHostID, Label: i18n.T("onboarding.btn_probe"), Busy: ob.running == probing, Do: ob.probe})
		room := width - s.ButtonWidth(i18n.T("onboarding.btn_probe")) - 32
		content = append(content, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(16),
			Content: []gg.View{s.Paragraph(i18n.T("onboarding.probe_hint"), s.Muted, stage.SizeSmall, false, room), stage.Gap(), probe}})))
	}
	content = ob.message(s, width, content)
	back := stage.Button{ID: BackID, Label: i18n.T("onboarding.btn_back"), Do: ob.toFields}
	if ob.running == probing {
		back = stage.Button{ID: StopID, Label: i18n.T("crud.btn_cancel"), Do: func(*gg.Window) { ob.stop() }}
	}
	take := i18n.T("gui.onboarding.take_many", kept)
	switch kept {
	case 0:
		take = i18n.T("gui.account.btn_create")
	case 1:
		take = i18n.T("gui.onboarding.take_one")
	}
	finish := stage.Button{ID: FinishID, Label: take, Kind: stage.Primary, Busy: ob.running == writing}
	if ob.running == idle {
		finish.Do = ob.finish
	}
	return content, s.Foot(s.Button(back), "", s.Button(finish))
}

// onward are the ways on from an added account.
func (ob *onboarding) onward(s *stage.Stage) gg.View {
	label := i18n.T("gui.onboarding.to_accounts")
	if ob.first {
		label = i18n.T("gui.onboarding.to_overview")
	}
	return s.Foot(s.Button(stage.Button{ID: AnotherID, Label: i18n.T("gui.onboarding.another"), Do: ob.restart}), "",
		s.Button(stage.Button{ID: LineOKID, Label: label, Kind: stage.Primary, Do: func(w *gg.Window) {
			page, key := "accounts", accountKey(ob.account.Id)
			if ob.first {
				page, key = "dashboard", ""
			}
			ob.close(w)
			kit.GoTo(w, kit.Place{Page: page, Key: key})
		}}))
}

func (ob *onboarding) doneContent(w *gg.Window, s *stage.Stage, width float32) []gg.View {
	count := i18n.T("gui.onboarding.taken_many", ob.taken)
	switch ob.taken {
	case 0:
		count = i18n.T("gui.onboarding.taken_none")
	case 1:
		count = i18n.T("gui.onboarding.taken_one")
	}
	return []gg.View{
		s.Heading(width, donePicture(s, min(320, width)), i18n.T("gui.onboarding.done_title", ob.account.Address()), count+" "+i18n.T("onboarding.done", ob.account.Address())),
	}
}

func (ob *onboarding) addedContent(w *gg.Window, s *stage.Stage, width float32) []gg.View {
	content := []gg.View{s.Heading(width, connectPicture(s, min(240, width), -1), i18n.T("gui.onboarding.added_title", ob.account.Address()), i18n.T("gui.onboarding.added_text"))}
	if ob.line != "" {
		// as wide as the step, so the key itself fits its line
		box := []gg.View{s.Paragraph(i18n.T("gui.onboarding.added_line", ob.o.Trimmed().User), s.Colors.Text, stage.SizeText, false, width)}
		content = append(content, stage.Column(width, 8, append(box, ob.lineBox(s, "onboard_login_line", ob.line, width)...)...))
	}
	return content
}
