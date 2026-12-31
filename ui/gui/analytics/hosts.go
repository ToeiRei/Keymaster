// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file lists what stands out about the accounts, each finding opening to
// its hosts and what helps.

package analytics

import (
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// shownHosts is how many accounts an opened finding shows.
const shownHosts = 8

// finding is a code with the accounts it is about.
type finding struct {
	code     string
	accounts []client.Account
	health   []client.AccountHealth
}

// findings groups the accounts by what stands out about them, in the order
// of the entries of the first of [stats.Sections].
func (d *data) findings() []finding {
	byID := map[client.AccountId]client.Account{}
	for _, a := range d.accounts {
		byID[a.Id] = a
	}
	var out []finding
	for _, code := range client.FindingCodes {
		f := finding{code: code}
		counted := false
		for _, h := range d.health {
			if !insight.Has(h, code) {
				continue
			}
			counted = true
			if a, ok := byID[h.Account]; ok {
				f.accounts, f.health = append(f.accounts, a), append(f.health, h)
			}
		}
		if counted {
			out = append(out, f)
		}
	}
	return out
}

// look is the name, symbol and tone of a finding.
func look(code string) (name, icon string, tone stage.Tone) {
	name, icon, tone = stats.FindingName(code), stage.IconInfo, stage.ToneWarn
	if slices.Index(client.FindingCodes, code) < client.SeriousFindings {
		tone, icon = stage.ToneBad, stage.IconWarn
	}
	switch code {
	case client.FindingFailing:
		name, icon = insight.ContactName(code), stage.IconOff
		tone = stage.ToneWarn
	case client.FindingStale:
		name, icon = insight.ContactName(code), stage.IconDate
	case "rotation_pending":
		icon = stage.IconReload
	case "foreign_login":
		icon = stage.IconWarn
	case "weak_key_line":
		icon = stage.IconKey
	case "untested":
		icon = stage.IconVerify
	}
	return name, icon, tone
}

// hosts are the findings, each opening to its accounts.
func (p *Page) hosts(s *stage.Stage, width float32, d *data) gg.View {
	title := i18n.T("gui.analytics.hosts")
	found := d.findings()
	if len(found) == 0 {
		return stage.Column(width, within, s.Section(title), s.Banner(width, stage.ToneGood, stage.IconCheck, i18n.T("gui.analytics.hosts_none"), i18n.T("analytics.explain.all_good")))
	}
	var rows []gg.View
	for i, f := range found {
		row := p.hostRow(s, width, i, f)
		if p.expanded == f.code {
			// the list is named like the row
			e := d.sections[secHosts].Entries[i]
			e.Label, _, _ = look(f.code)
			row = stage.Column(width, 0, row, p.hostDetails(s, width, e, f))
		}
		rows = append(rows, row)
	}
	return gg.Column(s.Sheet(width, title, nil, rows...))
}

func (p *Page) hostRow(s *stage.Stage, width float32, i int, f finding) gg.View {
	name, icon, tone := look(f.code)
	var names []string
	for _, a := range f.accounts {
		if !slices.Contains(names, a.Host) {
			names = append(names, a.Host)
		}
	}
	count := strconv.Itoa(len(f.accounts))
	arrow := stage.IconDown
	if p.expanded == f.code {
		arrow = stage.IconUp
	}
	const pad, sym, spacing, chevron = stage.Pad, 32, 12, 16
	room := width - 2*pad - sym - chevron - 4*spacing - s.TextWidth(count, stage.SizeText, false)
	all := strings.Join(names, ", ")
	sub := s.Short(all, stage.SizeSmall, false, room)
	fg, area := s.Tone(tone)
	texts := stage.Column(room, 2, s.Text(s.Short(name, stage.SizeText, true, room), s.Colors.Text, stage.SizeText, true), s.Text(sub, s.Muted, stage.SizeSmall, false))
	if sub != all {
		id := RowID(secHosts, i) + "_tip"
		texts = s.TextDetails(id, name, insight.Names(names), gg.Column(stage.Bare(gg.ContainerCfg{ID: id, Width: room, Sizing: gg.FixedFit, Content: []gg.View{texts}})))
	}
	code := f.code
	return s.ListRow(RowID(secHosts, i), name+": "+count, width, 60, func(*gg.Window) {
		if p.expanded == code {
			p.expanded = ""
		} else {
			p.expanded = code
		}
	}, s.Tile(icon, sym, fg, area), texts, stage.Gap(), s.Text(count, s.Colors.Text, stage.SizeText, false), s.Icon(arrow, chevron, s.Muted))
}

// hostDetails explain an opened finding, name its accounts and offer what
// helps.
func (p *Page) hostDetails(s *stage.Stage, width float32, e stats.Entry, f finding) gg.View {
	// under the name of the finding
	const indent = stage.Pad + 32 + 12
	inner := width - indent - stage.Pad
	views := []gg.View{s.Paragraph(e.Explain, s.Muted, stage.SizeText, false, min(720, inner))}
	var lines []gg.View
	for i, a := range f.accounts {
		if i == shownHosts {
			lines = append(lines, s.Text(i18n.T("gui.analytics.hosts_more", len(f.accounts)-shownHosts), s.Muted, stage.SizeSmall, false))
			break
		}
		lines = append(lines, p.hostLine(s, inner, a, f.health[i], f.code))
	}
	views = append(views, stage.Column(inner, 0, lines...))
	accounts := f.accounts
	done := p.Refresh
	views = append(views, stage.Flow(inner, 8,
		s.Button(stage.Button{ID: DeployID, Label: i18n.T("menu.deploy"), Icon: stage.IconUpload, Kind: stage.Primary,
			Do: func(w *gg.Window) { deploy.Run(w, deploy.Deploy, p.cl, accounts, done) }}),
		s.Button(stage.Button{ID: RotateID, Label: i18n.T("analytics.btn_rotate"), Icon: stage.IconReload,
			Do: func(w *gg.Window) { deploy.Rotate(w, p.cl, accounts, done) }}),
		s.Button(stage.Button{ID: OpenID, Label: i18n.T("gui.analytics.open_list"), Kind: stage.Link,
			Do: func(*gg.Window) { p.open(e) }})))
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(4, stage.Pad, stage.Pad, indent), Spacing: gg.SpacingPx(8), Content: views}))
}

// hostLine is an account of a finding: a row that leads to it and, at its
// end, what is known about its host.
func (p *Page) hostLine(s *stage.Stage, width float32, a client.Account, h client.AccountHealth, code string) gg.View {
	var facts []string
	for _, f := range h.Findings {
		if f.Code == code && f.Detail != "" {
			facts = append(facts, f.Detail)
		}
	}
	if h.LastContact.IsZero() {
		facts = append(facts, i18n.T("gui.analytics.not_reached_yet"))
	} else {
		facts = append(facts, i18n.T("gui.analytics.last_reached", insight.Day(h.LastContact)))
	}
	const tool, pad, spacing = 24, 8, 12
	row := width - tool - 4
	id := strconv.FormatInt(int64(a.Id), 10)
	address := a.Address()
	room := row - 2*pad - spacing
	name := s.Short(address, stage.SizeText, false, room*.55)
	all := strings.Join(facts, " · ")
	rest := room - s.TextWidth(name, stage.SizeText, false) - spacing
	detail := s.Short(all, stage.SizeSmall, false, rest)
	texts := []gg.View{s.Text(name, s.Colors.Text, stage.SizeText, false), stage.Gap(), s.Text(detail, s.Muted, stage.SizeSmall, false)}
	button := s.RowButton("host_"+id, address, row, 36, false, func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: "accounts", Key: id}) }, texts...)
	if name != address || detail != all {
		button = insight.Hover(s, "host_"+id+"_tip", address+"\n"+all, button)
	}
	return stage.Row(width, 4, button,
		s.Button(stage.Button{ID: InfoID + "_" + id, Label: i18n.T("gui.host_info"), Icon: stage.IconInfo, Kind: stage.Symbol, Do: func(w *gg.Window) { showInfo(w, p.cl, a) }}))
}

// open lists what e counts.
func (p *Page) open(e stats.Entry) {
	back := func(*gg.Window) { p.list = nil }
	switch {
	case e.Accounts != nil:
		p.list = newAccounts(p.cl, e, back, p.Refresh)
	case e.Keys != nil:
		p.list = newKeys(p.cl, e, back)
	}
}
