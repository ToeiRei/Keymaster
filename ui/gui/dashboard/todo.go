// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file finds what needs attention and lists it on the dashboard with a
// way to deal with each item.

package dashboard

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// todo is a thing that needs attention, with the way to deal with it.
type todo struct {
	id, icon   string
	tone       stage.Tone
	title, sub string
	button     stage.Button
	// note and lines are what sub tells in one line, for the pointer on it;
	// without a note the title is above the lines
	note  string
	lines []stage.Detail
}

// view is a link to the place that shows the matter.
func view(id string, place kit.Place) stage.Button {
	return stage.Button{ID: id + "_open", Label: i18n.T("gui.dashboard.view"), Kind: stage.Link, Flush: true,
		Do: func(w *gg.Window) { kit.GoTo(w, place) }}
}

func filtered(page, filter, value string) kit.Place {
	return kit.Place{Page: page, Filters: map[string][]string{filter: {value}}}
}

// todos are the things to do, most urgent first.
func (p *Page) todos(d *data, now time.Time) []todo {
	byID := map[client.AccountId]client.Account{}
	for _, a := range d.accounts {
		byID[a.Id] = a
	}
	// the accounts and their health per finding, of the active ones
	found := map[string][]client.AccountHealth{}
	for _, h := range d.health {
		if a, ok := byID[h.Account]; !ok || !a.IsActive {
			continue
		}
		for _, f := range h.Findings {
			found[f.Code] = append(found[f.Code], h)
		}
	}
	accounts := func(hs []client.AccountHealth) []client.Account {
		as := make([]client.Account, len(hs))
		for i, h := range hs {
			as[i] = byID[h.Account]
		}
		return as
	}
	var out []todo

	var waiting []client.Account
	quiet := map[client.AccountId]bool{}
	for _, h := range found[client.FindingFailing] {
		quiet[h.Account] = true
	}
	silent := 0
	for _, a := range d.dirty {
		if account, ok := byID[a.Id]; ok && account.IsActive {
			waiting = append(waiting, account)
			if quiet[a.Id] {
				silent++
			}
		}
	}
	if n := len(waiting); n > 0 {
		sub, note := strings.Join(hosts(waiting), ", "), ""
		if silent > 0 {
			of := i18n.T("gui.dashboard.of_these_not_reached", silent)
			sub = of + ": " + sub
			// above the names it would speak of all of them
			if silent == len(waiting) {
				first := []rune(of)
				first[0] = unicode.ToUpper(first[0])
				note = string(first)
			}
		}
		out = append(out, todo{"todo_dirty", stage.IconUpload, stage.ToneWarn, insight.Count("gui.dashboard.dirty", n), sub,
			stage.Button{ID: DeployID, Label: insight.Count("gui.dashboard.deploy", n), Kind: stage.Primary,
				Do: func(w *gg.Window) { deploy.Run(w, deploy.Deploy, p.cl, waiting, p.Refresh) }}, note, insight.Names(hosts(waiting))})
	}

	reached := func(hs []client.AccountHealth) (sub, note string, lines []stage.Detail) {
		var last time.Time
		for _, h := range hs {
			if h.LastContact.After(last) {
				last = h.LastContact
			}
		}
		all := hosts(accounts(hs))
		names := strings.Join(all, ", ")
		if last.IsZero() {
			return i18n.T("gui.dashboard.never_reached", names), i18n.T("gui.dashboard.tip_never"), insight.Names(all)
		}
		return i18n.T("gui.dashboard.last_reached", names, insight.Day(last)), i18n.T("gui.dashboard.tip_last", insight.Day(last)), insight.Names(all)
	}
	// the other serious findings, each on its own
	for _, code := range client.FindingCodes[:client.SeriousFindings] {
		if hs := found[code]; code != client.FindingFailing && len(hs) > 0 {
			id := "todo_" + code
			out = append(out, todo{id, stage.IconWarn, stage.ToneBad,
				i18n.T("gui.dashboard.finding", stats.FindingName(code), insight.Count("gui.insight.accounts", len(hs))), strings.Join(hosts(accounts(hs)), ", "),
				view(id, kit.Place{Page: "analytics", Key: code}), "", insight.Names(hosts(accounts(hs)))})
		}
	}

	var expired, soon, weak []client.PublicKey
	for _, k := range d.keys {
		switch client.KeyExpiry(k, now) {
		case client.ExpiryPast:
			expired = append(expired, k)
		case client.ExpirySoon:
			soon = append(soon, k)
		}
		if client.WeakKey(k) {
			weak = append(weak, k)
		}
	}
	byExpiry := func(a, b client.PublicKey) int { return a.ExpiresAt.Compare(b.ExpiresAt) }
	slices.SortStableFunc(expired, byExpiry)
	slices.SortStableFunc(soon, byExpiry)
	dated := func(keys []client.PublicKey) []stage.Detail {
		lines := make([]stage.Detail, len(keys))
		for i, k := range keys {
			lines[i] = stage.Detail{Label: keyName(k), Value: insight.Day(k.ExpiresAt)}
		}
		return insight.SumUp(lines)
	}
	if len(expired) > 0 {
		subs := make([]string, len(expired))
		for i, k := range expired {
			subs[i] = i18n.T("gui.dashboard.expired_since", keyName(k), insight.Day(k.ExpiresAt))
		}
		out = append(out, todo{"todo_expired", stage.IconKey, stage.ToneBad, insight.Count("gui.dashboard.expired", len(expired)), strings.Join(subs, ", "),
			view("todo_expired", filtered("publickeys", "expiry", "expired")), "", dated(expired)})
	}
	if len(soon) > 0 {
		out = append(out, todo{"todo_soon", stage.IconDate, stage.ToneWarn, insight.Count("gui.dashboard.soon", len(soon)),
			i18n.T("gui.dashboard.soon_next", insight.Day(soon[0].ExpiresAt), keyName(soon[0])),
			view("todo_soon", filtered("publickeys", "expiry", "soon")), "", dated(soon)})
	}

	// it may just be behind a VPN, so this comes after what needs work
	if hs := found[client.FindingFailing]; len(hs) > 0 {
		sub, note, lines := reached(hs)
		out = append(out, todo{"todo_not_reached", stage.IconOff, stage.ToneMuted,
			insight.Count("gui.dashboard.not_reached", len(hosts(accounts(hs)))), sub,
			view("todo_not_reached", filtered("accounts", "contact", insight.ContactFailing)), note, lines})
	}
	// a failing host is told already; only those merely quiet for long here
	var stale []client.AccountHealth
	for _, h := range found[client.FindingStale] {
		if !insight.Has(h, client.FindingFailing) {
			stale = append(stale, h)
		}
	}
	if len(stale) > 0 {
		sub, note, lines := reached(stale)
		out = append(out, todo{"todo_stale", stage.IconVerify, stage.ToneWarn,
			insight.Count("gui.dashboard.stale", len(hosts(accounts(stale)))), sub,
			view("todo_stale", filtered("accounts", "contact", insight.ContactStale)), note, lines})
	}
	if len(weak) > 0 {
		names := make([]string, len(weak))
		for i, k := range weak {
			names[i] = keyName(k) + " (" + k.Algorithm + ")"
		}
		place := kit.Place{Page: "publickeys"}
		if len(weak) == 1 {
			place.Key = strconv.FormatInt(int64(weak[0].Id), 10)
		}
		out = append(out, todo{"todo_weak", stage.IconWarn, stage.ToneWarn, insight.Count("gui.dashboard.weak", len(weak)), strings.Join(names, ", "),
			view("todo_weak", place), "", insight.Names(names)})
	}

	n, names := 0, []string{}
	for _, code := range client.FindingCodes[client.SeriousFindings:] {
		if c := len(found[code]); c > 0 && code != client.FindingStale {
			n += c
			names = append(names, stats.FindingName(code)+" ("+strconv.Itoa(c)+")")
		}
	}
	if n > 0 {
		out = append(out, todo{"todo_hints", stage.IconInfo, stage.ToneMuted, insight.Count("gui.dashboard.hints", n), strings.Join(names, " · "),
			view("todo_hints", kit.Place{Page: "analytics"}), "", insight.Names(names)})
	}
	return out
}

// hosts are the hosts of accounts, each once.
func hosts(accounts []client.Account) []string {
	var out []string
	for _, a := range accounts {
		if !slices.Contains(out, a.Host) {
			out = append(out, a.Host)
		}
	}
	return out
}

func keyName(k client.PublicKey) string { return cmp.Or(k.Comment, k.Description, k.Algorithm) }

// todoList is the card of the things to do, or that there is nothing.
func (p *Page) todoList(s *stage.Stage, width float32, d *data) gg.ContainerCfg {
	todos := p.todos(d, timeNow())
	title := i18n.T("dashboard.tile_attention")
	if len(todos) == 0 {
		return s.Sheet(width, title, nil, todoRow(s, width, todo{"todo_none", stage.IconCheck, stage.ToneGood, i18n.T("gui.dashboard.quiet_title"), i18n.T("gui.dashboard.quiet_text"),
			stage.Button{ID: VerifyID, Label: i18n.T("menu.verify"), Icon: stage.IconVerify, Do: p.verify}, "", nil}))
	}
	rows := make([]gg.View, len(todos))
	for i, t := range todos {
		rows[i] = todoRow(s, width, t)
	}
	return s.Sheet(width, title, s.Badge(strconv.Itoa(len(todos)), stage.ToneNone), rows...)
}

// todoRow is a symbol, what is the matter and, at the right end, the action.
func todoRow(s *stage.Stage, width float32, t todo) gg.View {
	const tile, between = 36, 12
	fg, area := s.Tone(t.tone)
	button := s.ButtonWidth(t.button.Label)
	if t.button.Icon != "" {
		button += 24
	}
	if t.button.Kind == stage.Link {
		button = s.TextWidth(t.button.Label, stage.SizeText, true) + 8 + 4 + 14
	}
	room := width - 2*stage.Pad - tile - 3*between - button
	title := s.Short(t.title, stage.SizeText, true, room)
	sub := s.Short(t.sub, stage.SizeSmall, false, room)
	texts := stage.Column(room, 3, s.Text(title, s.Colors.Text, stage.SizeText, true), s.Text(sub, s.Muted, stage.SizeSmall, false))
	// the next key to expire stands for several
	if title != t.title || sub != t.sub || t.id == "todo_soon" && len(t.lines) > 1 {
		id := t.id + "_tip"
		texts = s.TextDetails(id, cmp.Or(t.note, t.title), t.lines, gg.Column(stage.Bare(gg.ContainerCfg{ID: id, Width: room, Sizing: gg.FixedFit, Content: []gg.View{texts}})))
	}
	return gg.Row(stage.Bare(gg.ContainerCfg{ID: t.id, Width: width, Sizing: gg.FixedFit, MinHeight: 64, Padding: gg.PadVH(stage.Rest, stage.Pad), Spacing: gg.SpacingPx(between), VAlign: gg.VAlignMiddle, Content: []gg.View{
		s.Tile(t.icon, tile, fg, area), texts, stage.Gap(), s.Button(t.button),
	}}))
}
