// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the card and the details page of one account, with its keys
// and the actions on it.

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
	// DetailTagsID and CardTagsID are the tags, see [stage.TagEdit].
	DetailTagsID = "accounts_detail_tags"
	CardTagsID   = CardID + "_tags"
	// NotesID is the stack of what is to be done about an account.
	NotesID = "accounts_notes"
	// BannerID with the index of a banner is its button.
	BannerID = "accounts_banner_"
)

// The tabs of the details page.
const (
	tabKeys    = "keys"
	tabRules   = "rules"
	tabHistory = "history"
	tabHost    = "host"
)

// cardSources is how many sources of keys the card names.
const (
	cardSources = 6
	// logWindows is how many windows of the log a page reads at most
	logWindows = 4
	// cardIcons is the width from which its buttons have icons
	cardIcons = 290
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
	// older is how many times more of the history was asked for
	older int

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
	// read is how many entries of the log were looked through
	read int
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
		read    int
		logsErr error
	}
	id, load := d.id, d.load
	kit.Load(w, func(ctx context.Context) (out read, _ error) {
		out.access, out.accErr = p.cl.ListAccountAccess(ctx, id)
		out.info, out.infoErr = p.cl.AccountHostInfo(ctx, id)
		out.logs, out.whole, out.logsErr = auditdisplay.Newest(ctx, p.cl, 0)
		var below client.AuditLogId
		if n := len(out.logs); n > 0 {
			below = out.logs[n-1].Id
		}
		out.read, out.logs = len(out.logs), concerning(out.logs, id)
		// further back only for the last deploy, and not without end
		for i := 1; i < logWindows && out.logsErr == nil && !out.whole && lastDeploy(out.logs).IsZero(); i++ {
			var older []client.AuditLog
			if older, out.whole, out.logsErr = auditdisplay.Older(ctx, p.cl, below); len(older) > 0 {
				below = older[len(older)-1].Id
				out.read, out.logs = out.read+len(older), append(out.logs, concerning(older, id)...)
			}
		}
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
		d.logs, d.whole, d.logsErr, d.logged = out.logs, out.whole, out.logsErr, true
		d.read = out.read
	})
}

// lastDeploy is when the last deploy among logs, the newest first, succeeded.
func lastDeploy(logs []client.AuditLog) time.Time {
	for _, l := range logs {
		if l.Action == "account.deploy" && insight.Result(l) == "success" {
			return l.Timestamp
		}
	}
	return time.Time{}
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
		return i18n.T("gui.account.card.key_one")
	}
	return i18n.T("gui.account.card.key_count", n)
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
	facts := []stage.Fact{{Label: i18n.T("gui.account.col_contact"), Said: since(CardID+"_contact", r.health.LastContact)}}
	if insight.Has(r.health, client.FindingFailing) {
		failed := since(CardID+"_failure", r.health.LastFailure)
		failed.Text = i18n.T("gui.account.last_try_failed", failed.Part)
		facts = append(facts, stage.Fact{Label: i18n.T("gui.account.last_try"), Said: failed})
	}
	facts = append(facts, stage.Fact{Label: i18n.T("account.col_port"), Said: stage.Said{Text: strconv.Itoa(r.account.Port)}}, stage.Fact{Label: i18n.T("account.col_server"), Said: stage.Said{Text: server(r.health)}})
	up, check := stage.IconUpload, stage.IconVerify
	if inner < cardIcons {
		up, check = "", ""
	}
	about := []gg.View{
		head,
		s.Badge(stateLabel(state), stateTone(state)),
		stage.Row(inner, 8,
			s.Button(stage.Button{ID: CardDeployID, Label: i18n.T("account.btn_deploy"), Icon: up, Kind: stage.Primary, Do: func(w *gg.Window) { p.runOn(deploy.Deploy)(w, one) }}),
			s.Button(stage.Button{ID: CardVerifyID, Label: i18n.T("account.btn_verify"), Icon: check, Do: func(w *gg.Window) { p.runOn(deploy.Verify)(w, one) }}),
			s.MoreButton(CardMoreID, i18n.T("gui.crud.more"), p.menu(r, CardID+"_menu_"), nil),
		),
	}
	about = append(about, p.editTags(r, CardTagsID, nil).View(s, inner))

	line := func(views ...gg.View) gg.View { return stage.ListLine(room, 44, views...) }
	parts := []gg.View{stage.Inset(room, stage.Rest, about...), s.FactsSaid(room, facts...),
		s.SheetHead(room, i18n.T("account.btn_access"), s.Text(strconv.Itoa(len(r.access)), s.Colors.Text, stage.SizeText, true))}
	if len(r.access) == 0 {
		parts = append(parts, line(s.Paragraph(i18n.T("gui.account.card.no_keys"), s.Muted, stage.SizeText, false, inner)))
	}
	all := sources(r)
	for i, src := range all[:min(len(all), cardSources)] {
		count := keyCount(src.keys)
		parts = append(parts, line(short(s, CardID+"_source_"+strconv.Itoa(i), src.name, s.Colors.Text, stage.SizeText, false, inner-s.TextWidth(count, stage.SizeText, false)-24),
			stage.Gap(), s.Text(count, s.Muted, stage.SizeText, false)))
	}
	if more := len(all) - cardSources; more > 0 {
		parts = append(parts, line(s.Text(i18n.T("gui.account.card.more_sources", more), s.Muted, stage.SizeText, false)))
	}
	parts = append(parts, line(s.Button(stage.Button{ID: CardDetailsID, Label: i18n.T("gui.account.card.details"), Kind: stage.Link, FlushLeft: true, Do: func(w *gg.Window) { p.showDetails(w, r.account.Id) }})))

	// as high as the table beside it, so that both end on one line
	card := s.Card(width, gg.Column(stage.Bare(gg.ContainerCfg{ID: CardID + "_" + accountKey(r.account.Id), Width: room, Sizing: gg.FixedFill, Clip: true,
		Scrollable: true, ScrollMode: gg.ScrollVerticalOnly, ScrollbarCfgY: s.Scrollbar(), Spacing: gg.NoSpacing, Content: s.Divided(parts...)})))
	card.Sizing = gg.FixedFill
	return gg.Column(card)
}

// detailsHeader is the head of the details page: the way back, the account
// and what to do with it.
func (p *Page) detailsHeader(w *gg.Window, r record) gg.View {
	s, room := stage.New(w), kit.Room(w)
	one := []record{r}
	buttons := stage.Row(0, 8,
		s.Button(stage.Button{ID: DetailDeployID, Label: i18n.T("account.btn_deploy"), Icon: stage.IconUpload, Kind: stage.Primary, Do: func(w *gg.Window) { p.runOn(deploy.Deploy)(w, one) }, OnEscape: p.back}),
		s.Button(stage.Button{ID: DetailVerifyID, Label: i18n.T("account.btn_verify"), Icon: stage.IconVerify, Do: func(w *gg.Window) { p.runOn(deploy.Verify)(w, one) }, OnEscape: p.back}),
		s.MoreButton(DetailMoreID, i18n.T("gui.crud.more"), p.menu(r, detailMenu), p.back),
	)
	state := r.state()
	badge := s.TextWidth(stateLabel(state), stage.SizeSmall, true) + 32
	// the buttons go below where the name would be cut beside them
	width := room - s.ButtonWidth(i18n.T("account.btn_deploy")) - s.ButtonWidth(i18n.T("account.btn_verify")) - 2*26 - 36 - 2*8 - 2*16
	stacked := width < min(s.TextWidth(r.account.Address(), stage.SizeTitle, true), 420)+badge
	if stacked {
		width = room
	}
	title := []gg.View{stage.Row(0, 12, short(s, "accounts_detail_name", r.account.Address(), s.Colors.Text, stage.SizeTitle, true, width-badge), s.Badge(stateLabel(state), stateTone(state)))}
	if r.account.Description != "" {
		title = append(title, short(s, "accounts_detail_description", r.account.Description, s.Muted, stage.SizeSmall, false, width))
	}
	title = append(title, gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(8, 0, 0, 0), Content: []gg.View{p.editTags(r, DetailTagsID, p.back).View(s, width)}})))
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
	var content []gg.View
	if notes := p.notes(s, r); len(notes) > 0 {
		content = append(content, s.Stack(NotesID, room, p.notesOpen, func(*gg.Window) { p.notesOpen = !p.notesOpen }, notes...))
	}
	content = append(content, p.overview(s, d, r, room))
	count := func(n int) string { return strconv.Itoa(n) }
	history := ""
	if d.logged && d.logsErr == nil && d.whole {
		history = count(len(d.logs))
	}
	tabs := []stage.Option{
		{Value: tabKeys, Label: i18n.T("account.btn_access"), Icon: stage.IconKey, Note: count(len(d.keys.Items()))},
		{Value: tabRules, Label: i18n.T("rules.entity_plural"), Icon: stage.IconRule, Note: count(len(r.rules()))},
		{Value: tabHistory, Label: i18n.T("gui.account.tab.history"), Icon: stage.IconLog, Note: history},
		{Value: tabHost, Label: i18n.T("account.col_host"), Icon: stage.IconGlobe},
	}
	bar := s.Segment(TabsID, tabs, d.tab, room, func(_ *gg.Window, v string) { d.tab = v })
	// what belongs to the tab is at the end of the line, or below where it is
	// too short
	left := room - min(s.SegmentWidth(tabs), room) - 16
	if end := p.tabTool(s, d, r, min(280, max(left, 180))); left >= 180 {
		content = append(content, stage.Row(room, 0, bar, stage.Gap(), end))
	} else {
		content = append(content, stage.Column(room, 8, bar, end))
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

// notes tell what is to be done about the account, with the button that does
// it, nothing if all is well.
func (p *Page) notes(s *stage.Stage, r record) []stage.Note {
	var out []stage.Note
	one := []record{r}
	tell := func(tone kit.Tone, icon, title string, said stage.Said, do string, fn func(*gg.Window)) {
		out = append(out, stage.Note{Tone: tone, Icon: icon, Title: title, Said: said, Buttons: []gg.View{s.Button(stage.Button{ID: BannerID + strconv.Itoa(len(out)), Label: i18n.T(do), Do: fn, OnEscape: p.back})}})
	}
	add := func(tone kit.Tone, icon, title, text, do string, fn func(*gg.Window)) {
		tell(tone, icon, title, stage.Said{Text: text}, do, fn)
	}
	// lately is a text that ends its args with how long at is past
	lately := func(id string, at time.Time, args ...any) stage.Said {
		said := since(BannerID+"_time", at)
		said.Text = i18n.T(id, append(args, said.Part)...)
		return said
	}
	verify := func(w *gg.Window) { p.runOn(deploy.Verify)(w, one) }
	h := r.health
	for _, f := range h.Findings {
		switch f.Code {
		case client.FindingFailing:
			tell(kit.ToneMuted, stage.IconInfo, insight.ContactName(f.Code), lately("gui.account.banner.failing", h.LastFailure, h.Failures), "account.btn_verify", verify)
		case client.FindingStale:
			if h.Failures > 0 {
				// that it does not answer says it, and the overview since when
				continue
			}
			tell(kit.ToneMuted, stage.IconInfo, insight.ContactName(f.Code), lately("gui.account.banner.stale", h.LastContact), "account.btn_verify", verify)
		case client.FindingNeverReached:
			// a new account: the banner about the deploy says enough
			if !r.dirty {
				add(kit.ToneWarn, stage.IconWarn, stats.FindingName(f.Code), i18n.T("gui.account.banner.never"), "account.btn_verify", verify)
			}
		default:
			out = append(out, stage.Note{Tone: kit.ToneWarn, Icon: stage.IconWarn, Title: stats.FindingName(f.Code)})
		}
	}
	switch {
	case !r.account.IsActive:
		add(kit.ToneMuted, stage.IconOff, i18n.T("account.inactive"), i18n.T("gui.account.banner.inactive"), "account.btn_activate", func(w *gg.Window) { p.setActive(true)(w, one) })
	case r.dirty:
		add(kit.ToneWarn, stage.IconUpload, i18n.T("gui.account.state.dirty"), i18n.T("gui.account.banner.dirty"), "account.btn_deploy", func(w *gg.Window) { p.runOn(deploy.Deploy)(w, one) })
	}
	return out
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
		table.Column[client.Access]{ID: "key", Title: i18n.T("gui.account.col_key"), Fill: true, Width: 200,
			Text: func(a client.Access) string { return cmp.Or(a.PublicKey.Comment, a.PublicKey.Algorithm) },
			Sub: func(a client.Access) string {
				return cmp.Or(a.PublicKey.Description, i18n.T("gui.account.no_description"))
			}},
		table.Column[client.Access]{ID: "algorithm", Title: i18n.T("analytics.col_algorithm"), Width: 160, Rank: 2,
			Text: func(a client.Access) string { return a.PublicKey.Algorithm }},
		table.Column[client.Access]{ID: "via", Title: i18n.T("gui.account.col_why"), Width: 250, Rank: 1,
			Text: func(a client.Access) string { key, _ := via(a); return key },
			Sub:  func(a client.Access) string { _, account := via(a); return account }},
		table.Column[client.Access]{ID: "expires", Title: i18n.T("gui.expires.title"), Width: 140, Rank: 3,
			Text: func(a client.Access) string { text, _, _ := tags.ExpiryText(a.ExpiresAt); return text },
			Look: func(a client.Access) table.Look {
				_, tone, pill := tags.ExpiryText(a.ExpiresAt)
				return table.Look{Tone: tone, Pill: pill}
			}, Tip: func(a client.Access) string { return tags.Moment(a.ExpiresAt) },
			Compare: func(a, b client.Access) int { return a.ExpiresAt.Compare(b.ExpiresAt) }},
	).MaxHeight(1 << 20).Empty(i18n.T("gui.account.card.no_keys")).OnActivate(open).Menu(func(as []client.Access) []stage.Item {
		if len(as) != 1 {
			return nil
		}
		a := as[0]
		var items []stage.Item
		if rules := behind(a); len(rules) > 0 {
			items = append(items, stage.Item{ID: KeysID + "_why", Label: i18n.T("gui.why.title"), Icon: stage.IconHelp, Do: func(w *gg.Window) { tags.Why(w, a.PublicKey, d.account, rules) }})
		}
		return append(items, stage.Item{ID: KeysID + "_open", Label: i18n.T("gui.why.open_key"), Icon: stage.IconKey, Do: func(w *gg.Window) { open(w, a) }})
	})
}

// keysSearch looks through the keys of the keys tab.
func (p *Page) keysSearch(s *stage.Stage, d *details, width float32) gg.View {
	find := func(_ *gg.Window, v string) { d.find = v; d.keys.Search(v) }
	return stage.Row(width, 0, s.Input(stage.Input{ID: KeysID + "_search", Value: d.find,
		Placeholder: i18n.T("gui.search"), Label: i18n.T("gui.search"), Icon: stage.IconSearch, Width: width, Clear: true,
		Change: find, Escape: func(w *gg.Window) { find(w, "") }}))
}
