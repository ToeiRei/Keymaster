// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows the differences found on the hosts, by account or by key,
// before anything is written.

package deploy

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// The views of the differences.
const (
	viewAccounts = "accounts"
	viewKeys     = "keys"
	viewFile     = "file"
)

// openCards is up to how many cards start open.
const openCards = 5

// reviewView shows what differs.
func (f *flow) reviewView(s *stage.Stage, width float32) []gg.View {
	differing, matching, unread := f.differing(), f.matching(), f.unread()
	var notice, same gg.View
	if len(unread) > 0 {
		retry := f.reread
		if f.silent() {
			// the foot has the button
			retry = nil
		}
		notice = f.unreadCard(s, width, unread, retry)
	}
	if len(matching) > 0 {
		same = f.matchingView(s, width, matching)
	}
	var outdated gg.View
	if f.outdated {
		outdated = s.Banner(width, stage.ToneWarn, stage.IconWarn, i18n.T("gui.flow.outdated"), "")
	}
	if len(differing) == 0 {
		picture, title, text := good, f.text("same_title"), f.text("same_text")
		if len(matching) == 0 {
			picture, title, text = warn, count("gui.flow.silent", len(unread)), i18n.T("gui.flow.silent_text")
			if f.runErr != nil {
				text = f.runErr.Error()
			}
		}
		if len(matching) > 0 && len(f.elsewhere) > 0 {
			picture, text = warn, i18n.T("gui.flow.elsewhere_text")
		}
		return present(append([]gg.View{s.Heading(width, donePicture(s, picture), title, text), outdated, notice, same}, f.elsewhereViews(s, width)...)...)
	}

	title, text := i18n.T("gui.flow.deploy_review_title"), f.summary()
	if f.kind == Verify {
		title, text = count("gui.flow.verify_review_title", len(differing)), i18n.T("gui.flow.verify_review_text")
	}
	options := []stage.Option{
		{Value: viewAccounts, Label: i18n.T("gui.flow.view_accounts")},
		{Value: viewKeys, Label: i18n.T("gui.flow.view_keys")},
		{Value: viewFile, Label: i18n.T("gui.flow.view_file")},
	}
	segment := s.Segment(ViewID, options, f.view, width, func(_ *gg.Window, v string) { f.view = v })
	reload := stage.Row(0, 4, s.Text(i18n.T("gui.flow.read_at", f.readAt.Local().Format("15:04")), s.Muted, stage.SizeSmall, false),
		s.Button(stage.Button{ID: ReloadID, Label: i18n.T("gui.flow.reload"), Kind: stage.Symbol, Icon: stage.IconReload, Busy: f.again, Do: f.reread}))
	tools := stage.Row(width, 8, segment, stage.Gap(), reload)
	if width < s.SegmentWidth(options)+170 {
		tools = stage.Column(width, 4, segment, reload)
	}
	views := []gg.View{s.Heading(width, diffPicture(s, f.kind), title, text), tools}
	if outdated != nil {
		views = append(views, outdated)
	}
	if f.view == viewFile {
		views = append(views, stage.Row(width, 0, s.Text("− ", s.Bad, stage.SizeSmall, true), s.Text(i18n.T("gui.flow.legend_host")+"  ", s.Muted, stage.SizeSmall, false),
			s.Text("+ ", s.Good, stage.SizeSmall, true), s.Text(f.text("legend"), s.Muted, stage.SizeSmall, false)))
	}
	if unknown := f.unknownKeys(); len(unknown) > 0 {
		views = append(views, f.unknownNotice(s, width, unknown))
	}
	if f.view == viewKeys {
		views = append(views, f.keyCards(s, width)...)
	} else {
		for _, a := range differing {
			views = append(views, f.accountCard(s, width, a, len(differing) <= openCards))
		}
	}
	return present(append(append(views, notice, same), f.elsewhereViews(s, width)...)...)
}

// elsewhereViews warn about hosts where the files that were compared do not
// tell all about who gets in, a banner per finding.
func (f *flow) elsewhereViews(s *stage.Stage, width float32) []gg.View {
	const most = 3
	var views []gg.View
	for _, code := range elsewhereCodes {
		var on []string
		for _, a := range f.read {
			for _, found := range f.elsewhere[a.Id] {
				if found.Code != code {
					continue
				}
				if found.Detail == "" {
					on = append(on, accountTitle(a))
				} else {
					on = append(on, accountTitle(a)+" ("+found.Detail+")")
				}
			}
		}
		if len(on) == 0 {
			continue
		}
		if more := len(on) - most; more > 0 {
			on = append(on[:most], "+"+strconv.Itoa(more))
		}
		views = append(views, s.Banner(width, stage.ToneWarn, stage.IconWarn, stats.FindingName(code), strings.Join(on, ", ")+". "+i18n.T("analytics.explain."+code)))
	}
	return views
}

// summary counts what the selected accounts gain and lose.
func (f *flow) summary() string {
	counts := map[client.Change]int{}
	selected := f.selected()
	for _, a := range selected {
		for _, k := range f.differences[a.Id].Changed() {
			counts[k.Change]++
		}
	}
	var parts []string
	for _, c := range []struct {
		change client.Change
		text   string
	}{{client.Added, "gui.flow.gains"}, {client.Removed, "gui.flow.losses"}, {client.Changed, "gui.flow.updates"}} {
		if n := counts[c.change]; n > 0 {
			parts = append(parts, count(c.text, n))
		}
	}
	switch {
	case len(selected) == 0:
		return i18n.T("gui.flow.none_selected")
	case len(parts) == 0:
		return i18n.T("gui.flow.only_layout")
	}
	return strings.Join(parts, ", ") + "."
}

func (f *flow) matchingView(s *stage.Stage, width float32, accounts []client.Account) gg.View {
	const id = "flow_matching"
	open := f.toggled[id]
	title := count("gui.flow."+map[Kind]string{Deploy: "deploy", Verify: "verify"}[f.kind]+"_matching", len(accounts))
	return gg.Column(s.Card(width, s.Disclosure(id, stage.IconCheck, title, width, open, f.toggle(id),
		gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, 16, 12, 46),
			Content: []gg.View{s.Paragraph(names(accounts), s.Muted, stage.SizeText, false, width-62)}})))))
}

func (f *flow) toggle(id string) func(*gg.Window) {
	return func(*gg.Window) { f.toggled[id] = !f.toggled[id] }
}

// row is a difference as shown: name is the key, or the account in the view
// by keys.
type row struct {
	client.KeyDifference
	name string
}

// card is an account with its keys, or a key with its accounts.
type card struct {
	id, title, subtitle string
	rows                []row
	open                bool
	// account is set for accounts, which have a checkbox and a body of
	// their own.
	account *client.Account
	body    []gg.View
}

// accountCard shows what differs on the host of a.
func (f *flow) accountCard(s *stage.Stage, width float32, a client.Account, open bool) gg.View {
	d := f.differences[a.Id]
	c := card{id: fmt.Sprintf("flow_account_%d", a.Id), title: accountTitle(a), subtitle: accountSubtitle(a), open: open, account: &a}
	var same []string
	for _, k := range d.Keys {
		if k.Change == client.Unchanged {
			same = append(same, keyName(k))
			continue
		}
		c.rows = append(c.rows, row{k, keyName(k)})
	}
	hint := func(text string) gg.View {
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadVH(12, 16), Content: []gg.View{s.Paragraph(text, s.Muted, stage.SizeText, false, width-32)}}))
	}
	switch {
	case !d.Detailed:
		c.body = []gg.View{hint(i18n.T("gui.flow.no_detail"))}
	case f.view == viewFile:
		c.body = []gg.View{s.Code(c.id+"_file", i18n.T("gui.flow.file_of", c.title), width, fileLines(d.Lines))}
	default:
		if len(c.rows) == 0 {
			c.body = append(c.body, hint(i18n.T("gui.flow.layout_only")))
		}
		if len(same) > 0 {
			id := c.id + "_same"
			open := f.toggled[id]
			c.body = append(c.body, s.Disclosure(id, "", f.text("same_keys", len(same)), width, open, f.toggle(id),
				gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, 16, 12, 16),
					Content: []gg.View{s.Paragraph(strings.Join(same, ", "), s.Muted, stage.SizeSmall, false, width-32)}}))))
		}
	}
	return f.cardView(s, width, c, f.view != viewFile)
}

// keyCards show the same differences the other way round: a card per key.
func (f *flow) keyCards(s *stage.Stage, width float32) []gg.View {
	var cards []*card
	byKey := map[string]*card{}
	for _, a := range f.selected() {
		for _, k := range f.differences[a.Id].Changed() {
			id := k.Algorithm + " " + k.Data
			if k.System {
				// every account has its own
				id = "system"
			}
			c := byKey[id]
			if c == nil {
				c = &card{id: "flow_key_" + strconv.Itoa(len(cards)), title: keyName(k), subtitle: k.Algorithm}
				byKey[id], cards = c, append(cards, c)
			}
			c.rows = append(c.rows, row{k, accountTitle(a)})
		}
	}
	slices.SortStableFunc(cards, func(a, b *card) int { return cmp.Compare(strings.ToLower(a.title), strings.ToLower(b.title)) })
	views := make([]gg.View, len(cards))
	for i, c := range cards {
		c.open = len(cards) <= openCards
		// numbered in the order shown
		views[i] = f.cardView(s, width, *c, true)
	}
	return views
}

// cardView draws c; rows lists its differences above the body.
func (f *flow) cardView(s *stage.Stage, width float32, c card, rows bool) gg.View {
	arrow := c.id + "_open"
	open := c.open != f.toggled[arrow]
	on := c.account == nil || !f.skipped[c.account.Id]
	pills, pillsWidth := f.pills(s, c.id, c.rows)
	tight := width < 480 && pillsWidth > 90
	left, inner := float32(16), width-16-8-32-24
	var head []gg.View
	if c.account != nil {
		id := c.account.Id
		head = append(head, s.Checkbox(CheckID(id), i18n.T("gui.flow.include", c.title), on, func(*gg.Window) { f.skipped[id] = !f.skipped[id] }))
		left, inner = 12, inner-24-8
	}
	if !tight {
		inner -= pillsWidth
	}
	title := []gg.View{s.Paragraph(c.title, s.Colors.Text, stage.SizeText, true, inner)}
	if c.subtitle != "" {
		title = append(title, s.Text(s.Short(c.subtitle, stage.SizeSmall, false, inner), s.Muted, stage.SizeSmall, false))
	}
	if tight {
		title = append(title, gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(4, 0, 0, 0), Spacing: gg.SpacingPx(4), Content: pills})))
		pills = nil
	}
	icon, label := stage.IconDown, i18n.T("gui.flow.unfold")
	if open {
		icon, label = stage.IconUp, i18n.T("gui.flow.fold")
	}
	head = append(head, stage.Column(inner, 2, title...), stage.Gap(), stage.Row(0, 4, pills...),
		s.Button(stage.Button{ID: arrow, Label: label, Kind: stage.Symbol, Icon: icon, Expanded: open, Do: f.toggle(arrow)}))
	views := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: width, MinHeight: 52, Sizing: gg.FixedFit, Padding: gg.NewPadding(8, 8, 8, left), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: head}))}
	if open {
		if rows {
			for _, r := range c.rows {
				views = append(views, s.Line(), f.rowView(s, width, r))
			}
		}
		for _, v := range c.body {
			views = append(views, s.Line(), v)
		}
	}
	box := s.Card(width, views...)
	box.A11YRole, box.A11YCfg = gg.AccessRoleGroup, gg.A11YCfg{A11YLabel: c.title}
	if !on {
		box.Opacity = gg.Some[float32](.6)
	}
	return gg.Column(box)
}

// CheckID is the ID of the checkbox that takes an account along.
func CheckID(id client.AccountId) string { return fmt.Sprintf("flow_include_%d", id) }

// signs are the marks of the changes, as in a diff.
var signs = map[client.Change]string{client.Added: "+", client.Removed: "−", client.Changed: "~"}

// changeOrder is the order the changes are counted in.
var changeOrder = []client.Change{client.Added, client.Removed, client.Changed}

// changes counts the changes of d, "+2, −1".
func changes(d client.Difference) string {
	counts := map[client.Change]int{}
	for _, k := range d.Changed() {
		counts[k.Change]++
	}
	var parts []string
	for _, c := range changeOrder {
		if n := counts[c]; n > 0 {
			parts = append(parts, signs[c]+strconv.Itoa(n))
		}
	}
	return cmp.Or(strings.Join(parts, ", "), i18n.T("gui.flow.updated"))
}

// colors are the text and area colors of a change. For a verify nothing
// changes: a key that is missing calls for attention, one too many alarms.
func (f *flow) colors(s *stage.Stage, c client.Change) (fg, area gg.Color) {
	switch {
	case c == client.Removed:
		return s.Bad, s.BadArea
	case c == client.Added && f.kind == Verify:
		return s.Warn, s.WarnArea
	case c == client.Added:
		return s.Good, s.GoodArea
	}
	return s.Muted, s.Soft
}

// changeNames are the parts of the text IDs of the changes.
var changeNames = map[client.Change]string{client.Added: "added", client.Removed: "removed", client.Changed: "changed"}

func (f *flow) pills(s *stage.Stage, id string, rows []row) (views []gg.View, width float32) {
	counts := map[client.Change]int{}
	for _, r := range rows {
		counts[r.Change]++
	}
	for _, c := range changeOrder {
		n := counts[c]
		if n == 0 {
			continue
		}
		text := signs[c] + strconv.Itoa(n)
		if f.kind == Verify {
			text = count("gui.flow.verify_pill_"+changeNames[c], n)
		}
		fg, area := f.colors(s, c)
		views = append(views, s.Pill(id+"_"+changeNames[c], text, f.text(changeNames[c]), fg, area))
		width += s.PillWidth(text) + 4
	}
	return views, width
}

// rowView is a line of the diff: the sign, whom it is about, what happens
// and why.
func (f *flow) rowView(s *stage.Stage, width float32, r row) gg.View {
	fg, area := f.colors(s, r.Change)
	what, why := f.text(changeNames[r.Change]), f.reason(r.KeyDifference)
	inner := width - 44 - 16
	beside := s.TextWidth(what+": ", stage.SizeSmall, true) + s.TextWidth(why, stage.SizeSmall, false)
	below := width < 560 || beside > inner*.62
	name := inner - beside - 16
	if below {
		name = inner
	}
	lines := s.Lines(r.name, stage.SizeText, true, name)
	texts := make([]gg.View, len(lines))
	for i, l := range lines {
		texts[i] = s.Text(l, s.Colors.Text, stage.SizeText, true)
	}
	left := stage.Column(name, 2, texts...)
	var body gg.View
	switch {
	case !below:
		body = stage.Row(inner, 16, left, stage.Row(0, 0, s.Text(what+": ", s.Colors.Text, stage.SizeSmall, true), s.Text(why, s.Colors.Text, stage.SizeSmall, false)))
	case beside <= inner:
		body = stage.Column(inner, 2, left, stage.Row(0, 0, s.Text(what+": ", s.Colors.Text, stage.SizeSmall, true), s.Text(why, s.Colors.Text, stage.SizeSmall, false)))
	default:
		body = stage.Column(inner, 2, left, s.Text(what, s.Colors.Text, stage.SizeSmall, true), s.Paragraph(why, s.Colors.Text, stage.SizeSmall, false, inner))
	}
	align := gg.VAlignTop
	if !below && len(lines) == 1 {
		align = gg.VAlignMiddle
	}
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, MinHeight: 40, Sizing: gg.FixedFit, Color: area, Radius: gg.NoRadius, Padding: gg.PadVH(8, 16), Spacing: gg.SpacingPx(12), VAlign: align,
		Content: []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: 16, Height: 18, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: []gg.View{f.sign(s, r.Change, fg)}})), body}}))
}

// sign marks a row: + and − for what a deploy does, for a verify an empty
// ring for what is missing and an exclamation mark for what is too much.
func (f *flow) sign(s *stage.Stage, c client.Change, fg gg.Color) gg.View {
	switch {
	case f.kind == Verify && c == client.Added:
		return gg.Row(gg.ContainerCfg{Width: 10, Height: 10, Sizing: gg.FixedFixed, Color: gg.ColorTransparent, ColorBorder: fg, SizeBorder: gg.BorderPx(1.75), Radius: gg.RadiusPx(5), Padding: gg.NoPadding})
	case f.kind == Verify && c == client.Removed:
		return s.Text("!", fg, stage.SizeText, true)
	}
	return s.Text(signs[c], fg, stage.SizeText, true)
}

// reason tells why a key differs.
func (f *flow) reason(k client.KeyDifference) string {
	when := func(e client.KeyDifference, host bool) string {
		t := e.ExpiresAt
		if host {
			t = e.HostExpiresAt
		}
		return cmp.Or(form.FormatTime(t), i18n.T("crud.never"))
	}
	switch k.Reason {
	case client.ReasonRule:
		text := f.rules(k.Via)
		if !k.ExpiresAt.IsZero() {
			text += ", " + i18n.T("gui.flow.until", when(k, false))
		}
		return text
	case client.ReasonNoRule:
		return i18n.T("gui.flow.reason_no_rule")
	case client.ReasonExpired:
		return i18n.T("gui.flow.reason_expired")
	case client.ReasonUnknown:
		return i18n.T("gui.flow.reason_unknown")
	case client.ReasonExpiry:
		return i18n.T("gui.flow.reason_expiry", when(k, true), when(k, false))
	case client.ReasonText:
		if k.HostOptions != "" {
			text := i18n.T("gui.flow.reason_options", k.HostOptions)
			if !k.HostExpiresAt.Equal(k.ExpiresAt) {
				text += "; " + i18n.T("gui.flow.reason_expiry", when(k, true), when(k, false))
			}
			return text
		}
		return i18n.T("gui.flow.reason_comment", k.HostComment)
	case client.ReasonSystem:
		return i18n.T("gui.flow.reason_system")
	case client.ReasonMarked:
		return i18n.T("gui.flow.reason_marked")
	}
	return ""
}

// rules names the rule a key comes through, and counts the others.
func (f *flow) rules(via []client.AccessSource) string {
	if len(via) == 0 {
		return ""
	}
	text := i18n.T("account.via_rule", via[0].Rule)
	if i := slices.IndexFunc(f.data.rules, func(r client.Rule) bool { return r.Id == via[0].Rule }); i >= 0 {
		text += " (" + f.ruleText(f.data.rules[i]) + ")"
	}
	if len(via) > 1 {
		text += ", +" + strconv.Itoa(len(via)-1)
	}
	return text
}

// ruleText is what r applies to; the key goes without saying in its row,
// unless it is there by a tag or as any key.
func (f *flow) ruleText(r client.Rule) string {
	to := ruleset.AccountText(r, f.data.accounts)
	if i := slices.IndexFunc(f.data.accounts, func(a client.Account) bool { return a.Id == r.AccountId }); i >= 0 {
		to = accountTitle(f.data.accounts[i])
	}
	if r.PublicKeyId != 0 {
		return to
	}
	return ruleset.KeyText(r, f.data.keys) + " → " + to
}

// keyName is what a key is called: its comment, or the end of its data.
func keyName(k client.KeyDifference) string {
	if k.System {
		return i18n.T("gui.flow.system_key")
	}
	return cmp.Or(k.Comment, k.Algorithm+" …"+k.Data[max(0, len(k.Data)-8):])
}

// fileLines are the changed lines with a few around them.
func fileLines(lines []client.LineDifference) []stage.CodeLine {
	const around = 3
	near := make([]bool, len(lines))
	for i, l := range lines {
		if l.Change != client.Unchanged {
			for j := max(0, i-around); j < min(len(lines), i+around+1); j++ {
				near[j] = true
			}
		}
	}
	var out []stage.CodeLine
	for i := 0; i < len(lines); i++ {
		if near[i] {
			out = append(out, stage.CodeLine{Sign: cmp.Or(signs[lines[i].Change], " "), Text: lines[i].Text})
			continue
		}
		from := i
		for i+1 < len(lines) && !near[i+1] {
			i++
		}
		out = append(out, stage.CodeLine{Sign: "⋯", Text: count("gui.flow.lines", i-from+1)})
	}
	return out
}

// silent reports whether no host could be read.
func (f *flow) silent() bool { return len(f.differing()) == 0 && len(f.matching()) == 0 }

// reviewFoot has the way back and on.
func (f *flow) reviewFoot(s *stage.Stage) (back gg.View, hint string, next []gg.View) {
	differing, selected := f.differing(), f.selected()
	back = s.Button(stage.Button{ID: BackID, Label: f.text("back"), Do: f.back})
	if f.silent() {
		return back, "", []gg.View{f.retryButton(s, stage.Primary, f.reread)}
	}
	switch {
	case len(selected) < len(differing):
		hint = i18n.T("gui.flow.selected_of", len(selected), len(differing))
	case len(differing) > 0 && f.kind == Deploy:
		hint = i18n.T("gui.flow.nothing_yet")
	}
	on := stage.Button{ID: NextID, Label: count("gui.flow."+map[Kind]string{Deploy: "deploy", Verify: "verify"}[f.kind]+"_next", len(selected)), Kind: stage.Primary, Icon: stage.IconUpload}
	switch {
	case len(differing) == 0:
		on = stage.Button{ID: DoneID, Label: i18n.T("gui.flow.done"), Kind: stage.Primary, Do: f.close}
	case f.again || f.keeping:
		// what is agreed to is about to change
	case len(selected) > 0:
		on.Do = f.next
	}
	return back, hint, []gg.View{s.Button(on)}
}
