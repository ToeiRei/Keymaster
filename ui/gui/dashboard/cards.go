// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// sideBySide is the width from which the two cards stand beside each other.
const (
	sideBySide = 680
	cardPad    = stage.Pad
	// chartHeight is the least of the chart, chartRest what is around it
	// and not around the entries
	chartHeight, chartRest = 180, 88
	// recentHeight is the height of an entry
	recentHeight = 60
)

// cards are the activity per week and the newest entries of the audit log.
func (p *Page) cards(s *stage.Stage, width float32, d *data) gg.View {
	each := width
	if width >= sideBySide {
		each = (width - gap) / 2
	}
	left, right := weekCard(s, each, chartHeight, d), p.recentCard(s, each, d)
	if width >= sideBySide {
		// as tall as the entries beside it
		left = weekCard(s, each, max(chartHeight, float32(len(d.entries()))*(recentHeight+1)-1-chartRest), d)
	}
	if width < sideBySide {
		return stage.Column(width, gap, gg.Column(left), gg.Column(right))
	}
	left.Sizing, right.Sizing = gg.FixedFill, gg.FixedFill
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(gap), Content: []gg.View{gg.Column(left), gg.Column(right)}}))
}

// card is a [stage.Stage.Sheet] with one part.
func card(s *stage.Stage, width float32, title string, end gg.View, views ...gg.View) gg.ContainerCfg {
	return s.Sheet(width, title, end, stage.Inset(width, stage.Rest, views...))
}

// week is what was done in one week.
type week struct {
	number           int
	deploys, verifys int
}

func (d *data) weekly() []week {
	now := timeNow()
	out := make([]week, weeks)
	for i := range out {
		start := insight.Monday(now).AddDate(0, 0, -7*(weeks-1-i))
		end := start.AddDate(0, 0, 7)
		_, out[i].number = start.ISOWeek()
		for _, op := range d.history.Ops {
			switch {
			case op.At.Before(start) || !op.At.Before(end):
			case op.Deploy:
				out[i].deploys++
			default:
				out[i].verifys++
			}
		}
	}
	return out
}

// scale is the top of an axis for a largest value of n; its half is whole.
func scale(n int) int {
	for f := 1; ; f *= 10 {
		for _, top := range []int{4, 10, 20, 50} {
			if top*f >= n {
				return top * f
			}
		}
	}
}

func weekCard(s *stage.Stage, width, tall float32, d *data) gg.ContainerCfg {
	colors := insight.Colors(s)
	inner := width - 2*cardPad
	list := d.weekly()
	legend := func(c gg.Color, label string) []gg.View {
		return []gg.View{stage.Row(0, 8, insight.Square(c), s.Text(label, s.Colors.Text, stage.SizeSmall, false))}
	}
	keys := append(legend(colors.Series1, i18n.T("menu.deploy")), legend(colors.Series2, i18n.T("menu.verify"))...)
	current := list[len(list)-1]
	summary := i18n.T("dashboard.week_summary", i18n.T("insight.week", current.number), current.deploys, current.verifys)
	most := 0
	for _, x := range list {
		most = max(most, x.deploys+x.verifys)
	}
	if most == 0 {
		summary = i18n.T("dashboard.weeks_none")
	}
	if d.history.Missing(insight.Monday(timeNow()).AddDate(0, 0, -7*(weeks-1))) {
		summary = i18n.T("dashboard.weeks_partial")
	}
	if most == 0 && !d.history.Missing(insight.Monday(timeNow()).AddDate(0, 0, -7*(weeks-1))) {
		return card(s, width, i18n.T("dashboard.weeks"), nil, nothing(s, inner, 222, summary))
	}
	used := s.TextWidth(i18n.T("menu.deploy"), stage.SizeSmall, false) + s.TextWidth(i18n.T("menu.verify"), stage.SizeSmall, false) + 2*18 + 16
	views := []gg.View{stage.Row(inner, 16, keys...), s.Paragraph(summary, s.Muted, stage.SizeSmall, false, inner)}
	if used+s.TextWidth(summary, stage.SizeSmall, false)+24 <= inner {
		views = []gg.View{stage.Row(inner, 16, append(keys, stage.Gap(), s.Text(summary, s.Muted, stage.SizeSmall, false))...)}
	}
	return card(s, width, i18n.T("dashboard.weeks"), nil, append(views, weekChart(s, inner, tall, list, most))...)
}

// nothing says in the middle of a card why it is empty.
func nothing(s *stage.Stage, width, height float32, text string) gg.View {
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(10), Content: []gg.View{
		s.Icon(stage.IconChart, 24, s.Muted), s.Centered(text, s.Muted, stage.SizeText, false, min(320, width)),
	}}))
}

// weekChart is a column per week, deploys under verifies. The bars are
// drawn; over each column lies an area that tells its numbers.
func weekChart(s *stage.Stage, width, height float32, list []week, most int) gg.View {
	const top, between = 9, 2
	colors := insight.Colors(s)
	limit := scale(most)
	// what the largest number at the axis takes
	axis := float32(int(s.TextWidth(strconv.Itoa(limit), stage.SizeSmall, false))) + 12
	plot := width - axis
	slot := plot / float32(len(list))
	bar := min(24, slot*.6)
	base := height - 1
	var b strings.Builder
	var over []gg.View
	at := func(x, y float32, v gg.View) {
		over = append(over, stage.At(x, y, v))
	}
	for i, value := range []int{limit, limit / 2, 0} {
		y := top + (base-top)*float32(i)/2
		fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="1" fill="%s"/>`, axis, y-.5, plot, s.Hex(s.Colors.Line))
		label := strconv.Itoa(value)
		at(axis-10-s.TextWidth(label, stage.SizeSmall, false), y-8, s.Text(label, s.Muted, stage.SizeSmall, false))
	}
	for i, x := range list {
		left := axis + slot*float32(i) + (slot-bar)/2
		// drawn is the top of the column so far, bottom where it will be
		bottom, drawn, grown := base, base, stage.Grow(s.W, "weeks", i)
		part := func(n int, c gg.Color) {
			if n == 0 {
				return
			}
			h := max(3, (base-top)*float32(n)/float32(limit))
			fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill="%s"/>`, left, drawn-h*grown, bar, h*grown, min(3, h*grown/2), s.Hex(c))
			drawn -= h*grown + between
			bottom -= h + between
		}
		part(x.deploys, colors.Series1)
		part(x.verifys, colors.Series2)
		if bottom < base {
			// the whole column tells its numbers, low bars are hard to hit
			id := "week_" + strconv.Itoa(i)
			at(left, bottom, s.Details(id, i18n.T("insight.week", x.number), insight.OpLines(s, x.deploys, x.verifys, 0),
				gg.Row(stage.Bare(gg.ContainerCfg{ID: id, Width: bar, Height: base - bottom, Sizing: gg.FixedFixed}))))
		}
	}
	labels := make([]gg.View, len(list))
	for i, x := range list {
		label := i18n.T("insight.week", x.number)
		if s.TextWidth(label, stage.SizeSmall, false) > slot-4 {
			label = strconv.Itoa(x.number)
		}
		labels[i] = gg.Row(stage.Bare(gg.ContainerCfg{Width: slot, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Content: []gg.View{s.Text(label, s.Muted, stage.SizeSmall, false)}}))
	}
	canvas := stage.Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Content: append([]gg.View{stage.Picture(b.String(), width, height, width)}, over...)})
	stage.Seen(&canvas, "weeks")
	chart := gg.Canvas(canvas)
	return stage.Column(width, 6, chart, stage.Row(width, 0, gg.Row(stage.Bare(gg.ContainerCfg{Width: axis, Height: 1, Sizing: gg.FixedFixed})), stage.Row(plot, 0, labels...)))
}

// entry is one line of the recent activity.
type entry struct {
	icon                       string
	action, subject, when, tip string
	result                     string
	id                         client.AuditLogId
}

// entries are the newest ones to show; the requests that only announce what
// each account then records are left out.
func (d *data) entries() []entry {
	var out []entry
	for _, l := range d.logs {
		if strings.HasSuffix(l.Action, ".requested") {
			continue
		}
		e := entry{id: l.Id, icon: actionIcon(l.Action), action: i18n.TAuditAction(l.Action), subject: d.subject(l), result: insight.Result(l), when: insight.Moment(l.Timestamp)}
		if l.Metadata.Hostuser != "" {
			e.when += ", " + l.Metadata.Hostuser
		}
		e.tip = strings.TrimSpace(e.action+" "+e.subject) + "\n" + e.when
		if reason := insight.Detail(l, "error"); reason != "" {
			e.tip += "\n" + reason
		}
		if out = append(out, e); len(out) == recent {
			break
		}
	}
	return out
}

// subject is what l was done to, in a few words.
func (d *data) subject(l client.AuditLog) string {
	kind, _, _ := strings.Cut(l.Action, ".")
	ids := cmp.Or(insight.Detail(l, "accountIds"), insight.Detail(l, "publicKeyIds"), insight.Detail(l, "ids"))
	if strings.Contains(ids, ",") {
		n := strings.Count(ids, ",") + 1
		if kind == "public_key" {
			return insight.Count("dashboard.keys", n)
		}
		return insight.Count("insight.accounts", n)
	}
	switch kind {
	case "account":
		id := cmp.Or(insight.Detail(l, "accountId"), insight.Detail(l, "id"), ids)
		if i := slices.IndexFunc(d.accounts, func(a client.Account) bool { return insight.AccountKey(a.Id) == id }); i >= 0 {
			return d.accounts[i].Address()
		}
		if user, host := insight.Detail(l, "username"), insight.Detail(l, "host"); user != "" && host != "" {
			port, _ := strconv.Atoi(insight.Detail(l, "port"))
			return client.Address(user, host, cmp.Or(port, 22))
		}
		return strings.TrimSuffix(insight.Detail(l, "connection"), ":22")
	case "public_key":
		id := cmp.Or(insight.Detail(l, "publicKeyId"), insight.Detail(l, "id"), ids)
		if comment := insight.Detail(l, "comment"); comment != "" {
			return comment
		}
		if i := slices.IndexFunc(d.keys, func(k client.PublicKey) bool { return strconv.FormatInt(int64(k.Id), 10) == id }); i >= 0 {
			return keyName(d.keys[i])
		}
	case "tag", "device":
		return cmp.Or(insight.Detail(l, "tag"), insight.Detail(l, "name"))
	}
	return d.format.Details(l)
}

func (p *Page) recentCard(s *stage.Stage, width float32, d *data) gg.ContainerCfg {
	link := s.Button(stage.Button{ID: AuditID, Label: i18n.T("menu.auditlog"), Kind: stage.Link, Flush: true,
		Do: func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "auditlog"}) }})
	title := i18n.T("dashboard.recent_activity")
	entries := d.entries()
	if len(entries) == 0 {
		return card(s, width, title, link, nothing(s, width-2*cardPad, 222, i18n.T("dashboard.no_recent_activity")))
	}
	rows := make([]gg.View, len(entries))
	for i, e := range entries {
		rows[i] = recentRow(s, width, i, e)
	}
	return s.Sheet(width, title, link, rows...)
}

// actionIcon is the symbol of an action of the audit log.
func actionIcon(action string) string {
	switch {
	case strings.Contains(action, "deploy"):
		return stage.IconUpload
	case strings.Contains(action, "verif"):
		return stage.IconVerify
	case strings.Contains(action, "rotate"):
		return stage.IconReload
	}
	kind, _, _ := strings.Cut(action, ".")
	for prefix, icon := range map[string]string{"account": stage.IconAccount, "public_key": stage.IconKey, "system_key": stage.IconReload, "rule": stage.IconRule, "link": stage.IconRule,
		"tag": stage.IconTag, "device": stage.IconDevice, "data": stage.IconData} {
		if strings.HasPrefix(kind, prefix) {
			return icon
		}
	}
	return stage.IconLog
}

// recentRow is a symbol, what was done to what over when, and how it ended if
// that is worth a word.
func recentRow(s *stage.Stage, width float32, i int, e entry) gg.View {
	const tile, between = 32, 12
	fg, area := s.Accent, s.Selected
	var badge gg.View
	room := width - 2*cardPad - tile - between
	if label, tone := result(e.result); label != "" {
		if badge = s.Badge(label, tone); tone != stage.ToneGood {
			fg, area = s.Tone(tone)
		}
		// and what is between the text, the gap and the badge
		room -= s.PillWidth(label) + 2*between
	}
	cut := false
	short := func(text string, bold bool, size, width float32) string {
		out := s.Short(text, size, bold, width)
		cut = cut || out != text
		return out
	}
	first := []gg.View{s.Text(short(e.action, true, stage.SizeText, room), s.Colors.Text, stage.SizeText, true)}
	second := e.when
	if left := room - s.TextWidth(e.action, stage.SizeText, true) - 6; e.subject != "" && left > 60 {
		first = append(first, s.Text(short(e.subject, false, stage.SizeText, left), s.Muted, stage.SizeText, false))
	} else if e.subject != "" {
		second = e.subject + " · " + e.when
	}
	texts := stage.Column(room, 3, stage.Row(0, 6, first...), s.Text(short(second, false, stage.SizeSmall, room), s.Muted, stage.SizeSmall, false))
	// the tooltip also tells why something failed
	if cut || strings.Count(e.tip, "\n") > 1 {
		texts = insight.Hover(s, "recent_"+strconv.Itoa(i)+"_tip", e.tip, texts)
	}
	row := []gg.View{s.Tile(e.icon, tile, fg, area), texts}
	if badge != nil {
		row = append(row, stage.Gap(), badge)
	}
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: recentHeight, Sizing: gg.FixedFixed, Padding: gg.PadVH(0, cardPad), Spacing: gg.SpacingPx(between), VAlign: gg.VAlignMiddle, Content: row}))
}

func result(r string) (string, stage.Tone) {
	switch r {
	case "success":
		return i18n.T("dashboard.result_success"), stage.ToneGood
	case "error", "failed":
		return i18n.T("dashboard.result_failed"), stage.ToneBad
	case "partial":
		return i18n.T("dashboard.result_partial"), stage.ToneWarn
	}
	return "", stage.ToneNone
}
