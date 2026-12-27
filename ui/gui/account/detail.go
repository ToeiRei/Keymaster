// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// IDs of the card beside the list and of the details page. The tabs are
// [TabsID] with "_" and keys, rules, history or host.
const (
	CardID         = "accounts_card"
	CardDeployID   = CardID + "_deploy"
	CardVerifyID   = CardID + "_verify"
	CardMoreID     = CardID + "_more"
	CardDetailsID  = CardID + "_open"
	BackToListID   = "accounts_back"
	DetailDeployID = "accounts_detail_deploy"
	DetailVerifyID = "accounts_detail_verify"
	DetailMoreID   = "accounts_detail_more"
	detailMenu     = "accounts_detail_menu_"
	TabsID         = "accounts_tab"
	KeysID         = "accounts_keys"
)

// The tabs of the details page.
const (
	tabKeys    = "keys"
	tabRules   = "rules"
	tabHistory = "history"
	tabHost    = "host"
)

// cardSources is how many sources of keys the card names; cardChrome is what
// the page has above and below the card.
const (
	cardSources = 6
	cardChrome  = 200
	// detailButtons is the room the buttons of the details head take
	detailButtons = 280
)

// detailTitleID is the head of the details, which has the focus at first.
const detailTitleID = "accounts_detail_title"

// details is the page of one account.
type details struct {
	id    client.AccountId
	tab   string
	keys  *table.Table[client.Access]
	named *snapshot
	// account is the account as last read
	account client.Account
	find    string
	focus   kit.Focuser

	// what is read for this page alone, as of the load numbered load
	load     int64
	access   []client.Access
	info     []client.HostInfo
	infoErr  error
	accessed bool
	logs     []client.AuditLog
	whole    bool
	logsErr  error
	logged   bool
}

// showDetails fills the page with the account id.
func (p *Page) showDetails(w *gg.Window, id client.AccountId) {
	d := &details{id: id, tab: tabKeys}
	d.keys = keyTable(d)
	p.open = d
	stage.ClosePopups(w)
	w.InvalidateLayout()
}

// back shows the list again, as it was left.
func (p *Page) back(w *gg.Window) {
	p.open = nil
	w.SetFocus(ID)
	w.InvalidateLayout()
}

// Trace is the account whose details fill the page.
func (p *Page) Trace() string {
	if p.open == nil {
		return ""
	}
	return accountKey(p.open.id)
}

// Retrace shows the details of an account again, or the list.
func (p *Page) Retrace(w *gg.Window, key string) {
	if key == p.Trace() {
		return
	}
	for _, r := range p.list.All() {
		if accountKey(r.account.Id) == key {
			p.showDetails(w, r.account.Id)
			return
		}
	}
	p.back(w)
}

// readDetails reads what the details page shows beyond the list, again after
// every load of the list.
func (p *Page) readDetails(w *gg.Window, d *details, r record) {
	if d.load == r.data.load {
		return
	}
	d.load, d.named, d.account = r.data.load, r.data, r.account
	if !d.accessed {
		d.keys.SetItems(r.access)
	}
	type read struct {
		access  []client.Access
		accErr  error
		info    []client.HostInfo
		infoErr error
		logs    []client.AuditLog
		whole   bool
		logsErr error
	}
	id, load := d.id, d.load
	kit.Load(w, func(ctx context.Context) (out read, _ error) {
		out.access, out.accErr = p.cl.ListAccountAccess(ctx, id)
		out.info, out.infoErr = p.cl.AccountHostInfo(ctx, id)
		out.logs, out.whole, out.logsErr = auditdisplay.Newest(ctx, p.cl, 0)
		return out, nil
	}, func(_ *gg.Window, out read, _ error) {
		if d.load != load {
			return
		}
		if out.accErr == nil {
			d.access, d.accessed = out.access, true
			d.keys.SetItems(out.access)
		}
		d.info, d.infoErr = out.info, out.infoErr
		d.logs, d.whole, d.logsErr, d.logged = concerning(out.logs, id), out.whole, out.logsErr, true
	})
}

// concerning are the finished entries of logs about the account id.
func concerning(logs []client.AuditLog, id client.AccountId) []client.AuditLog {
	want := accountKey(id)
	named := func(list string) bool {
		return slices.ContainsFunc(strings.Split(list, ","), func(v string) bool { return strings.TrimSpace(v) == want })
	}
	var out []client.AuditLog
	for _, l := range logs {
		if strings.HasSuffix(l.Action, ".requested") {
			continue
		}
		if slices.ContainsFunc(l.Details, func(d client.AuditLogDetail) bool {
			switch d.Key {
			case "accountId", "accountIds":
				return named(d.Value)
			case "id", "ids":
				return strings.HasPrefix(l.Action, "account.") && named(d.Value)
			}
			return false
		}) {
			out = append(out, l)
		}
	}
	return out
}

// short is text cut to width, the whole of it in a tooltip.
func short(s *stage.Stage, id, text string, c gg.Color, size float32, bold bool, width float32) gg.View {
	cut := s.Short(text, size, bold, width)
	view := s.Text(cut, c, size, bold)
	if cut == text {
		return view
	}
	return s.Hint(id, text, view)
}

// menu is what one can do with the account of r besides deploying and
// verifying it; prefix starts the IDs of the entries.
func (p *Page) menu(r record, prefix string) []stage.Item {
	one := []record{r}
	active, activeLabel, activeIcon := !r.account.IsActive, "account.btn_deactivate", stage.IconOff
	if active {
		activeLabel, activeIcon = "account.btn_activate", stage.IconPower
	}
	return []stage.Item{
		{ID: prefix + "edit", Icon: stage.IconEdit, Label: i18n.T("crud.btn_edit"), Note: kit.ShortcutOf(kit.Edit), Do: func(w *gg.Window) { p.list.StartEdit(w, r) }},
		{ID: prefix + "tags", Icon: stage.IconTag, Label: p.tagsAction().Label, Do: func(w *gg.Window) { p.list.OpenEditor(w, p.tagsAction().Editor(one)) }},
		{ID: prefix + "rotate", Icon: stage.IconReload, Label: i18n.T("account.btn_rotate"), Do: func(w *gg.Window) { p.rotate(w, one) }},
		{ID: prefix + "probe", Icon: stage.IconSearch, Label: i18n.T("account.btn_probe"), Do: func(w *gg.Window) { p.probe(w, r) }},
		{ID: prefix + "transfer", Icon: stage.IconMove, Label: i18n.T("account.btn_transfer"), Do: func(w *gg.Window) { p.confirmTransfer(w, r) }},
		{ID: prefix + "active", Icon: activeIcon, Label: i18n.T(activeLabel), Do: func(w *gg.Window) { p.setActive(active)(w, one) }},
		{ID: prefix + "delete", Icon: stage.IconTrash, Label: i18n.T("crud.delete"), Note: kit.ShortcutOf(kit.Delete), Danger: true, Line: true, Do: func(w *gg.Window) { p.confirmDecommission(w, one) }},
	}
}

// source is a side of the rules that give an account keys.
type source struct {
	name string
	keys int
}

// ruleKeys names the key side of rule: a tag, one key or all of them.
func ruleKeys(rule client.Rule, keys []client.PublicKey) string {
	switch {
	case rule.PublicKeyTag != "":
		return rule.PublicKeyTag
	case rule.AllKeys():
		return i18n.T("rules.all_keys")
	}
	if i := slices.IndexFunc(keys, func(k client.PublicKey) bool { return k.Id == rule.PublicKeyId }); i >= 0 {
		return cmp.Or(keys[i].Comment, keys[i].Algorithm)
	}
	return ruleset.KeyText(rule, keys)
}

// sources counts the keys of r by where their rules take them from, the
// oldest rule first.
func sources(r record) []source {
	var out []source
	rules := slices.Clone(r.data.rules)
	slices.SortFunc(rules, func(a, b client.Rule) int { return cmp.Compare(a.Id, b.Id) })
	counted := map[string]map[client.PublicKeyId]bool{}
	for _, rule := range rules {
		for _, a := range r.access {
			if !slices.ContainsFunc(a.Via, func(v client.AccessSource) bool { return v.Rule == rule.Id }) {
				continue
			}
			name := ruleKeys(rule, r.data.keys)
			if counted[name] == nil {
				counted[name] = map[client.PublicKeyId]bool{}
				out = append(out, source{name: name})
			}
			counted[name][a.PublicKey.Id] = true
		}
	}
	for i := range out {
		out[i].keys = len(counted[out[i].name])
	}
	return out
}

func keyCount(n int) string {
	if n == 1 {
		return i18n.T("account.card.key_one")
	}
	return i18n.T("account.card.key_count", n)
}

// card sums up the selected account beside the list.
func (p *Page) card(s *stage.Stage, r record, width float32) gg.View {
	// what the border of the card leaves
	room := width - 2
	inner := room - 2*stage.Pad
	one := []record{r}
	head := p.list.DetailHead(s, width, inner, func(inner float32) gg.View {
		head := []gg.View{short(s, CardID+"_name", r.account.Address(), s.Colors.Text, 17, true, inner)}
		if r.account.Description != "" {
			head = append(head, short(s, CardID+"_description", r.account.Description, s.Muted, stage.SizeSmall, false, inner))
		}
		return stage.Column(inner, 2, head...)
	})
	state := r.state()
	facts := [][2]string{{i18n.T("account.col_contact"), contact(r.health)}}
	if insight.Has(r.health, client.FindingFailing) {
		facts = append(facts, [2]string{i18n.T("account.last_try"), i18n.T("account.last_try_failed", form.FormatTime(r.health.LastFailure))})
	}
	facts = append(facts, [2]string{i18n.T("account.col_port"), strconv.Itoa(r.account.Port)}, [2]string{i18n.T("account.col_server"), server(r.health)})
	about := []gg.View{
		head,
		s.Badge(stateLabel(state), stateTone(state)),
		stage.Row(inner, 8,
			s.Button(stage.Button{ID: CardDeployID, Label: i18n.T("account.btn_deploy"), Kind: stage.Primary, Do: func(w *gg.Window) { p.runOn(deploy.Deploy)(w, one) }}),
			s.Button(stage.Button{ID: CardVerifyID, Label: i18n.T("account.btn_verify"), Do: func(w *gg.Window) { p.runOn(deploy.Verify)(w, one) }}),
			s.MoreButton(CardMoreID, i18n.T("crud.more"), p.menu(r, CardID+"_menu_"), nil),
		),
	}
	if len(r.account.Tags) > 0 {
		about = append(about, s.AllTags(p.stageTags(r.account), inner))
	}

	line := func(views ...gg.View) gg.View { return stage.ListLine(room, 44, views...) }
	parts := []gg.View{stage.Inset(room, stage.Rest, about...), s.Facts(room, facts...),
		s.SheetHead(room, i18n.T("account.btn_access"), s.Text(strconv.Itoa(len(r.access)), s.Colors.Text, stage.SizeText, true))}
	if len(r.access) == 0 {
		parts = append(parts, line(s.Paragraph(i18n.T("account.card.no_keys"), s.Muted, stage.SizeText, false, inner)))
	}
	all := sources(r)
	for i, src := range all[:min(len(all), cardSources)] {
		count := keyCount(src.keys)
		parts = append(parts, line(short(s, CardID+"_source_"+strconv.Itoa(i), src.name, s.Colors.Text, stage.SizeText, false, inner-s.TextWidth(count, stage.SizeText, false)-24),
			stage.Gap(), s.Text(count, s.Muted, stage.SizeText, false)))
	}
	if more := len(all) - cardSources; more > 0 {
		parts = append(parts, line(s.Text(i18n.T("account.card.more_sources", more), s.Muted, stage.SizeText, false)))
	}
	parts = append(parts, line(s.Button(stage.Button{ID: CardDetailsID, Label: i18n.T("account.card.details"), Kind: stage.Link, FlushLeft: true, Do: func(w *gg.Window) { p.showDetails(w, r.account.Id) }})))

	// as high as its content, scrolling where the window is lower
	card := s.Card(width, gg.Column(stage.Bare(gg.ContainerCfg{ID: CardID + "_" + accountKey(r.account.Id), Width: room, MaxHeight: max(stage.Under(s.W)-cardChrome, 240), Sizing: gg.FixedFit,
		Scrollable: true, ScrollMode: gg.ScrollVerticalOnly, ScrollbarCfgY: s.Scrollbar(), Spacing: gg.NoSpacing, Content: s.Divided(parts...)})))
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Content: []gg.View{gg.Column(card)}}))
}

// detailsHeader is the head of the details page: the way back, the account
// and what to do with it.
func (p *Page) detailsHeader(w *gg.Window, r record) gg.View {
	s, room := stage.New(w), kit.Room(w)
	one := []record{r}
	buttons := stage.Row(0, 8,
		s.Button(stage.Button{ID: DetailDeployID, Label: i18n.T("account.btn_deploy"), Kind: stage.Primary, Do: func(w *gg.Window) { p.runOn(deploy.Deploy)(w, one) }, OnEscape: p.back}),
		s.Button(stage.Button{ID: DetailVerifyID, Label: i18n.T("account.btn_verify"), Do: func(w *gg.Window) { p.runOn(deploy.Verify)(w, one) }, OnEscape: p.back}),
		s.MoreButton(DetailMoreID, i18n.T("crud.more"), p.menu(r, detailMenu), p.back),
	)
	state := r.state()
	badge := s.TextWidth(stateLabel(state), stage.SizeSmall, true) + 32
	// the buttons go below where the name would be cut beside them
	width := room - detailButtons
	stacked := width < min(s.TextWidth(r.account.Address(), stage.SizeTitle, true), 420)+badge
	if stacked {
		width = room
	}
	title := []gg.View{stage.Row(0, 12, short(s, "accounts_detail_name", r.account.Address(), s.Colors.Text, stage.SizeTitle, true, width-badge), s.Badge(stateLabel(state), stateTone(state)))}
	if r.account.Description != "" {
		title = append(title, short(s, "accounts_detail_description", r.account.Description, s.Muted, stage.SizeSmall, false, width))
	}
	if len(r.account.Tags) > 0 {
		title = append(title, gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(8, 0, 0, 0), Content: []gg.View{s.AllTags(p.stageTags(r.account), width)}})))
	}
	// it takes the focus, so Esc leads back without a ring on any button
	head := gg.Column(stage.Bare(gg.ContainerCfg{ID: detailTitleID, Focusable: true, Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(2), Content: title,
		A11YRole: gg.AccessRoleHeading, A11YCfg: gg.A11YCfg{A11YLabel: r.account.Address()},
		OnKeyDown: func(ctx gg.EventCtx) {
			if ctx.Event.KeyCode == gg.KeyEscape {
				p.back(ctx.Window)
				ctx.Consume()
			}
		}}))
	line := gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(16), VAlign: gg.VAlignTop, Content: []gg.View{head, stage.Gap(), buttons}}))
	if stacked {
		line = stage.Column(room, 12, head, buttons)
	}
	return stage.Column(room, 8,
		s.Button(stage.Button{ID: BackToListID, Label: i18n.T("account.entity_plural"), Kind: stage.Link, FlushLeft: true, Icon: stage.IconLeft, Do: p.back, OnEscape: p.back}),
		line)
}

// detailsView is the body of the details page.
func (p *Page) detailsView(w *gg.Window, r record) gg.View {
	d := p.open
	d.focus.Focus(w, detailTitleID)
	p.readDetails(w, d, r)
	s, room := stage.New(w), kit.Room(w)
	content := p.banners(s, r, room)
	tabs := []stage.Option{
		{Value: tabKeys, Label: i18n.T("account.btn_access")},
		{Value: tabRules, Label: i18n.T("rules.entity_plural")},
		{Value: tabHistory, Label: i18n.T("account.tab.history")},
		{Value: tabHost, Label: i18n.T("account.col_host")},
	}
	pills := min(s.SegmentWidth(tabs), room)
	bar := []gg.View{s.Segment(TabsID, tabs, d.tab, room, func(_ *gg.Window, v string) { d.tab = v })}
	if d.tab == tabKeys {
		// the search is at the end of the line, or below where it is too short
		left := room - pills - 16
		if left < 180 {
			left = room
		}
		bar = append(bar, stage.Gap(), p.keysSearch(s, d, min(280, left)))
	}
	content = append(content, stage.Flow(room, 8, bar...))
	if d.tab != tabKeys || room-pills-16 >= 180 {
		content[len(content)-1] = stage.Row(room, 0, bar...)
	}
	switch d.tab {
	case tabRules:
		content = append(content, p.rulesTab(s, r, room))
	case tabHistory:
		content = append(content, p.historyTab(s, d, r, room))
	case tabHost:
		content = append(content, p.hostTab(s, d, r, room))
	default:
		content = append(content, d.keys.View(w))
	}
	return kit.PageScroll(w, "accounts_detail_"+accountKey(r.account.Id), content...)
}

// banners tell what is to be done about the account, nothing if all is well.
func (p *Page) banners(s *stage.Stage, r record, width float32) []gg.View {
	var out []gg.View
	add := func(tone kit.Tone, title, text string) {
		icon := stage.IconWarn
		if tone == kit.ToneMuted {
			tone, icon = stage.ToneNone, stage.IconInfo
		}
		out = append(out, s.Banner(width, tone, icon, title, text))
	}
	h := r.health
	for _, f := range h.Findings {
		text := ""
		tone := kit.ToneWarn
		switch f.Code {
		case client.FindingFailing:
			text, tone = i18n.T("account.banner.failing", h.Failures, cmp.Or(form.FormatTime(h.LastFailure), i18n.T("crud.never"))), kit.ToneMuted
		case client.FindingStale:
			text, tone = i18n.T("account.banner.stale", contact(h)), kit.ToneMuted
		case client.FindingNeverReached:
			// a new account: the banner about the deploy says enough
			if r.dirty {
				continue
			}
			text = i18n.T("account.banner.never")
		}
		title := stats.FindingName(f.Code)
		if f.Code == client.FindingFailing || f.Code == client.FindingStale {
			title = insight.ContactName(f.Code)
		}
		add(tone, title, text)
	}
	switch {
	case !r.account.IsActive:
		add(kit.ToneMuted, i18n.T("account.inactive"), i18n.T("account.banner.inactive"))
	case r.dirty:
		add(kit.ToneWarn, i18n.T("account.state.dirty"), i18n.T("account.banner.dirty"))
	}
	return out
}

func expiry(a client.Access) string {
	return cmp.Or(form.FormatTime(a.ExpiresAt), i18n.T("crud.never"))
}

// keyTable lists the keys that reach the account of d, with the rule that
// gives each.
func keyTable(d *details) *table.Table[client.Access] {
	behind := func(a client.Access) []client.Rule {
		if d.named == nil {
			return nil
		}
		return tags.Behind(a, d.named.rules)
	}
	// why the first rule is about the key, and why about the account
	via := func(a client.Access) (string, string) {
		rules := behind(a)
		if len(rules) == 0 {
			return "", ""
		}
		key, account := tags.Because(rules[0])
		if len(rules) > 1 {
			key += " (+" + strconv.Itoa(len(rules)-1) + ")"
		}
		return key, account
	}
	open := func(w *gg.Window, a client.Access) {
		kit.GoTo(w, kit.Place{Page: "publickeys", Key: strconv.Itoa(int(a.PublicKey.Id))})
	}
	return table.New(KeysID, func(a client.Access) string { return strconv.Itoa(int(a.PublicKey.Id)) },
		table.Column[client.Access]{ID: "key", Title: i18n.T("account.col_key"), Fill: true, Width: 200,
			Text: func(a client.Access) string { return cmp.Or(a.PublicKey.Comment, a.PublicKey.Algorithm) },
			Sub: func(a client.Access) string {
				return cmp.Or(a.PublicKey.Description, i18n.T("account.no_description"))
			}},
		table.Column[client.Access]{ID: "algorithm", Title: i18n.T("analytics.col_algorithm"), Width: 160, Rank: 2,
			Text: func(a client.Access) string { return a.PublicKey.Algorithm }},
		table.Column[client.Access]{ID: "via", Title: i18n.T("account.col_why"), Width: 250, Rank: 1,
			Text: func(a client.Access) string { key, _ := via(a); return key },
			Sub:  func(a client.Access) string { _, account := via(a); return account }},
		table.Column[client.Access]{ID: "expires", Title: i18n.T("analytics.col_expires"), Width: 140, Rank: 3, Text: expiry,
			Compare: func(a, b client.Access) int { return a.ExpiresAt.Compare(b.ExpiresAt) }},
	).MaxHeight(1 << 20).Empty(i18n.T("account.card.no_keys")).OnActivate(open).Menu(func(as []client.Access) []stage.Item {
		if len(as) != 1 {
			return nil
		}
		a := as[0]
		var items []stage.Item
		if rules := behind(a); len(rules) > 0 {
			items = append(items, stage.Item{ID: KeysID + "_why", Label: i18n.T("why.title"), Icon: stage.IconHelp, Do: func(w *gg.Window) { tags.Why(w, a.PublicKey, d.account, rules) }})
		}
		return append(items, stage.Item{ID: KeysID + "_open", Label: i18n.T("why.open_key"), Icon: stage.IconKey, Do: func(w *gg.Window) { open(w, a) }})
	})
}

// keysSearch looks through the keys of the keys tab.
func (p *Page) keysSearch(s *stage.Stage, d *details, width float32) gg.View {
	find := func(_ *gg.Window, v string) { d.find = v; d.keys.Search(v) }
	return stage.Row(width, 0, s.Input(stage.Input{ID: KeysID + "_search", Value: d.find,
		Placeholder: i18n.T("crud.search_placeholder"), Label: i18n.T("crud.search_placeholder"), Icon: stage.IconSearch, Width: width, Clear: true,
		Change: find, Escape: func(w *gg.Window) { find(w, "") }}))
}

// rows frames rows in a card, a line between them.
func rows(s *stage.Stage, width float32, views []gg.View) gg.View {
	return gg.Column(s.Sheet(width, "", nil, views...))
}

func note(s *stage.Stage, width float32, text string) gg.View {
	return rows(s, width, []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadAll(16), Content: []gg.View{
		s.Paragraph(text, s.Muted, stage.SizeText, false, width-32)}}))})
}

// rulesTab lists the rules that name the account, the expired ones marked.
func (p *Page) rulesTab(s *stage.Stage, r record, width float32) gg.View {
	var list []gg.View
	for _, rule := range r.data.rules {
		if !rule.MatchesAccount(r.account.Id, r.account.Tags) {
			continue
		}
		id := strconv.Itoa(int(rule.Id))
		expires := i18n.T("account.expires", cmp.Or(form.FormatTime(rule.ExpiresAt), i18n.T("crud.never")))
		text := tags.Sentence(rule, ruleKeys(rule, r.data.keys), i18n.T("account.rule_this"))
		views := []gg.View{short(s, "accounts_rule_text_"+id, text, s.Colors.Text, stage.SizeText, false, width-280), stage.Gap()}
		if !rule.ExpiresAt.IsZero() && client.Expired(rule.ExpiresAt, time.Now()) {
			views = append(views, s.Badge(i18n.T("rules.expired"), stage.ToneMuted))
		}
		views = append(views, s.Text(expires, s.Muted, stage.SizeSmall, false))
		list = append(list, s.ListRow("accounts_rule_"+id, text, width, 44, func(w *gg.Window) {
			kit.GoTo(w, kit.Place{Page: "rules", Key: id})
		}, views...))
	}
	if len(list) == 0 {
		return note(s, width, i18n.T("account.rules_none"))
	}
	return rows(s, width, list)
}

// historyTab lists what the audit log says about the account.
func (p *Page) historyTab(s *stage.Stage, d *details, r record, width float32) gg.View {
	switch {
	case !d.logged:
		return stage.Column(width, 0)
	case d.logsErr != nil:
		return s.Banner(width, stage.ToneBad, stage.IconWarn, i18n.T("crud.not_loaded", i18n.T("account.tab.history")), d.logsErr.Error())
	}
	narrow := width < 600
	var list []gg.View
	for i, l := range d.logs {
		id := "accounts_history_" + strconv.Itoa(i)
		result := stage.Row(0, 0)
		for _, detail := range l.Details {
			if detail.Key != "result" {
				continue
			}
			if detail.Value == "success" {
				result = s.Badge(i18n.T("account.result_ok"), stage.ToneGood)
			} else {
				result = s.Badge(i18n.T("account.result_failed"), stage.ToneBad)
			}
		}
		when := form.FormatTime(l.Timestamp.Local())
		action := i18n.TAuditAction(l.Action)
		row := []gg.View{
			stage.Row(130, 0, s.Text(when, s.Muted, stage.SizeSmall, false)),
			short(s, id, action, s.Colors.Text, stage.SizeText, true, width-430),
			stage.Gap(),
			s.Text(l.Metadata.Hostuser, s.Muted, stage.SizeSmall, false),
			result,
		}
		if narrow {
			row = []gg.View{stage.Column(width-160, 2, short(s, id, action, s.Colors.Text, stage.SizeText, true, width-160),
				s.Text(strings.TrimSpace(when+"  "+l.Metadata.Hostuser), s.Muted, stage.SizeSmall, false)), stage.Gap(), result}
		}
		list = append(list, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, MinHeight: 44, Sizing: gg.FixedFit, Padding: gg.PadVH(8, 16), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: row})))
	}
	var view gg.View
	if len(list) == 0 {
		view = note(s, width, i18n.T("account.history_none"))
	} else {
		view = rows(s, width, list)
	}
	if d.whole {
		return view
	}
	return stage.Column(width, 8, view, s.Paragraph(i18n.T("account.history_partial", auditdisplay.Window), s.Muted, stage.SizeSmall, false, width))
}

// hostTab shows what is known about the host.
func (p *Page) hostTab(s *stage.Stage, d *details, r record, width float32) gg.View {
	h := r.health
	facts := [][2]string{
		{i18n.T("account.col_host"), r.account.Host},
		{i18n.T("account.col_port"), strconv.Itoa(r.account.Port)},
		{i18n.T("account.col_connector"), r.account.Connector},
		{i18n.T("account.col_server"), server(h)},
		{i18n.T("account.system_key"), stats.OrUnknown(h.SystemKeyType)},
		{i18n.T("account.col_contact"), contact(h)},
	}
	if h.Failures > 0 {
		facts = append(facts, [2]string{i18n.T("account.last_failure"), cmp.Or(form.FormatTime(h.LastFailure), i18n.T("crud.never"))})
	}
	for _, info := range d.info {
		facts = append(facts, [2]string{info.Label.String(), info.Value.String()})
	}
	inner := min(width, 640)
	view := []gg.View{rows(s, inner, []gg.View{s.Facts(inner, facts...)})}
	if d.infoErr != nil {
		view = append(view, s.Paragraph(i18n.T("account.form.host_info_error", d.infoErr), s.Bad, stage.SizeSmall, false, inner))
	}
	return stage.Column(width, 8, view...)
}
