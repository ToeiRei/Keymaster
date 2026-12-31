// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the overview and the tabs for rules, history and host on
// the details page of an account.

package account

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// IDs of what is at the end of the line with the tabs, and in them.
const (
	AllRulesID = "accounts_all_rules"
	AuditLogID = "accounts_auditlog"
	ProbeTabID = "accounts_host_probe"
	OlderID    = "accounts_history_more"
	CopyHostID = "accounts_host_copy"
)

const (
	// rowTile is the symbol of a row of the tabs, rowHigh the row
	rowTile = 32
	rowHigh = 60
	// historyPage is how many entries the history shows more at a time
	historyPage = 40
	historyTime = 38
)

// editTags are the tags of the account of r, to add and remove in place.
func (p *Page) editTags(r record, id string, escape func(*gg.Window)) tags.Editable {
	return tags.Editable{ID: id, Of: r.account.Tags, Meta: &p.tags, OnEscape: escape,
		ShowLabel: i18n.T("gui.tags.show_accounts"),
		Show: func(w *gg.Window, tag string) {
			kit.GoTo(w, kit.Place{Page: "accounts", Filters: map[string][]string{"tag": {tag}}})
		},
		Busy: p.list.Loading,
		Risk: func(tag string) string {
			if n := r.lost(tag); n > 0 {
				return insight.Count("gui.account.tag_risk", n)
			}
			return ""
		},
		Save: func(ctx context.Context, add, remove []string) error {
			return p.cl.ChangeAccountTags(ctx, []client.AccountId{r.account.Id}, add, remove)
		},
		Done: p.list.Reload,
	}
}

// lost counts the keys that only reach the account of r for its tag.
func (r record) lost(tag string) int {
	n := 0
	for _, a := range r.access {
		if len(a.Via) > 0 && !slices.ContainsFunc(a.Via, func(v client.AccessSource) bool {
			return !slices.ContainsFunc(r.data.rules, func(x client.Rule) bool { return x.Id == v.Rule && x.AccountTag == tag })
		}) {
			n++
		}
	}
	return n
}

// rules are those that name the account of r.
func (r record) rules() []client.Rule {
	var out []client.Rule
	for _, rule := range r.data.rules {
		if rule.MatchesAccount(r.account.Id, r.account.Tags) {
			out = append(out, rule)
		}
	}
	return out
}

// tabTool is what the open tab has at the end of the line with the tabs.
func (p *Page) tabTool(s *stage.Stage, d *details, r record, width float32) gg.View {
	switch d.tab {
	case tabRules:
		return s.Button(stage.Button{ID: AllRulesID, Label: i18n.T("gui.account.all_rules"), Icon: stage.IconRule, Do: func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "rules"}) }})
	case tabHistory:
		return s.Button(stage.Button{ID: AuditLogID, Label: i18n.T("menu.auditlog"), Icon: stage.IconLog, Do: func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "auditlog"}) }})
	case tabHost:
		return s.Hint(ProbeTabID+"_tip", i18n.T("account.btn_probe"), s.Button(stage.Button{ID: ProbeTabID, Label: i18n.T("gui.account.test_host"), Icon: stage.IconSearch, Do: func(w *gg.Window) { p.probe(w, r) }}))
	}
	return p.keysSearch(s, d, width)
}

// away is how long ago t was, never if it is none.
func away(t time.Time) string {
	if t.IsZero() {
		return i18n.T("crud.never")
	}
	return tags.Away(t, time.Now())
}

// ago is how long t is past, "never" for none.
func ago(t time.Time) string {
	if t.IsZero() {
		return i18n.T("crud.never")
	}
	return tags.Ago(t, time.Now())
}

// since says how long at is past, with the exact time as the tooltip id.
func since(id string, at time.Time) stage.Said {
	text := ago(at)
	return stage.Said{Text: text, Part: text, ID: id, Tip: tags.Moment(at)}
}

// overview is a line of what one asks about an account first, over the tabs.
func (p *Page) overview(s *stage.Stage, d *details, r record, width float32) gg.View {
	type fact struct{ id, icon, label, value, tip string }
	deployed := fact{"deployed", stage.IconUpload, i18n.T("gui.account.last_deploy"), "–", ""}
	switch at := lastDeploy(d.logs); {
	case !at.IsZero():
		deployed.value, deployed.tip = ago(at), tags.Moment(at)
	case d.logged && d.logsErr == nil && d.whole:
		deployed.value = ago(at)
	case d.logged && d.logsErr == nil:
		deployed.tip = i18n.T("gui.account.deploy_unknown", d.read)
	}
	expires := fact{"expires", stage.IconDate, i18n.T("gui.account.next_expiry"), i18n.T("gui.account.no_expiry"), ""}
	var next time.Time
	for _, a := range r.access {
		if !a.ExpiresAt.IsZero() && (next.IsZero() || a.ExpiresAt.Before(next)) {
			next = a.ExpiresAt
		}
	}
	if !next.IsZero() {
		expires.value, expires.tip = away(next), tags.Moment(next)
	}
	facts := []fact{
		{"contact", stage.IconVerify, i18n.T("gui.account.col_contact"), ago(r.health.LastContact), tags.Moment(r.health.LastContact)},
		deployed, expires,
		{"server", stage.IconDevice, i18n.T("account.col_server"), server(r.health), ""},
	}
	per := 4
	switch {
	case width < 380:
		per = 1
	case width < 820:
		per = 2
	}
	cell := (width - float32(per-1)) / float32(per)
	var lines []gg.View
	for len(facts) > 0 {
		var line []gg.View
		for i, f := range facts[:per] {
			if i > 0 {
				line = append(line, s.LineDown(68))
			}
			id := "accounts_fact_" + f.id
			room := cell - 2*stage.Pad - rowTile - 12
			value := short(s, id, f.value, s.Colors.Text, stage.SizeText, true, room)
			if f.tip != "" {
				value = s.Hint(id, f.tip, s.Text(s.Short(f.value, stage.SizeText, true, room), s.Colors.Text, stage.SizeText, true))
			}
			line = append(line, gg.Row(stage.Bare(gg.ContainerCfg{Width: cell, Height: 68, Sizing: gg.FixedFixed, Padding: gg.PadVH(0, stage.Pad), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: []gg.View{
				s.Tile(f.icon, rowTile, s.Muted, s.Soft),
				stage.Column(room, 2, s.Text(s.Short(f.label, stage.SizeSmall, false, room), s.Muted, stage.SizeSmall, false), value)}})))
		}
		lines = append(lines, stage.Row(width, 0, line...))
		facts = facts[per:]
	}
	return gg.Column(s.Card(width, s.Divided(lines...)...))
}

// blank is a tab with nothing in it yet.
func blank(s *stage.Stage, width float32, icon, text string) gg.View {
	return gg.Column(s.Card(width, gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadVH(40, stage.Pad), Spacing: gg.SpacingPx(12), HAlign: gg.HAlignCenter, Content: []gg.View{
		s.Tile(icon, 40, s.Muted, s.Soft), s.Text(s.Short(text, stage.SizeText, false, width-2*stage.Pad), s.Muted, stage.SizeText, false)}}))))
}

// rulesTab lists the rules that name the account: whom each lets in and why it
// is about this account.
func (p *Page) rulesTab(s *stage.Stage, r record, width float32) gg.View {
	rules := r.rules()
	if len(rules) == 0 {
		return blank(s, width, stage.IconRule, i18n.T("gui.account.rules_none"))
	}
	narrow := width < 600
	list := make([]gg.View, len(rules))
	for i, rule := range rules {
		id := strconv.Itoa(int(rule.Id))
		name := ruleKeys(rule, r.data.keys)
		n := 0
		for _, a := range r.access {
			if slices.ContainsFunc(a.Via, func(v client.AccessSource) bool { return v.Rule == rule.Id }) {
				n++
			}
		}
		_, because := tags.Because(rule)
		expires := s.Text(tags.ExpirySentence(rule.ExpiresAt), s.Muted, stage.SizeSmall, false)
		if !rule.ExpiresAt.IsZero() {
			expires = tags.ExpiryBadge(s, "accounts_rule_expires_"+id, rule.ExpiresAt)
		}
		room := width - 2*stage.Pad - rowTile - 16 - 3*12
		end := []gg.View{expires}
		if narrow {
			because = keyCount(n) + " · " + because
			room -= s.TextWidth(tags.ExpirySentence(rule.ExpiresAt), stage.SizeSmall, true) + 28
		} else {
			// columns, so that the rows can be compared
			end = []gg.View{
				stage.Row(90, 0, s.Text(keyCount(n), s.Muted, stage.SizeText, false)),
				stage.Row(170, 0, expires),
			}
			room -= 90 + 170 + 2*12
		}
		title := short(s, "accounts_rule_text_"+id, name, s.Colors.Text, stage.SizeText, true, room)
		icon := stage.IconKey
		if rule.PublicKeyTag != "" {
			icon = stage.IconTag
			hue, _ := kit.Hue(p.tags.Color(rule.PublicKeyTag))
			title = stage.Row(0, 8, stage.Dot(hue), short(s, "accounts_rule_text_"+id, name, s.Colors.Text, stage.SizeText, true, room-16))
		}
		views := append([]gg.View{s.Tile(icon, rowTile, s.Accent, s.Selected),
			stage.Column(room, 2, title, short(s, "accounts_rule_why_"+id, because, s.Muted, stage.SizeSmall, false, room)), stage.Gap()}, end...)
		list[i] = s.ListRow("accounts_rule_"+id, tags.Sentence(rule, name, i18n.T("gui.account.rule_this")), width, rowHigh, func(w *gg.Window) {
			kit.GoTo(w, kit.Place{Page: "rules", Key: id})
		}, append(views, s.Icon(stage.IconRight, 16, s.Muted))...)
	}
	return gg.Column(s.Sheet(width, "", nil, list...))
}

// historyTab lists what the audit log says about the account, day by day.
func (p *Page) historyTab(s *stage.Stage, d *details, r record, width float32) gg.View {
	switch {
	case !d.logged:
		return stage.Column(width, 0)
	case d.logsErr != nil:
		return s.Banner(width, stage.ToneBad, stage.IconWarn, i18n.T("gui.crud.not_loaded", i18n.T("gui.account.tab.history")), d.logsErr.Error())
	case len(d.logs) == 0:
		return blank(s, width, stage.IconLog, i18n.T("gui.account.history_none"))
	}
	logs := d.logs[:min(len(d.logs), historyPage*(d.older+1))]
	var parts []gg.View
	day := ""
	for i, l := range logs {
		if on := tags.Day(l.Timestamp); on != day {
			day = on
			parts = append(parts, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: 36, Sizing: gg.FixedFixed, Color: s.Soft, Radius: gg.NoRadius, Padding: gg.PadVH(0, stage.Pad), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: []gg.View{
				s.Text(on, s.Colors.Text, stage.SizeSmall, true), s.Text(tags.Away(l.Timestamp, time.Now()), s.Muted, stage.SizeSmall, false)}})))
		}
		parts = append(parts, historyRow(s, l, "accounts_history_"+strconv.Itoa(i), width))
	}
	if len(logs) < len(d.logs) {
		parts = append(parts, stage.ListLine(width, 44, s.Button(stage.Button{ID: OlderID, Label: i18n.T("gui.account.history_older", len(d.logs)-len(logs)), Kind: stage.Link, FlushLeft: true, Do: func(*gg.Window) { d.older++ }})))
	}
	view := gg.Column(s.Sheet(width, "", nil, parts...))
	if d.whole {
		return view
	}
	return stage.Column(width, 8, view, s.Paragraph(i18n.T("gui.account.history_partial", d.read), s.Muted, stage.SizeSmall, false, width))
}

// historyRow is what was done, by whom and, if it failed, why.
func historyRow(s *stage.Stage, l client.AuditLog, id string, width float32) gg.View {
	fg, area := s.Accent, s.Selected
	room := width - 2*stage.Pad - rowTile - 12
	var end []gg.View
	if label, tone := insight.ResultLabel(insight.Result(l)); label != "" {
		if tone != stage.ToneGood {
			fg, area = s.Tone(tone)
		}
		end = append(end, s.Badge(label, tone))
		room -= s.PillWidth(label) + 12
	}
	at := l.Timestamp.Local().Format("15:04")
	// all as wide, so that the badges are below each other
	end = append(end, stage.Row(historyTime, 0, stage.Gap(), s.Text(at, s.Muted, stage.SizeSmall, false)))
	room -= historyTime + 2*12
	about := l.Metadata.Hostuser
	if reason := strings.Join(strings.Fields(insight.Detail(l, "error")), " "); reason != "" {
		about = strings.TrimPrefix(about+" · "+reason, " · ")
	}
	texts := []gg.View{short(s, id, i18n.TAuditAction(l.Action), s.Colors.Text, stage.SizeText, true, room)}
	if about != "" {
		texts = append(texts, short(s, id+"_about", about, s.Muted, stage.SizeSmall, false, room))
	}
	return stage.ListLine(width, rowHigh, append([]gg.View{s.Tile(insight.ActionIcon(l.Action), rowTile, fg, area), stage.Column(room, 2, texts...), stage.Gap()}, end...)...)
}

// hostTab shows how the host is reached and what is known about it.
func (p *Page) hostTab(s *stage.Stage, d *details, r record, width float32) gg.View {
	h := r.health
	reach := [][2]string{
		{i18n.T("account.col_host"), r.account.Host},
		{i18n.T("account.col_username"), r.account.Username},
		{i18n.T("account.col_port"), strconv.Itoa(r.account.Port)},
		{i18n.T("account.col_connector"), r.account.Connector},
	}
	known := []stage.Fact{
		{Label: i18n.T("account.col_server"), Said: stage.Said{Text: server(h)}},
		{Label: i18n.T("gui.account.system_key"), Said: stage.Said{Text: stats.OrUnknown(h.SystemKeyType)}},
		{Label: i18n.T("gui.account.col_contact"), Said: since("accounts_host_contact", h.LastContact)},
	}
	if h.Failures > 0 {
		known = append(known, stage.Fact{Label: i18n.T("gui.account.last_failure"), Said: since("accounts_host_failure", h.LastFailure)})
	}
	for _, info := range d.info {
		known = append(known, stage.Fact{Label: info.Label.String(), Said: stage.Said{Text: info.Value.String()}})
	}
	const between = 16
	each, wide := width, width >= 760
	if wide {
		each = (width - between) / 2
	}
	copied := s.CopyTool(CopyHostID, r.account.Address(), i18n.T("gui.account.copy_address"), i18n.T("gui.flow.copied"))
	cards := []gg.View{
		gg.Column(s.Sheet(each, i18n.T("gui.account.host_reach"), copied, s.Facts(each, reach...))),
		gg.Column(s.Sheet(each, i18n.T("gui.account.host_known"), nil, s.FactsSaid(each, known...))),
	}
	view := stage.Column(width, between, cards...)
	if wide {
		view = gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(between), VAlign: gg.VAlignTop, Content: cards}))
	}
	if d.infoErr != nil {
		view = stage.Column(width, 8, view, s.Paragraph(i18n.T("account.form.host_info_error", d.infoErr), s.Bad, stage.SizeSmall, false, width))
	}
	return view
}
