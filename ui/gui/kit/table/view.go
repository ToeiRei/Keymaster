// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the table with its columns, group rows, selection, sorting
// and row menus.

package table

import (
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

const (
	headHeight  = 38
	rowHeight   = 45
	tallHeight  = 59
	groupHeight = 37
	// between is the room between two columns, side that at the ends,
	// more than [stage.BarRoom]
	between, side = 16, 16
	// checkWidth and menuWidth are for the checkbox and the menu button
	checkWidth, menuWidth = 48, 56
	// boxed is what the box is in the middle of: a little off the edge
	boxed = checkWidth - between + 4
	// defaultWidth is for a column without one, minWidth the narrowest one
	// is squeezed to and fillWidth what the filling one gets at least
	defaultWidth, minWidth, fillWidth = 120, 48, 160
	// iconWidth is for a column with an icon for a title, tightFill what the
	// filling column gets beside those before it goes, if it may
	iconWidth, tightFill = 30, 100
	rowsID               = "rows"
)

// RowID is the ID of the i-th line of a table, group headers included; its
// checkbox has "_check" added and its menu button "_more".
func RowID(i int) string { return "row_" + strconv.Itoa(i) }

// SortID is the ID of the header of the column col.
func SortID(col string) string { return "sort_" + col }

// slot is a column with the width it gets, and whether its title is an icon.
type slot struct {
	col, width int
	icon       bool
}

// fit chooses the columns to show in room and their widths. Where there is too
// little, titles turn into icons, then columns go by rank, then all shrink
// alike. The filling one takes what is left.
func (t *Table[R]) fit(room float32, needs func(Column[R]) float32) []slot {
	var slots []slot
	fill, first, tight := -1, -1, false
	for i, c := range t.cols {
		if t.hidden[c.ID] {
			continue
		}
		if first < 0 {
			first = i
		}
		if c.Fill || fill < 0 {
			fill = i
		}
		slots = append(slots, slot{col: i})
	}
	need := func(i int) float32 {
		n := needs(t.cols[i])
		switch c := t.cols[i]; {
		case tight && c.Icon != "":
			return iconWidth
		case tight && i == fill && c.Rank > 0:
			return tightFill
		case i == fill && c.Fill:
			return max(n, fillWidth)
		}
		return n
	}
	total := func() (sum float32) {
		for _, s := range slots {
			sum += need(s.col) + between
		}
		return sum - between
	}
	tight = total() > room
	for total() > room {
		worst := -1
		for i, s := range slots {
			if r := t.cols[s.col].Rank; r > 0 && s.col != first && (worst < 0 || r >= t.cols[slots[worst].col].Rank) {
				worst = i
			}
		}
		if worst < 0 {
			break
		}
		if slots[worst].col == fill {
			fill = first
		}
		slots = append(slots[:worst], slots[worst+1:]...)
	}
	gaps := float32(len(slots)-1) * between
	scale := min(1, (room-gaps)/max(1, total()-gaps))
	left := room - gaps
	for i, s := range slots {
		slots[i].icon = tight && t.cols[s.col].Icon != ""
		if s.col != fill {
			slots[i].width = int(max(minWidth, need(s.col)*scale))
			if slots[i].icon {
				slots[i].width = iconWidth
			}
			left -= float32(slots[i].width)
		}
	}
	for i, s := range slots {
		if s.col == fill {
			slots[i].width = int(max(minWidth, left))
		}
	}
	return slots
}

func (t *Table[R]) tall() bool {
	for _, c := range t.cols {
		if c.Sub != nil && !t.hidden[c.ID] {
			return true
		}
	}
	return false
}

func (t *Table[R]) height(l line[R]) float32 {
	switch {
	case l.group:
		return groupHeight
	case t.tall():
		return tallHeight
	}
	return rowHeight
}

// item is a line as it is drawn: the one with the index at, or one that is on
// its way out, with -1.
type item[R any] struct {
	line[R]
	at   int
	high float32
}

// rowID is the ID of the row of x.
func (x item[R]) rowID() string {
	if x.at < 0 {
		return "gone_" + x.id()
	}
	return RowID(x.at)
}

// drawn are the lines with those on their way out.
// ended is set when the last of these have just closed.
func (t *Table[R]) drawn(w *gg.Window, path string) (items []item[R], ended bool) {
	left := float32(0)
	if len(t.leaving) > 0 {
		id := path + ":leaving"
		if !t.closing {
			t.closing = true
			stage.Begin(w, id)
		}
		if left = 1 - stage.Move(w, id, 1, stage.Gone); left <= 0 {
			t.leaving, ended = nil, true
		}
		// the list asks for heights only when their number changes
		w.InvalidateListHeights(path + ":" + rowsID)
	}
	out := t.leaving
	items = make([]item[R], 0, len(t.lines)+len(t.leaving))
	for i := range len(t.lines) + 1 {
		for ; len(out) > 0 && out[0].before == i; out = out[1:] {
			items = append(items, item[R]{out[0].line, -1, max(1, t.height(out[0].line)*left)})
		}
		if i < len(t.lines) {
			items = append(items, item[R]{t.lines[i], i, t.height(t.lines[i])})
		}
	}
	return items, ended
}

// View is the table, as wide as [kit.Room]. It fills the height there is.
func (t *Table[R]) View(w *gg.Window) gg.View {
	if !t.shown {
		t.shown, t.firstSort, t.firstDesc = true, t.sortBy, t.desc
	}
	t.refresh()
	room := kit.Room(w)
	return gg.ViewFunc(func(w *gg.Window) gg.View { return t.draw(stage.New(w), room) })
}

func (t *Table[R]) draw(s *stage.Stage, width float32) gg.View {
	w := s.W
	path := w.EffID(t.id)
	focused := stage.Focused(w, path)
	inner := width - 2*side - 1 - lineWidth
	if t.multi {
		inner -= checkWidth - side
	}
	if t.menu != nil {
		inner -= menuWidth - side
	}
	slots := t.fit(inner, func(c Column[R]) float32 {
		n := c.Width
		if n == 0 {
			n = defaultWidth
		}
		return max(n, s.TextWidth(c.Title, stage.SizeSmall, true)+22)
	})
	views := []gg.View{t.head(s, slots), s.Line()}
	if len(t.lines) == 0 {
		if t.empty != "" {
			views = append(views, gg.Row(stage.Bare(gg.ContainerCfg{Height: 88, Sizing: gg.FillFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(t.empty, s.Muted, stage.SizeText, false)}})))
		}
	} else {
		tr := gg.ColorTransparent
		if t.top {
			t.top = false
			w.ScrollVerticalTo(path+":"+rowsID, 0)
		}
		items, ended := t.drawn(w, path)
		list := gg.VirtualListCfg{ID: rowsID, ItemCount: len(items), Sizing: gg.FillFill, FocusDisabled: true, Padding: gg.NoPadding, SizeBorder: gg.NoBorder, Radius: gg.NoRadius,
			Colors:     gg.ColorSet{Base: tr, Border: tr, BorderFocus: tr, Hover: tr, Focus: tr, Click: tr},
			ItemKey:    func(i int) string { return items[i].id() },
			ItemHeight: func(i int, _ float32) float32 { return items[i].high },
			ItemView: func(i int, _ float32) gg.View {
				x := items[i]
				var v gg.View
				if x.group {
					v = t.groupRow(s, x, focused)
				} else {
					v = t.row(s, x, slots, path, focused)
				}
				if x.at >= 0 {
					return v
				}
				closing := stage.Bare(gg.ContainerCfg{Height: x.high, Sizing: gg.FillFixed, Radius: gg.NoRadius, Clip: true, Disabled: true, Content: []gg.View{v}})
				stage.Fade(&closing, x.high/t.height(x.line))
				return gg.Column(closing)
			}}
		if t.maxHeight > 0 {
			tall := float32(0)
			for _, x := range items {
				if tall += x.high; tall > t.maxHeight {
					break
				}
			}
			list.Sizing, list.Height = gg.FillFixed, min(tall, t.maxHeight-headHeight-1)
		}
		views = append(views, gg.VirtualList(list))
		if ended {
			views = append(views, stage.StayScrolled(path+":"+rowsID, w.ScrollVerticalOffset(path+":"+rowsID)))
		}
	}
	c := s.Card(width, views...)
	if t.maxHeight == 0 {
		c.Sizing = gg.FixedFill
	}
	c.ID, c.Focusable, c.OnKeyDown, c.A11YRole = t.id, true, func(ctx gg.EventCtx) { t.keys(path, ctx) }, gg.AccessRoleList
	c.OnClick = func(ctx gg.EventCtx) { stage.ClosePopups(ctx.Window) }
	return gg.Column(c)
}

// head has the titles, which sort when clicked.
func (t *Table[R]) head(s *stage.Stage, slots []slot) gg.View {
	var views []gg.View
	var check gg.View
	left := float32(side - TitlePad)
	if t.multi {
		left = 0
		n := len(t.Selected())
		all := n > 0 && n == len(t.visible)
		check = s.CheckZone("all", i18n.T("gui.crud.select_all"), all, lineWidth+checkWidth-TitlePad, boxed, func(ctx gg.EventCtx) { t.pickAll(ctx.Window) }, stage.Row(lineWidth, 0))
	} else {
		check = stage.Row(lineWidth, 0)
	}
	for _, sl := range slots {
		c := t.cols[sl.col]
		fg, on := s.Muted, t.sortBy == c.ID
		if on {
			fg = s.Colors.Text
		}
		title := s.Text(s.Short(c.Title, stage.SizeSmall, true, float32(sl.width)-18), fg, stage.SizeSmall, true)
		if sl.icon {
			title = s.Icon(c.Icon, 16, fg)
		}
		var view gg.View
		if t.ordered {
			view = gg.Row(stage.Bare(gg.ContainerCfg{Width: float32(sl.width) + TitlePad, Height: 28, Sizing: gg.FixedFixed, Padding: gg.NewPadding(0, 0, 0, TitlePad), VAlign: gg.VAlignMiddle, Content: []gg.View{title}}))
		} else {
			view = Title(s, c.ID, c.Title, title, float32(sl.width)+TitlePad, fg, on, t.desc, func() { t.sort(c.ID) })
		}
		if sl.icon {
			view = s.Details(SortID(c.ID), c.Title, nil, view)
		}
		views = append(views, view)
	}
	titles := gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NewPadding(0, side, 0, left), Spacing: gg.SpacingPx(between - TitlePad), VAlign: gg.VAlignMiddle, Content: views}))
	return gg.Row(stage.Bare(gg.ContainerCfg{Height: headHeight, Sizing: gg.FillFixed, Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Content: []gg.View{check, titles}}))
}

// TitlePad is the room before the text of a [Title]. It begins that much before its column,
// so that the text lines up with what is below it.
const TitlePad = 8

// Title is the head of the column col, called name, which sorts it. It is width
// wide, [TitlePad] included, so that one sees all that can be clicked. It shows
// text, and in the color fg which way the list is sorted if it is by col.
func Title(s *stage.Stage, col, name string, text gg.View, width float32, fg gg.Color, sorted, desc bool, sort func()) gg.View {
	content := []gg.View{text}
	if sorted {
		icon := stage.IconUp
		if desc {
			icon = stage.IconDown
		}
		content = append(content, s.Icon(icon, 14, fg))
	}
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		c := stage.Bare(gg.ContainerCfg{ID: SortID(col), Focusable: true, ClickOnSpace: true, ClickOnEnter: true, A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: name},
			Width: width, Height: 28, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(6), Padding: gg.NewPadding(0, 0, 0, TitlePad), Spacing: gg.SpacingPx(min(4, width-TitlePad-iconWidth)), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Soft},
			OnClick: func(ctx gg.EventCtx) { sort(); ctx.Consume() }, Content: content})
		if stage.Focused(w, w.EffID(c.ID)) {
			s.Ring(&c)
		}
		return gg.Row(c)
	})
}

// lineWidth is the stripe at the left end of a selected row.
const lineWidth = 3

// sort goes from ascending over descending to the order of the items.
func (t *Table[R]) sort(col string) {
	switch {
	case t.sortBy != col:
		t.SortBy(col, false)
	case !t.desc:
		t.SortBy(col, true)
	default:
		t.SortBy("", false)
	}
}

// Name is what the first column says of r, or its key.
func (t *Table[R]) Name(r R) string {
	if len(t.cols) > 0 {
		if name := t.cols[0].text(r); name != "" {
			return name
		}
	}
	return t.key(r)
}

// frame is a row of the list with a line below it.
func (t *Table[R]) frame(s *stage.Stage, c gg.ContainerCfg) gg.View {
	tall := c.Height
	c.Height--
	c.Sizing = gg.FillFixed
	return gg.Column(stage.Bare(gg.ContainerCfg{Height: tall, Sizing: gg.FillFixed, Radius: gg.NoRadius, Spacing: gg.NoSpacing, Content: []gg.View{gg.Row(c), s.Line()}}))
}

func (t *Table[R]) groupRow(s *stage.Stage, x item[R], focused bool) gg.View {
	l := x.line
	g := l.path[len(l.path)-1]
	icon := stage.IconDown
	closed := t.closed[pathID(l.path)]
	if closed {
		icon = stage.IconRight
	}
	content := []gg.View{s.Icon(icon, 16, s.Muted)}
	if hue, ok := kit.Hue(g.Color); ok {
		content = append(content, stage.Dot(hue))
	}
	content = append(content, s.Text(g.Text, s.Colors.Text, stage.SizeSmall, true), s.Text(strconv.Itoa(l.count), s.Muted, stage.SizeSmall, false))
	c := stage.Bare(gg.ContainerCfg{ID: x.rowID(), Height: groupHeight, Color: s.Soft, Radius: gg.NoRadius, Padding: gg.NewPadding(0, side, 0, 12+20*float32(len(l.path)-1)), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle,
		A11YRole: gg.AccessRoleDisclosure, A11YCfg: gg.A11YCfg{A11YLabel: g.Text}, Hover: gg.HoverStyle{Color: s.Track}, Content: content,
		OnClick: func(ctx gg.EventCtx) {
			ctx.Window.SetFocus(ctx.Window.EffID(t.id))
			t.active = l.id()
			t.toggleGroup(l.path)
			ctx.Consume()
		}})
	if !closed {
		c.A11YState = gg.AccessStateExpanded
	}
	if focused && t.active == l.id() {
		c.Color, c.Hover = s.Selected, gg.HoverStyle{}
	}
	return t.frame(s, c)
}

func (t *Table[R]) row(s *stage.Stage, x item[R], slots []slot, path string, focused bool) gg.View {
	l, i, id := x.line, x.at, x.rowID()
	on, under := t.selected[l.key], focused && t.active == l.id() || t.opened == l.key
	if stage.MenuOpen(s.W, path) {
		// the menu may be for a row that is not the active one
		under = t.menuAt == l.id()
		if stage.MenuFrom(s.W, path) {
			// its button is lit
			under = t.opened == l.key
		}
	}
	stripe := gg.ColorTransparent
	switch {
	case on:
		stripe = s.Mark
	case under:
		stripe = s.Control
	}
	views := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Width: lineWidth, Sizing: gg.FixedFill, Color: stripe, Radius: gg.NoRadius}))}
	var cells []gg.View
	left := float32(side)
	if t.multi {
		left = 0
		// all of the row's left end selects, not only the box
		views = []gg.View{s.CheckZone(id+"_check", t.Name(l.r), on, lineWidth+checkWidth, boxed, func(ctx gg.EventCtx) {
			stage.ClosePopups(ctx.Window)
			ctx.Window.SetFocus(path)
			t.pick(ctx.Window, i, true, ctx.Event.Modifiers&gg.ModShift != 0)
		}, views...)}
	}
	for _, sl := range slots {
		cells = append(cells, gg.Row(stage.Bare(gg.ContainerCfg{Width: float32(sl.width), Sizing: gg.FixedFit, VAlign: gg.VAlignMiddle, Content: []gg.View{t.cell(s, id, t.cols[sl.col], l.r, float32(sl.width))}})))
	}
	right := float32(side)
	if t.menu != nil {
		right = 0
	}
	views = append(views, gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NewPadding(0, right, 0, left), Spacing: gg.SpacingPx(between), VAlign: gg.VAlignMiddle, Content: cells})))
	if t.menu != nil {
		// all of the row's right end opens the menu, not only the dots
		views = append(views, s.MoreTool(id+"_more", menuWidth, func(w *gg.Window, at stage.Spot) { t.openMenu(w, path, i, at) }))
	}
	c := stage.Bare(gg.ContainerCfg{ID: id, Height: t.height(l), Radius: gg.NoRadius, Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover}, A11YRole: gg.AccessRoleListItem, A11YCfg: gg.A11YCfg{A11YLabel: t.Name(l.r)},
		OnMouseDown: func(ctx gg.EventCtx) {
			if ctx.Event.MouseButton == gg.MouseRight && t.menu != nil {
				t.openMenu(ctx.Window, path, i, stage.SpotAt(ctx))
				ctx.Consume()
			}
		},
		OnClick: func(ctx gg.EventCtx) {
			if ctx.Event.MouseButton != gg.MouseRight {
				t.clicked(ctx.Window, path, i, ctx.Event.Modifiers)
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
	return t.frame(s, c)
}

// clicked opens the record of line i, or selects it with Ctrl, Cmd or Shift or
// where there is nothing to open.
func (t *Table[R]) clicked(w *gg.Window, path string, i int, mods gg.Modifier) {
	stage.ClosePopups(w)
	w.SetFocus(path)
	l := t.lines[i]
	toggle, extend := mods&(gg.ModCtrl|gg.ModSuper) != 0, mods&gg.ModShift != 0
	switch {
	case t.multi && (toggle || extend) || !t.details && t.onActivate == nil:
		t.pick(w, i, toggle, extend)
	case again(w):
	case t.details:
		t.active, t.anchor, t.opened = l.id(), l.id(), l.key
	default:
		t.active, t.anchor = l.id(), l.id()
		t.onActivate(w, l.r)
	}
}

// secondClick is how long after a row was opened a click on another is taken
// for the second one of a double click: it would open what appeared below the
// pointer.
const secondClick = 400 * time.Millisecond

const lastOpened = "table.opened"

// again reports whether a row was opened a moment ago, in any table of w.
func again(w *gg.Window) bool {
	m, now := gg.StateMap[string, time.Time](w, lastOpened, 1), time.Now()
	if last, ok := m.Get(lastOpened); ok && now.Sub(last) < secondClick {
		return true
	}
	m.Set(lastOpened, now)
	return false
}

// openMenu opens the menu of line i: for the selection if i is part of it,
// else for i alone, which leaves the selection as it is.
func (t *Table[R]) openMenu(w *gg.Window, path string, i int, at stage.Spot) {
	l := t.lines[i]
	rows := []R{l.r}
	if t.selected[l.key] {
		rows = t.Selected()
	}
	t.menuAt = l.id()
	stage.OpenMenu(w, path, at, t.menu(rows))
}

func (t *Table[R]) keys(path string, ctx gg.EventCtx) {
	w, e := ctx.Window, ctx.Event
	if stage.MenuKeys(path, ctx) {
		return
	}
	if len(t.lines) == 0 {
		return
	}
	i := t.at(t.active)
	extend := e.Modifiers&gg.ModShift != 0
	move := func(to int) { t.moveTo(w, path, to, extend) }
	switch k := e.KeyCode; {
	case k == gg.KeyDown:
		move(i + 1)
	case k == gg.KeyUp:
		move(i - 1)
	case k == gg.KeyPageDown:
		move(i + aPage)
	case k == gg.KeyPageUp:
		move(i - aPage)
	case k == gg.KeyHome:
		move(0)
	case k == gg.KeyEnd:
		move(len(t.lines) - 1)
	case k == gg.KeyA && t.multi && e.Modifiers&(gg.ModCtrl|gg.ModSuper) != 0:
		t.selectAll(w)
	case k == gg.KeyEscape && (len(t.selected) > 0 || t.opened != ""):
		t.selected, t.opened = map[string]bool{}, ""
		t.changed(w)
	case i < 0:
		return
	case t.lines[i].group && (k == gg.KeyEnter || k == gg.KeySpace || k == gg.KeyLeft && !t.closed[pathID(t.lines[i].path)] || k == gg.KeyRight && t.closed[pathID(t.lines[i].path)]):
		t.toggleGroup(t.lines[i].path)
	case t.lines[i].group:
		return
	case k == gg.KeySpace:
		t.pick(w, i, true, false)
	case k == gg.KeyEnter && t.onActivate != nil:
		t.onActivate(w, t.lines[i].r)
	default:
		return
	}
	ctx.Consume()
}

// cell draws the cell of column c of the row called row.
func (t *Table[R]) cell(s *stage.Stage, row string, c Column[R], r R, width float32) gg.View {
	id := row + "_" + c.ID
	if c.Tags != nil {
		var tags []stage.Tag
		for _, chip := range c.Tags(r) {
			hue, _ := kit.Hue(chip.Color)
			tags = append(tags, stage.Tag{Text: chip.Text, Color: hue})
		}
		return s.Tags(id, tags, width)
	}
	text := c.Text(r)
	var look Look
	if c.Look != nil {
		look = c.Look(r)
	}
	if look.Pill && text != "" {
		badge := s.Badge(s.Short(text, stage.SizeSmall, true, width-16), look.Tone)
		if c.Tip != nil {
			badge = s.Hint(id, c.Tip(r), badge)
		}
		return badge
	}
	fg := s.Colors.Text
	if look.Tone != kit.ToneNone {
		fg, _ = s.Tone(look.Tone)
	}
	room := width
	var dot gg.View
	if hue, ok := kit.Hue(look.Color); ok {
		dot = stage.Dot(hue)
		room -= 16
	}
	bold := look.Bold || c.Sub != nil
	short := s.Short(text, stage.SizeText, bold, room)
	view, cut := s.Text(short, fg, stage.SizeText, bold), short != text
	if c.Sub != nil {
		if sub := c.Sub(r); sub != "" {
			line := s.Short(sub, stage.SizeSmall, false, room)
			if line != sub {
				text, cut = text+"\n"+sub, true
			}
			view = stage.Column(0, 2, view, s.Text(line, s.Muted, stage.SizeSmall, false))
		}
	}
	if dot != nil {
		view = stage.Row(0, 8, dot, view)
	}
	if c.Tip != nil && c.Tip(r) != "" {
		text, cut = c.Tip(r), true
	}
	if cut {
		return s.Hint(id, text, view)
	}
	return view
}
