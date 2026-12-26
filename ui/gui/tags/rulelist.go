// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// Measures of the rule list: the height of a row with its line, and the
// widths of what is beside the two sides of a rule.
const (
	ruleHeight  = 60
	ruleEdge    = 8
	ruleArrow   = 36
	ruleExpiry  = 112
	ruleMenu    = 32
	ruleRows    = "rules_rows"
	ruleList    = "rules_list"
	doubleClick = 500 * time.Millisecond
)

// ruleRowID is the ID of the row of the rule id.
func ruleRowID(id client.RuleId) string { return RulesID + "_row_" + strconv.Itoa(int(id)) }

// ruleMoreID is the ID of the menu button of the rule id.
func ruleMoreID(id client.RuleId) string { return RulesID + "_more_" + strconv.Itoa(int(id)) }

// View is the page. The first view loads.
func (p *Rules) View(w *gg.Window) gg.View {
	if !p.loaded && !p.loading {
		p.Refresh(w)
	}
	s, room := stage.New(w), kit.Room(w)
	if p.blank() {
		return s.Empty(room, rulePicture(s), i18n.T("rules.blank_title"), i18n.T("rules.blank_text"),
			kit.PrimaryButton(RulesID+"_create_first", i18n.T("rules.add_rule"), p.create, kit.Icon(stage.IconPlus)))
	}
	rules := p.shown()
	content := []gg.View{p.toolbar(s, room, len(rules))}
	if p.err != nil {
		content = append(content, s.Banner(room, stage.ToneBad, stage.IconWarn, i18n.T("crud.not_loaded", i18n.T("rules.entity_plural")), p.err.Error(),
			s.Button(stage.Button{ID: RulesID + "_retry", Label: i18n.T("gui.flow.retry"), Icon: stage.IconReload, Busy: p.loading, Do: p.Refresh})))
	}
	switch {
	case len(rules) > 0:
		content = append(content, p.list(room, rules))
	case p.loaded && len(p.records) > 0:
		c := s.Card(room, s.Empty(room-2, gg.Row(stage.Bare(gg.ContainerCfg{Content: []gg.View{s.Icon(stage.IconSearch, 28, s.Muted)}})), i18n.T("gui.no_matches"), i18n.T("crud.no_matches_hint"),
			s.Button(stage.Button{ID: crud.ClearID(RulesID), Label: i18n.T("crud.clear_filters"), Do: p.clearFilters})))
		content = append(content, gg.Column(c))
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFill, Spacing: gg.SpacingPx(16), Content: content}))
}

// pickers are the filters that are of use.
func (p *Rules) pickers() []stage.Picker {
	var out []stage.Picker
	now := time.Now()
	expired := len(p.expired) > 0
	for _, r := range p.records {
		expired = expired || client.Expired(r.rule.ExpiresAt, now)
	}
	if expired {
		out = append(out, stage.Picker{ID: crud.ShowID(RulesID), Label: i18n.T("crud.show"), Icon: stage.IconEye, Values: p.expired, Many: true,
			Options: []stage.Option{{Value: expiredValue, Label: i18n.T("rules.expired")}},
			Pick:    func(_ *gg.Window, vs []string) { p.expired = vs }})
	}
	tag := stage.Picker{ID: RulesID + "_tag", Label: i18n.T("tags.entity_singular"), Icon: stage.IconTag, Values: p.tag, Many: true, SearchText: i18n.T("crud.search_placeholder"), NoMatches: i18n.T("gui.no_matches"),
		Pick: func(_ *gg.Window, vs []string) { p.tag = vs }}
	for _, t := range p.tags {
		hue, _ := kit.Hue(p.meta.Color(t.Name))
		tag.Options = append(tag.Options, stage.Option{Value: t.Name, Label: t.Name, Color: hue})
	}
	if len(tag.Options) > 0 {
		out = append(out, tag)
	}
	return out
}

// toolbar has the search, the filters that are of use and what can be done
// with the selection, all in one line so that nothing moves.
func (p *Rules) toolbar(s *stage.Stage, room float32, shown int) gg.View {
	set := func(_ *gg.Window, v string) { p.search = v }
	views := []gg.View{s.Input(stage.Input{ID: crud.SearchID(RulesID), Value: p.search, Placeholder: i18n.T("crud.search_placeholder"), Label: i18n.T("crud.search_placeholder"),
		Icon: stage.IconSearch, Width: min(240, room), Clear: true, Change: set, Escape: func(w *gg.Window) { set(w, "") }})}
	switch n := len(p.chosen()); {
	case n > 0:
		views = append(views, stage.Row(0, 8,
			s.Text(i18n.T("crud.selected_count", n), s.Colors.Text, stage.SizeText, true),
			s.Button(stage.Button{ID: RulesID + "_unselect", Label: i18n.T("crud.unselect"), Kind: stage.Symbol, Icon: stage.IconCross, Do: func(*gg.Window) { clear(p.selected) }}),
			s.Button(stage.Button{ID: RulesID + "_delete_selected", Label: i18n.T("crud.delete"), Icon: stage.IconTrash, Danger: true, Do: func(w *gg.Window) { p.askDelete(w, p.chosen()) }})))
	case p.narrowed() && shown > 0:
		name := i18n.T("rules.entity_plural")
		if len(p.records) == 1 {
			name = i18n.T("rules.entity_singular")
		}
		views = append(views, stage.Row(0, 8, s.Text(i18n.T("crud.count_of", shown, len(p.records), name), s.Muted, stage.SizeText, false),
			s.Button(stage.Button{ID: crud.ClearID(RulesID), Label: i18n.T("crud.clear_filters"), Kind: stage.Quiet, Do: p.clearFilters})))
	}
	views = append(views, stage.Gap())
	if len(p.pickers()) > 0 {
		views = append(views, s.FilterButton(crud.FilterID(RulesID), i18n.T("gui.filter"), p.pickers))
	}
	bar := gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Height: 32, Sizing: gg.FixedFixed, Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: views}))
	if chips := s.FilterChips(room, p.pickers); chips != nil {
		return stage.Column(room, 10, bar, chips)
	}
	return bar
}

// cellOf is a part of a line width wide, as high as v.
func cellOf(width float32, align gg.HorizontalAlign, v gg.View) gg.View {
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: align, VAlign: gg.VAlignMiddle, Content: []gg.View{v}}))
}

// sideWidth is the room for one side of a rule in a list room wide with its
// border.
func sideWidth(room float32) float32 {
	return (room - 1 - 2*ruleEdge - ruleArrow - ruleExpiry - ruleMenu) / 2
}

// list is the titles over the rules.
func (p *Rules) list(room float32, rules []ruleRecord) gg.View {
	// deferred: only there does the list know its ID below the page's
	return gg.ViewFunc(func(w *gg.Window) gg.View { return p.drawList(stage.New(w), room, rules) })
}

func (p *Rules) drawList(s *stage.Stage, room float32, rules []ruleRecord) gg.View {
	path := s.W.EffID(ruleList)
	side := sideWidth(room)
	title := func(col, text string, width float32) gg.View {
		fg := s.Muted
		content := []gg.View{s.Text(text, fg, stage.SizeSmall, p.sortBy == col)}
		if p.sortBy == col {
			icon := stage.IconUp
			if p.desc {
				icon = stage.IconDown
			}
			content = append(content, s.Icon(icon, 14, fg))
		}
		return cellOf(width, gg.HAlignLeft, gg.ViewFunc(func(w *gg.Window) gg.View {
			cell := stage.Bare(gg.ContainerCfg{ID: table.SortID(col), Focusable: true, ClickOnSpace: true, ClickOnEnter: true, A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: text},
				Height: 28, Sizing: gg.FitFixed, Radius: gg.RadiusPx(5), Spacing: gg.SpacingPx(4), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Soft},
				OnClick: func(ctx gg.EventCtx) { p.sort(col); ctx.Consume() }, Content: content})
			if stage.Focused(w, w.EffID(cell.ID)) {
				cell.Shadow = &gg.BoxShadow{Color: s.Accent, Spread: 1.5}
			}
			return gg.Row(cell)
		}))
	}
	head := gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Height: 32, Sizing: gg.FixedFixed, Padding: gg.PadVH(0, ruleEdge), Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Content: []gg.View{
		title("keys", i18n.T("rules.col_keys"), side+ruleArrow),
		title("accounts", i18n.T("rules.col_accounts"), side),
		title("expires", i18n.T("rules.col_expires_at"), ruleExpiry),
		cellOf(ruleMenu, gg.HAlignCenter, stage.Row(0, 0)),
	}}))
	tr := gg.ColorTransparent
	rows := gg.VirtualList(gg.VirtualListCfg{ID: ruleRows, ItemCount: len(rules), Sizing: gg.FillFill, FocusDisabled: true, Padding: gg.NoPadding, SizeBorder: gg.NoBorder, Radius: gg.NoRadius,
		Colors:     gg.ColorSet{Base: tr, Border: tr, BorderFocus: tr, Hover: tr, Focus: tr, Click: tr},
		ItemKey:    func(i int) string { return strconv.Itoa(int(rules[i].rule.Id)) },
		ItemHeight: func(int, float32) float32 { return ruleHeight },
		ItemView:   func(i int, _ float32) gg.View { return p.row(s, room, path, rules[i]) },
	})
	return gg.Column(stage.Bare(gg.ContainerCfg{ID: ruleList, Focusable: true, A11YRole: gg.AccessRoleList, Width: room, Sizing: gg.FixedFill, Spacing: gg.NoSpacing,
		Content:   []gg.View{head, s.Line(), rows},
		OnKeyDown: func(ctx gg.EventCtx) { p.key(path, ctx) },
		OnClick:   func(ctx gg.EventCtx) { stage.ClosePopups(ctx.Window) }}))
}

// items are what can be done with the rule r.
func (p *Rules) items(r ruleRecord) []stage.Item {
	rs := []ruleRecord{r}
	if p.selected[r.rule.Id] {
		rs = p.chosen()
	}
	var items []stage.Item
	if len(rs) == 1 {
		items = append(items, stage.Item{ID: RulesID + "_edit", Label: i18n.T("rules.edit_expiry"), Icon: stage.IconEdit, Do: func(w *gg.Window) { p.edit(w, r) }})
	}
	return append(items, stage.Item{ID: RulesID + "_delete", Label: i18n.T("crud.delete"), Icon: stage.IconTrash, Danger: true, Line: len(items) > 0, Do: func(w *gg.Window) { p.askDelete(w, rs) }})
}

// row is a rule: its keys, an arrow, its accounts and when it ends.
func (p *Rules) row(s *stage.Stage, room float32, path string, r ruleRecord) gg.View {
	id, side := r.rule.Id, sideWidth(room)
	on, under := p.selected[id], stage.Focused(s.W, path) && p.active == id
	if stage.MenuOpen(s.W, path) {
		under = p.menuAt == id
	}

	// all the rule names, of which some may have expired
	named := r.keys + r.expiredKeys
	keys := i18n.T("rules.keys_many", named)
	if named == 1 {
		keys = i18n.T("rules.keys_one", named)
	}
	if r.expiredKeys > 0 {
		keys += ", " + i18n.T("rules.keys_expired", r.expiredKeys)
	}
	accounts := i18n.T("rules.accounts_many", r.accounts)
	if r.accounts == 1 {
		accounts = i18n.T("rules.accounts_one", r.accounts)
	}
	keyIcon, accountIcon := "", ""
	if r.rule.PublicKeyId != 0 {
		keyIcon = stage.IconKey
	}
	if r.rule.AccountId != 0 {
		accountIcon = stage.IconAccount
	}
	rowID := ruleRowID(id)
	cells := []gg.View{
		cellOf(side, gg.HAlignLeft, p.side(s, rowID+"_keys", r.rule.PublicKeyTag, keyIcon, r.keyName, keys, r.keys == 0, side-8)),
		cellOf(ruleArrow, gg.HAlignLeft, s.Icon(stage.IconArrow, 16, s.Muted)),
		cellOf(side, gg.HAlignLeft, p.side(s, rowID+"_accounts", r.rule.AccountTag, accountIcon, r.accountName, accounts, r.accounts == 0, side-8)),
		cellOf(ruleExpiry, gg.HAlignLeft, ExpiryView(s, r.rule.ExpiresAt)),
		// like the menu of a row of a table; the keyboard uses the list's keys
		cellOf(ruleMenu, gg.HAlignCenter, s.MoreTool(ruleMoreID(id), func(w *gg.Window, at stage.Spot) {
			p.menuAt = id
			stage.OpenMenu(w, path, at, p.items(r))
		})),
	}
	stripe := gg.ColorTransparent
	switch {
	case on:
		stripe = s.Mark
	case under:
		stripe = s.Control
	}
	views := []gg.View{
		gg.Row(stage.Bare(gg.ContainerCfg{Width: 3, Sizing: gg.FixedFill, Color: stripe, Radius: gg.NoRadius})),
		gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NewPadding(0, ruleEdge, 0, ruleEdge-3), Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Content: cells})),
	}
	c := stage.Bare(gg.ContainerCfg{ID: rowID, Height: ruleHeight - 1, Sizing: gg.FillFixed, Radius: gg.NoRadius, Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
		A11YRole: gg.AccessRoleListItem, A11YCfg: gg.A11YCfg{A11YLabel: r.keyName + " → " + r.accountName},
		OnMouseDown: func(ctx gg.EventCtx) {
			if ctx.Event.MouseButton != gg.MouseRight {
				return
			}
			p.menuAt = id
			stage.OpenMenu(ctx.Window, path, stage.SpotAt(ctx), p.items(r))
			ctx.Consume()
		},
		OnClick: func(ctx gg.EventCtx) {
			if ctx.Event.MouseButton != gg.MouseRight {
				p.click(ctx.Window, path, r, ctx.Event.Modifiers)
			}
			ctx.Consume()
		}})
	if under {
		c.Color = s.Hover
	}
	if on {
		c.Color, c.Hover, c.A11YState = s.Selected, gg.HoverStyle{}, gg.AccessStateSelected
	}
	c.Content = views
	return gg.Column(stage.Bare(gg.ContainerCfg{Height: ruleHeight, Sizing: gg.FillFixed, Radius: gg.NoRadius, Spacing: gg.NoSpacing, Content: []gg.View{gg.Row(c), s.Line()}}))
}

// side is one side of a rule: the tag, the record or "all", and below it how
// many that are now; none is a warning.
func (p *Rules) side(s *stage.Stage, id, tag, icon, name, count string, none bool, width float32) gg.View {
	var first gg.View
	full, cut := name, false
	switch {
	case tag != "":
		hue, _ := kit.Hue(p.meta.Color(tag))
		first = s.Tag(stage.Tag{Text: tag, Color: hue})
		full, cut = tag, s.TextWidth(tag, stage.SizeSmall, false) > 150
	case icon != "":
		short := s.Short(name, stage.SizeText, true, width-24)
		cut = short != name
		first = stage.Row(0, 8, s.Icon(icon, 16, s.Muted), s.Text(short, s.Colors.Text, stage.SizeText, true))
	default:
		short := s.Short(name, stage.SizeText, true, width)
		cut = short != name
		first = s.Text(short, s.Colors.Text, stage.SizeText, true)
	}
	fg := s.Muted
	if none {
		fg = s.Warn
	}
	view := stage.Column(0, 2,
		gg.Row(stage.Bare(gg.ContainerCfg{Height: 22, Sizing: gg.FitFixed, VAlign: gg.VAlignMiddle, Content: []gg.View{first}})),
		s.Text(s.Short(count, stage.SizeSmall, false, width), fg, stage.SizeSmall, false))
	if cut {
		return s.Hint(id, full, view)
	}
	return view
}

// click selects the rule; a second click on it opens it.
func (p *Rules) click(w *gg.Window, path string, r ruleRecord, mods gg.Modifier) {
	stage.ClosePopups(w)
	w.SetFocus(path)
	id, now := r.rule.Id, time.Now()
	twice := p.active == id && now.Sub(p.clicked) < doubleClick
	p.clicked = now
	toggle, extend := mods&(gg.ModCtrl|gg.ModSuper) != 0, mods&gg.ModShift != 0
	if twice && !toggle && !extend {
		p.clicked = time.Time{}
		p.edit(w, r)
		return
	}
	p.pick(id, toggle, extend)
}

// key moves through the rules, selects them and acts on them.
func (p *Rules) key(path string, ctx gg.EventCtx) {
	w, e := ctx.Window, ctx.Event
	if stage.MenuKeys(path, ctx) {
		return
	}
	rules := p.shown()
	i := -1
	for j, r := range rules {
		if r.rule.Id == p.active {
			i = j
		}
	}
	if len(rules) == 0 {
		return
	}
	move := func(to int) {
		to = max(0, min(to, len(rules)-1))
		p.pick(rules[to].rule.Id, false, e.Modifiers&gg.ModShift != 0)
		// the range of Shift keeps its start
		p.active = rules[to].rule.Id
		w.ScrollIndexIntoView(path+":"+ruleRows, to)
	}
	switch k := e.KeyCode; {
	case k == gg.KeyDown:
		move(i + 1)
	case k == gg.KeyUp:
		move(i - 1)
	case k == gg.KeyHome:
		move(0)
	case k == gg.KeyEnd:
		move(len(rules) - 1)
	case k == gg.KeyA && e.Modifiers&(gg.ModCtrl|gg.ModSuper) != 0:
		for _, r := range rules {
			p.selected[r.rule.Id] = true
		}
	case k == gg.KeyEscape && len(p.selected) > 0:
		clear(p.selected)
	case (k == gg.KeyDelete || k == gg.KeyBackspace) && len(p.selected) > 0:
		p.askDelete(w, p.chosen())
	case k == gg.KeySpace && i >= 0:
		p.pick(p.active, true, false)
	case k == gg.KeyEnter && i >= 0:
		p.edit(w, rules[i])
	default:
		return
	}
	ctx.Consume()
}
