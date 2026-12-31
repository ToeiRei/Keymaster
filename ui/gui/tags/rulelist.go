// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the rules page: its toolbar, the rules grouped by a shared
// side and their rows.

package tags

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// Measures of the rule list. A group is one side of its rules at the left, and
// from it a branch to each of the other sides.
const (
	targetHeight = 44
	// groupPad is above and below the rules of a group
	groupPad   = 8
	ruleCheck  = 40
	ruleBranch = 36
	ruleMenu   = 32
	// ruleOpen is for the arrow that opens a rule
	ruleOpen   = 28
	ruleExpiry = 112
	// reachText is the number of what a rule reaches, reachBar the widest bar
	// before it
	reachText = 102
	reachBar  = 64
	ruleRows  = "rules_rows"
	ruleList  = "rules_list"
	// stackedHeight is for rules with the number below the name
	stackedHeight = 52
)

// ruleRowID is the ID of the row of the rule id.
func ruleRowID(id client.RuleId) string { return RulesID + "_row_" + strconv.Itoa(int(id)) }

// ruleCheckID is the ID of the checkbox of the rule id.
func ruleCheckID(id client.RuleId) string { return RulesID + "_check_" + strconv.Itoa(int(id)) }

// ruleMoreID is the ID of the menu button of the rule id.
func ruleMoreID(id client.RuleId) string { return RulesID + "_more_" + strconv.Itoa(int(id)) }

// View is the page. The first view loads.
func (p *Rules) View(w *gg.Window) gg.View {
	if !p.loaded && !p.loading {
		p.Refresh(w)
	}
	s, room := stage.New(w), kit.Room(w)
	var intro []gg.View
	if !kit.HintHidden(w, introHint) {
		intro = append(intro, Intro(s, room, func(w *gg.Window) { kit.HideHint(w, introHint) }))
	}
	if p.blank() {
		empty := s.Empty(room, rulePicture(s), i18n.T("gui.rules.blank_title"), i18n.T("gui.rules.blank_text"),
			kit.PrimaryButton(RulesID+"_create_first", i18n.T("gui.rules.add_rule"), p.create, kit.Icon(stage.IconPlus)))
		return gg.Column(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFill, Spacing: gg.SpacingPx(16), Content: append(intro, empty)}))
	}
	rules := p.shown()
	content := append(intro, p.toolbar(s, room, len(rules)))
	if p.err != nil {
		content = append(content, s.Banner(room, stage.ToneBad, stage.IconWarn, i18n.T("gui.crud.not_loaded", i18n.T("rules.entity_plural")), p.err.Error(),
			s.Button(stage.Button{ID: RulesID + "_retry", Label: i18n.T("gui.flow.retry"), Icon: stage.IconReload, Busy: p.loading, Do: p.Refresh})))
	}
	switch {
	case len(rules) > 0:
		page := p.onPage(rules)
		content = append(append(content, p.list(room, page)), p.pager(s, room, len(rules))...)
	case p.loaded && len(p.records) > 0:
		c := crud.NoMatches(s, RulesID, room, p.search, len(p.tag)+len(p.expired) > 0, p.clearFilters)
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
		out = append(out, stage.Picker{ID: crud.ShowID(RulesID), Label: i18n.T("gui.crud.show"), Icon: stage.IconEye, Values: p.expired, Many: true,
			Options: []stage.Option{{Value: expiredValue, Label: i18n.T("rules.expired")}},
			Pick:    func(_ *gg.Window, vs []string) { p.expired = vs }})
	}
	tag := stage.Picker{ID: RulesID + "_tag", Label: i18n.T("tags.entity_singular"), Icon: stage.IconTag, Values: p.tag, Many: true, SearchText: i18n.T("gui.search"), NoMatches: i18n.T("gui.no_matches"),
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
	by := []stage.Option{{Value: "keys", Label: i18n.T("gui.rules.by_keys")}, {Value: "accounts", Label: i18n.T("gui.rules.by_accounts")}}
	// the search gives way before the choice gets a line of its own, and what
	// comes with a selection has its room from the start
	const filter, least, most = 32, 120, 240
	chosen := s.TextWidth(i18n.T("crud.selected_count", 10), stage.SizeText, true) + 32 + s.ButtonWidth(i18n.T("crud.delete")) + 24 + 2*8
	field := room - s.SegmentWidth(by) - filter - chosen - 4*8
	narrow := field < least
	if narrow {
		field = room - filter - 2*8
	}
	views := []gg.View{s.Input(stage.Input{ID: crud.SearchID(RulesID), Value: p.search, Placeholder: i18n.T("gui.search"), Label: i18n.T("gui.search"),
		Icon: stage.IconSearch, Width: float32(int(min(most, field))), Clear: true, Change: set,
		Enter: func(w *gg.Window) { stage.FocusOn(w, ruleList) }, Escape: func(w *gg.Window) { set(w, "") }})}
	switch n := len(p.chosen()); {
	case n > 0:
		views = append(views, stage.Row(0, 8,
			s.Text(i18n.T("crud.selected_count", n), s.Colors.Text, stage.SizeText, true),
			s.Button(stage.Button{ID: RulesID + "_unselect", Label: i18n.T("gui.crud.unselect"), Kind: stage.Symbol, Icon: stage.IconCross, Do: func(*gg.Window) { clear(p.selected) }}),
			s.Button(stage.Button{ID: RulesID + "_delete_selected", Label: i18n.T("crud.delete"), Icon: stage.IconTrash, Danger: true, Do: func(w *gg.Window) { p.askDelete(w, p.chosen()) }})))
	case p.narrowed() && shown > 0:
		name := i18n.T("rules.entity_plural")
		if len(p.records) == 1 {
			name = i18n.T("rules.entity_singular")
		}
		views = append(views, stage.Row(0, 8, s.Text(i18n.T("gui.crud.count_of", shown, len(p.records), name), s.Muted, stage.SizeText, false),
			s.Button(stage.Button{ID: crud.ClearID(RulesID), Label: i18n.T("gui.crud.clear_filters"), Kind: stage.Quiet, Do: p.clearFilters})))
	}
	views = append(views, stage.Gap())
	value := by[0].Value
	if p.byAccounts {
		value = by[1].Value
	}
	segment := s.Segment(RulesID+"_by", by, value, room, func(_ *gg.Window, v string) { p.byAccounts = v == by[1].Value })
	if !narrow {
		views = append(views, segment)
	}
	if len(p.pickers()) > 0 {
		views = append(views, s.FilterButton(crud.FilterID(RulesID), i18n.T("gui.filter"), p.pickers))
	}
	bar := gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Height: 34, Sizing: gg.FixedFixed, Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: views}))
	if narrow {
		bar = stage.Column(room, 10, bar, segment)
	}
	return s.WithChips(RulesID, room, bar, p.pickers)
}

// cellOf is a part of a line width wide, as high as v.
func cellOf(width float32, align gg.HorizontalAlign, v gg.View) gg.View {
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: align, VAlign: gg.VAlignMiddle, Content: []gg.View{v}}))
}

// ruleGroup are the rules that share a side.
type ruleGroup struct {
	id    string
	rules []ruleRecord
}

// height is that of g with rules as high as row says, as far as part says they
// are there.
func (g ruleGroup) height(row func(ruleRecord) float32, part func(ruleRecord) (tall, line float32)) float32 {
	rows, most := float32(0), float32(0)
	for _, r := range g.rules {
		tall, _ := part(r)
		rows += row(r) * tall
		most = max(most, tall)
	}
	return rows + (2*groupPad+1)*most
}

// share is the side of r its group has in common, as the picks of a new rule
// name it.
func (p *Rules) share(r ruleRecord) string {
	keys, accounts := sidesOf(r.rule)
	if p.byAccounts {
		return accounts
	}
	return keys
}

// groups are rules in the order shown, by the side they share.
func (p *Rules) groups(rules []ruleRecord) []ruleGroup {
	var out []ruleGroup
	for _, r := range rules {
		if id := p.share(r); len(out) == 0 || out[len(out)-1].id != id {
			out = append(out, ruleGroup{id: id})
		}
		g := &out[len(out)-1]
		g.rules = append(g.rules, r)
	}
	return out
}

// ruleSizes are the measures of the list.
type ruleSizes struct {
	// shared is the side a group has in common, name the other one, reach the
	// number with a bar before it; both are 0 where they do not fit
	shared, name, reach, bar float32
	// expiry is 0 where it goes below the name as well
	expiry float32
	// row is the height of a rule
	row float32
	// words is set where a tag has room for what it is a tag of
	words bool
}

// sizes are those for a list room wide. What there is less room for goes step
// by step, so the list looks alike at all widths: first the bar, then the
// number, which goes below the name, and then the expiry, too.
func sizes(room float32) ruleSizes {
	z := ruleSizes{shared: float32(int(max(140, min(room*.34, 340)))), expiry: ruleExpiry, row: targetHeight}
	z.name = room - 1 - z.shared - ruleBranch - ruleCheck - ruleExpiry - ruleMenu - ruleOpen - stage.BarRoom
	if z.name-reachText < 110 {
		z.row = stackedHeight
		if z.name < 96 {
			z.name += z.expiry
			z.expiry = 0
		}
		return z
	}
	z.reach = reachText
	if bar := min(reachBar, float32(int(z.name-reachText-10-160))); bar >= 24 {
		z.bar = bar
		z.reach += bar + 10
	}
	z.name -= z.reach
	z.words = min(z.shared-stage.Pad-32, z.name) >= 210
	return z
}

// target is the width of what is at the end of a branch, in a list room wide.
func (z ruleSizes) target(room float32) float32 {
	return room - 1 - z.shared - ruleBranch - stage.BarRoom
}

// list is the titles over the rules, no higher than they need.
func (p *Rules) list(room float32, rules []ruleRecord) gg.View {
	// deferred: only there does the list know its ID below the page's
	return gg.ViewFunc(func(w *gg.Window) gg.View { return p.drawList(stage.New(w), room, rules) })
}

func (p *Rules) drawList(s *stage.Stage, room float32, rules []ruleRecord) gg.View {
	const headHeight = 40
	path := s.W.EffID(ruleList)
	z := sizes(room)
	all := len(p.chosen()) == len(rules)
	title := func(col, text string, width float32) gg.View {
		sorted := p.sortBy == col
		return cellOf(width, gg.HAlignLeft, table.Title(s, col, text, s.Text(text, s.Muted, stage.SizeSmall, sorted), width-table.TitlePad, s.Muted, sorted, p.desc, func() { p.sort(col) }))
	}
	// the titles make a sentence with what is below them
	first, second := [2]string{"keys", i18n.T("gui.rules.head_keys")}, [2]string{"accounts", i18n.T("gui.rules.head_accounts")}
	if p.byAccounts {
		first, second = [2]string{"accounts", i18n.T("gui.rules.head_accounts_first")}, [2]string{"keys", i18n.T("gui.rules.head_keys_second")}
	}
	titles := []gg.View{
		title(first[0], s.Short(first[1], stage.SizeText, false, z.shared-stage.Pad), z.shared-stage.Pad+ruleBranch+table.TitlePad),
		s.CheckZone(RulesID+"_all", i18n.T("gui.crud.select_all"), all, ruleCheck-table.TitlePad, ruleCheck, func(gg.EventCtx) { p.choose(rules, !all) }),
		title(second[0], s.Short(second[1], stage.SizeText, false, z.name+z.reach-8), z.name+z.reach),
	}
	if z.expiry > 0 {
		titles = append(titles, title("expires", i18n.T("gui.expires.title"), z.expiry))
	}
	head := gg.Row(stage.Bare(gg.ContainerCfg{Width: room - 1, Height: headHeight, Sizing: gg.FixedFixed, Padding: gg.NewPadding(0, 0, 0, stage.Pad-table.TitlePad), Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Content: titles}))

	leaving := len(p.closing) > 0
	rules, part := p.drawn(s.W, rules)
	p.openings(s.W)
	row := func(r ruleRecord) float32 {
		if o := p.open[r.rule.Id]; o != nil {
			return z.row + p.whomSizes(s, z.target(room), r, o).height*o.share
		}
		return z.row
	}
	groups := p.groups(rules)
	tall, places := float32(headHeight+2), float32(0)
	for i, g := range groups {
		high := g.height(row, part)
		tall += high
		places += high * float32(i%64+1)
	}
	moved := p.layout != [2]float32{tall, places}
	at := s.W.ScrollVerticalOffset(path + ":" + ruleRows)
	if p.layout = [2]float32{tall, places}; moved {
		// the list asks for heights only when their number changes, and goes then
		// by the first line in sight, which is a whole group
		s.W.InvalidateListHeights(path + ":" + ruleRows)
	}
	if p.top {
		p.top = false
		at = 0
		s.W.ScrollVerticalTo(path+":"+ruleRows, 0)
	}
	tr := gg.ColorTransparent
	rows := gg.VirtualList(gg.VirtualListCfg{ID: ruleRows, ItemCount: len(groups), Sizing: gg.FillFill, FocusDisabled: true, Padding: gg.NoPadding, SizeBorder: gg.NoBorder, Radius: gg.NoRadius,
		Colors:     gg.ColorSet{Base: tr, Border: tr, BorderFocus: tr, Hover: tr, Focus: tr, Click: tr},
		ItemKey:    func(i int) string { return groups[i].id },
		ItemHeight: func(i int, _ float32) float32 { return groups[i].height(row, part) },
		ItemView: func(i int, _ float32) gg.View {
			return p.group(s, room-1, z, path, groups[i], row, part, i == len(groups)-1)
		},
	})
	content := []gg.View{head, s.Line(), rows}
	if p.want != 0 && !p.loading {
		p.meet(s.W, path, groups)
	}
	if leaving && len(p.closing) == 0 {
		content = append(content, stage.StayScrolled(path+":"+ruleRows, at))
	}
	c := s.Card(room, content...)
	c.ID, c.Focusable, c.A11YRole, c.Sizing, c.MaxHeight = ruleList, true, gg.AccessRoleList, gg.FixedFill, tall
	c.OnKeyDown = func(ctx gg.EventCtx) { p.key(path, ctx) }
	c.OnClick = func(ctx gg.EventCtx) { stage.ClosePopups(ctx.Window) }
	return gg.Column(c)
}

// meet opens the rule another page asked for and scrolls to it.
func (p *Rules) meet(w *gg.Window, path string, groups []ruleGroup) {
	for i, g := range groups {
		for _, r := range g.rules {
			if r.rule.Id != p.want {
				continue
			}
			p.active = p.want
			if !p.isOpen(p.want) {
				p.toggle(w, r)
			}
			w.ScrollIndexIntoView(path+":"+ruleRows, i)
		}
	}
	p.want = 0
}

// choose selects rules, or takes them out of the selection.
func (p *Rules) choose(rules []ruleRecord, on bool) {
	for _, r := range rules {
		if on {
			p.selected[r.rule.Id] = true
		} else {
			delete(p.selected, r.rule.Id)
		}
	}
}

// group is what its rules share, with a branch to the other side of each.
func (p *Rules) group(s *stage.Stage, room float32, z ruleSizes, path string, g ruleGroup, row func(ruleRecord) float32, part func(ruleRecord) (tall, line float32), last bool) gg.View {
	r := g.rules[0]
	id := RulesID + "_group_" + g.id
	add := s.Tool(id+"_add", stage.IconPlus, i18n.T("gui.rules.add_for", p.sideName(r, p.byAccounts)), func(w *gg.Window) {
		if keys, accounts := sidesOf(r.rule); p.byAccounts {
			p.createFrom(w, "", accounts)
		} else {
			p.createFrom(w, keys, "")
		}
	})
	inner := z.shared - stage.Pad - 32
	about := gg.Row(stage.Bare(gg.ContainerCfg{Width: z.shared, Height: z.row, Sizing: gg.FixedFixed, Padding: gg.NewPadding(0, 0, 0, stage.Pad), Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Content: []gg.View{
		cellOf(inner, gg.HAlignLeft, p.shared(s, id, r, p.byAccounts, inner)), add}}))
	rules, ways := make([]gg.View, len(g.rules)), make([]branch, len(g.rules))
	for i, r := range g.rules {
		rules[i] = p.row(s, room-z.shared-ruleBranch, z, path, r)
		if o := p.open[r.rule.Id]; o != nil {
			rules[i] = stage.Column(room-z.shared-ruleBranch, 0, rules[i], p.whom(s, z.target(room+1), r, o))
		}
		tall, line := part(r)
		ways[i] = branch{tall: row(r) * tall, at: z.row / 2 * tall, line: line}
		if line < 1 {
			c := stage.Bare(gg.ContainerCfg{Width: room - z.shared - ruleBranch, Height: row(r) * tall, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Clip: true, Disabled: tall < 1, Content: []gg.View{rules[i]}})
			stage.Fade(&c, line)
			rules[i] = gg.Column(c)
		}
	}
	high := g.height(row, part)
	body := gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Height: high - 1, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Clip: high < z.row+2*groupPad+1, Padding: gg.PadVH(groupPad, 0), Spacing: gg.NoSpacing, VAlign: gg.VAlignTop, Content: []gg.View{
		about, branches(s, ways), stage.Column(room-z.shared-ruleBranch, 0, rules...)}}))
	if last {
		return body
	}
	return stage.Column(room, 0, body, s.Line())
}

// branch is the way to a rule as high as tall, which it meets at at; line is
// how much of it is drawn.
type branch struct{ tall, at, line float32 }

// branches lead from the shared side to its rules.
func branches(s *stage.Stage, ways []branch) gg.View {
	const w, r, trunk = ruleBranch, 8, 14
	var b strings.Builder
	// each goes on where the one before leaves the trunk
	high, before := float32(0), float32(0)
	for i, way := range ways {
		y := high + float32(int(way.at))
		high += way.tall
		switch from := float32(trunk + r); {
		case i == 0:
			fmt.Fprintf(&b, "M4 %g H%g", y, 4+(w-8)*way.line)
		case i == len(ways)-1 && way.line < .5:
			// first down, then across
			fmt.Fprintf(&b, "M%d %g V%g", trunk, before, before+(y-r-before)*2*way.line)
		default:
			line := way.line
			if i == len(ways)-1 {
				line = 2*line - 1
			}
			fmt.Fprintf(&b, "M%d %g V%g Q%d %g %g %g H%g", trunk, before, max(before, y-r), trunk, y, from, y, from+(w-4-from)*line)
		}
		if before = y; i > 0 {
			before = y - r
		}
	}
	return stage.Picture(fmt.Sprintf(`<path d="%s" fill="none" stroke="%s" stroke-width="1.5" stroke-linecap="round"/>`, b.String(), s.Hex(s.Control)), w, high, w)
}

// items are what can be done with the rule r.
func (p *Rules) items(r ruleRecord) []stage.Item {
	rs := []ruleRecord{r}
	if p.selected[r.rule.Id] {
		rs = p.chosen()
	}
	var items []stage.Item
	if len(rs) == 1 {
		items = append(items, stage.Item{ID: RulesID + "_whom", Label: i18n.T("gui.rules.whom"), Note: i18n.T("gui.help.key_enter"), Icon: stage.IconInfo, Do: func(w *gg.Window) { p.toggle(w, r) }},
			stage.Item{ID: RulesID + "_edit", Label: i18n.T("gui.rules.edit_expiry"), Note: kit.ShortcutOf(kit.Edit), Icon: stage.IconEdit, Do: func(w *gg.Window) { p.edit(w, r) }})
	}
	return append(items, stage.Item{ID: RulesID + "_delete", Label: i18n.T("crud.delete"), Note: kit.ShortcutOf(kit.Delete), Icon: stage.IconTrash, Danger: true, Line: len(items) > 0, Do: func(w *gg.Window) { p.askDelete(w, rs) }})
}

// row is a rule as a target of its group: the other side, how much of all that
// is, and when it ends.
func (p *Rules) row(s *stage.Stage, width float32, z ruleSizes, path string, r ruleRecord) gg.View {
	id := r.rule.Id
	on, under := p.selected[id], stage.Focused(s.W, path) && p.active == id
	if stage.MenuOpen(s.W, path) {
		// the button that opened it is lit in place of the row
		under = p.menuAt == id && !stage.MenuFrom(s.W, path)
	}
	rowID := ruleRowID(id)
	hint, warns := r.hint()
	name := p.side(s, rowID+"_name", r, !p.byAccounts, z.reach == 0 && z.expiry > 0 && hint == "", z.words, z.name-4)
	switch {
	case hint != "" && (z.expiry > 0 || warns):
		fg := s.Muted
		if warns {
			fg = s.Warn
		}
		short := s.Short(hint, stage.SizeSmall, false, z.name-4)
		line := s.Text(short, fg, stage.SizeSmall, false)
		if short != hint {
			line = s.Hint(rowID+"_hint", hint, line)
		}
		name = stage.Column(0, 1, name, line)
	case z.expiry == 0:
		// the expiry is worth a word only if there is one
		text, none := r.count(!p.byAccounts)
		fg := s.Muted
		if none {
			fg = s.Warn
		}
		if !r.rule.ExpiresAt.IsZero() {
			until := ExpirySentence(r.rule.ExpiresAt)
			_, tone, _ := ExpiryText(r.rule.ExpiresAt)
			if text += " · " + until; s.TextWidth(text, stage.SizeSmall, false) > z.name-4 {
				text = until
			}
			if tone == kit.ToneWarn || tone == kit.ToneBad {
				fg, _ = s.Tone(tone)
			}
		}
		name = stage.Column(0, 1, name, s.Text(s.Short(text, stage.SizeSmall, false, z.name-4), fg, stage.SizeSmall, false))
	}
	views := []gg.View{
		s.CheckZone(ruleCheckID(id), r.keyName+" → "+r.accountName, on, ruleCheck, ruleCheck, func(ctx gg.EventCtx) {
			stage.ClosePopups(ctx.Window)
			ctx.Window.SetFocus(path)
			p.pick(id, true, ctx.Event.Modifiers&gg.ModShift != 0)
		}),
		cellOf(z.name, gg.HAlignLeft, name),
	}
	if z.reach > 0 {
		views = append(views, cellOf(z.reach, gg.HAlignLeft, p.reach(s, r, z.bar)))
	}
	if z.expiry > 0 {
		until := s.Text(i18n.T("crud.never"), s.Muted, stage.SizeSmall, false)
		if !r.rule.ExpiresAt.IsZero() {
			until = ExpiryView(s, rowID+"_expires", r.rule.ExpiresAt)
		}
		views = append(views, cellOf(z.expiry, gg.HAlignLeft, until))
	}
	arrow, say := stage.IconDown, i18n.T("gui.rules.whom")
	if p.isOpen(id) {
		arrow, say = stage.IconUp, i18n.T("gui.rules.whom_close")
	}
	views = append(views,
		cellOf(ruleOpen, gg.HAlignCenter, s.Tool(ruleOpenID(id), arrow, say, func(w *gg.Window) { p.click(w, path, r, 0) })),
		// like the menu of a row of a table; the keyboard uses the list's keys
		s.MoreTool(ruleMoreID(id), ruleMenu, func(w *gg.Window, at stage.Spot) {
			p.menuAt = id
			stage.OpenMenu(w, path, at, p.items(r))
		}))
	c := stage.Bare(gg.ContainerCfg{ID: rowID, Width: width - stage.BarRoom, Height: z.row, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(8), Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover}, Content: views,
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
	return gg.Row(c)
}

// count tells how many keys or accounts r matches now; none is a warning.
func (r ruleRecord) count(accounts bool) (text string, none bool) {
	if accounts {
		if r.accounts == 1 {
			return i18n.T("gui.rules.accounts_one", 1), false
		}
		return i18n.T("gui.rules.accounts_many", r.accounts), r.accounts == 0
	}
	// all the rule names, of which some may have expired
	text = i18n.T("gui.rules.keys_many", r.keys+r.expiredKeys)
	if r.keys+r.expiredKeys == 1 {
		text = i18n.T("gui.rules.keys_one", 1)
	}
	if r.expiredKeys > 0 {
		text += ", " + i18n.T("gui.rules.keys_expired", r.expiredKeys)
	}
	return text, r.keys == 0
}

// reach tells how many accounts, or keys, the rule reaches, and shows which
// part of all that is on a bar width wide, if there is one.
func (p *Rules) reach(s *stage.Stage, r ruleRecord, width float32) gg.View {
	n, all := r.accounts, p.activeAccounts
	if p.byAccounts {
		n, all = r.keys, p.validKeys
	}
	// the expired ones reach nothing
	r.expiredKeys = 0
	text, none := r.count(!p.byAccounts)
	fg := s.Muted
	if none {
		fg = s.Warn
	}
	number := s.Text(s.Short(text, stage.SizeSmall, false, reachText-8), fg, stage.SizeSmall, false)
	if width == 0 {
		return number
	}
	fill := float32(0)
	if n > 0 && all > 0 {
		fill = max(4, width*float32(n)/float32(all))
	}
	bar := func(width float32, c gg.Color, in ...gg.View) gg.View {
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: 4, Sizing: gg.FixedFixed, Color: c, Radius: gg.RadiusPx(2), Content: in}))
	}
	return stage.Row(0, 10, bar(width, s.Soft, bar(fill, s.Mark)), number)
}

// sideName names the key or the account side of r.
func (p *Rules) sideName(r ruleRecord, accounts bool) string {
	if accounts {
		return r.accountName
	}
	return r.keyName
}

// shared is what a group of rules has in common. A tag and a record look alike
// there, so that the names make one column: an icon, the name and how many that
// are now. The icon of a tag has its color.
func (p *Rules) shared(s *stage.Stage, id string, r ruleRecord, accounts bool, width float32) gg.View {
	const indent = 16 + 8
	tag, name, icon, with := r.rule.PublicKeyTag, r.keyName, stage.IconKey, "gui.rules.keys_with"
	if accounts {
		tag, name, icon, with = r.rule.AccountTag, r.accountName, stage.IconAccount, "gui.rules.accounts_with"
	}
	color, hint := s.Muted, name
	if tag != "" {
		name, icon, hint = tag, stage.IconTag, i18n.T(with)+" "+tag
		if hue, ok := kit.Hue(p.meta.Color(tag)); ok {
			color = hue
		}
	}
	short := s.Short(name, stage.SizeText, true, width-indent)
	first := gg.Row(stage.Bare(gg.ContainerCfg{Height: 22, Sizing: gg.FitFixed, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(8),
		Content: []gg.View{s.Icon(icon, 16, color), s.Text(short, s.Colors.Text, stage.SizeText, true)}}))
	if tag != "" || short != name {
		first = s.Hint(id+"_name", hint, first)
	}
	text, none := r.count(accounts)
	fg := s.Muted
	if none {
		fg = s.Warn
	}
	count := s.Short(text, stage.SizeSmall, false, width-indent)
	line := s.Text(count, fg, stage.SizeSmall, false)
	if count != text {
		line = s.Hint(id+"_count", text, line)
	}
	return stage.Column(0, 1, first, gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(0, 0, 0, indent), Content: []gg.View{line}})))
}

// side is one side of a rule: the tag, the record or "all"; counted has how
// many that are now below it, words what the tag is one of before it.
func (p *Rules) side(s *stage.Stage, id string, r ruleRecord, accounts, counted, words bool, width float32) gg.View {
	tag, name, icon := r.rule.PublicKeyTag, r.keyName, stage.IconKey
	if accounts {
		tag, name, icon = r.rule.AccountTag, r.accountName, stage.IconAccount
	}
	var first gg.View
	full, cut := name, false
	if tag != "" {
		hue, _ := kit.Hue(p.meta.Color(tag))
		short := s.Short(tag, stage.SizeSmall, false, min(150, width-30))
		first = s.Tag(stage.Tag{Text: short, Color: hue})
		with := i18n.T("gui.rules.keys_with")
		if accounts {
			with = i18n.T("gui.rules.accounts_with")
		}
		if words && s.TextWidth(with, stage.SizeText, false)+min(s.TextWidth(tag, stage.SizeSmall, false), 150)+40 <= width {
			first = stage.Row(0, 8, s.Text(with, s.Muted, stage.SizeText, false), first)
		}
		full, cut = tag, short != tag
	} else {
		short := s.Short(name, stage.SizeText, true, width-24)
		cut = short != name
		first = stage.Row(0, 8, s.Icon(icon, 16, s.Muted), s.Text(short, s.Colors.Text, stage.SizeText, true))
	}
	view := gg.Row(stage.Bare(gg.ContainerCfg{Height: 22, Sizing: gg.FitFixed, VAlign: gg.VAlignMiddle, Content: []gg.View{first}}))
	if counted {
		text, none := r.count(accounts)
		fg := s.Muted
		if none {
			fg = s.Warn
		}
		short := s.Short(text, stage.SizeSmall, false, width)
		line := s.Text(short, fg, stage.SizeSmall, false)
		if short != text {
			line = s.Hint(id+"_count", text, line)
		}
		view = stage.Column(0, 1, view, line)
	}
	if cut {
		return s.Hint(id+"_name", full, view)
	}
	return view
}

// click opens or closes the rule; with Ctrl, Cmd or Shift it selects it.
func (p *Rules) click(w *gg.Window, path string, r ruleRecord, mods gg.Modifier) {
	stage.ClosePopups(w)
	w.SetFocus(path)
	toggle, extend := mods&(gg.ModCtrl|gg.ModSuper) != 0, mods&gg.ModShift != 0
	if toggle || extend {
		p.pick(r.rule.Id, toggle, extend)
		return
	}
	p.active = r.rule.Id
	p.toggle(w, r)
}

// key moves through the rules, selects them and acts on them.
func (p *Rules) key(path string, ctx gg.EventCtx) {
	w, e := ctx.Window, ctx.Event
	if stage.MenuKeys(path, ctx) {
		return
	}
	rules := p.onPage(p.shown())
	i := -1
	for j, r := range rules {
		if r.rule.Id == p.active {
			i = j
		}
	}
	if len(rules) == 0 {
		return
	}
	move := func(to int) { p.moveTo(w, path, rules, to, e.Modifiers&gg.ModShift != 0) }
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
		p.choose(rules, true)
	case k == gg.KeyEscape && len(p.selected) > 0:
		clear(p.selected)
	case (k == gg.KeyDelete || k == gg.KeyBackspace) && len(p.selected) > 0:
		p.askDelete(w, p.chosen())
	case k == gg.KeySpace && i >= 0:
		p.pick(p.active, true, false)
	case k == gg.KeyEnter && i >= 0:
		p.toggle(w, rules[i])
	default:
		return
	}
	ctx.Consume()
}
