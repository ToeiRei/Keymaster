// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the filter and display menus of lists and the chips of the
// filters that are set.

package stage

import (
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Display is what the button for the look of a list opens: a section of
// chips per [Picker], and Reset, called ResetLabel.
type Display struct {
	Sections   []Picker
	ResetLabel string
	Reset      func(*gg.Window)
}

// FilterRowID is the ID of the entry of the filter p while several are to
// choose from; its options open beside it.
func FilterRowID(p string) string { return p + "_filter" }

// FilterChipID is the ID of the chip of the filter p while it is set,
// FilterOffID that of the button in it that ends the filter.
func FilterChipID(p string) string { return p + "_chip" }

// FilterOffID is described with [FilterChipID].
func FilterOffID(p string) string { return p + "_off" }

const (
	filterWidth  = 250
	displayWidth = 320
	filterRows   = 10
	searchRow    = 37
	chipHeight   = 28
	chipGap      = 6
	displayPad   = 14
)

// face is a square button with an icon; shortcut is in its tooltip, on tells
// its look.
func (s *Stage) face(id, icon, label, shortcut string, on bool, toggle func(gg.EventCtx, string), keys func(string, gg.EventCtx) bool) gg.View {
	return s.HintKeys(id+"_tip", label, shortcut, gg.ViewFunc(func(w *gg.Window) gg.View {
		path := w.EffID(id)
		opens(w, path)
		c := gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, ClickOnEnter: true, Width: controlHeight, Height: controlHeight, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Padding: gg.NoPadding,
			Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(ButtonRadius), Shadow: s.lift(), Hover: gg.HoverStyle{Color: s.Hover},
			A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: label},
			OnClick:   func(ctx gg.EventCtx) { toggle(ctx, path); ctx.Consume() },
			OnKeyDown: func(ctx gg.EventCtx) { keys(path, ctx) }}
		fg := s.Muted
		if on {
			c.Color, c.ColorBorder, c.Hover, fg = s.Selected, s.Accent, gg.HoverStyle{}, s.Accent
		}
		switch {
		case openAt(w, path) != nil:
			c.A11YState = gg.AccessStateExpanded
			if !on {
				c.Color, fg = s.Hover, s.Colors.Text
			}
		case Focused(w, path):
			s.Ring(&c)
		}
		weight := float32(1.6)
		if icon == IconMore {
			weight = 3
		}
		c.Content = []gg.View{s.icon(icon, controlIcon, weight, fg)}
		return gg.Row(c)
	}))
}

// MoreButton has the dots of a menu, beside buttons; onEscape, which may
// be nil, runs on Escape while the menu is closed.
func (s *Stage) MoreButton(id, label string, items []Item, onEscape func(*gg.Window)) gg.View {
	open := func(ctx gg.EventCtx, path string) { OpenMenu(ctx.Window, path, SpotOf(ctx), items) }
	return s.face(id, IconMore, label, "", false, open, func(path string, ctx gg.EventCtx) bool {
		switch k := ctx.Event.KeyCode; {
		case menuKeys(path, items, ctx):
			return true
		case k == gg.KeyDown:
			open(ctx, path)
		case k == gg.KeyEscape && onEscape != nil:
			onEscape(ctx.Window)
		default:
			return false
		}
		ctx.Consume()
		return true
	})
}

// FilterButton opens a menu with filters, each with its options beside it.
// They are asked for again in each frame, so they show what was picked.
func (s *Stage) FilterButton(id, label string, filters func() []Picker) gg.View {
	on := slices.ContainsFunc(filters(), Picker.set)
	return s.face(id, IconFilter, label, "", on, func(ctx gg.EventCtx, path string) { openFilters(ctx, path, filters) }, filterKeys)
}

// DisplayButton opens what changes the look of a list; keys is its shortcut.
func (s *Stage) DisplayButton(id, label, keys string, display func() Display) gg.View {
	return s.face(id, IconSliders, label, keys, false, func(ctx gg.EventCtx, path string) {
		if openAt(ctx.Window, path) != nil {
			ClosePopups(ctx.Window)
			return
		}
		openPopup(ctx.Window, popup{path: path, spot: SpotOf(ctx), display: display})
	}, escape)
}

// escape closes the popup of path on Escape.
func escape(path string, ctx gg.EventCtx) bool {
	if ctx.Event.KeyCode != gg.KeyEscape || openAt(ctx.Window, path) == nil {
		return false
	}
	ClosePopups(ctx.Window)
	ctx.Window.SetFocus(path)
	ctx.Consume()
	return true
}

// chipLine is what [Stage.WithChips] remembers of its second line, to move it.
type chipLine struct {
	// set are the filters that were set last, and of each filter how it was
	// then, to be drawn while it leaves
	set  []Picker
	last map[string]Picker
	// widths are those of the chips, height is that of all
	widths map[string]float32
	height float32
}

const chipLines = "stage.chips"

// WithChips is bar and below it a line with the filters that are set, each to
// change and to end, and more behind them. The line makes room for itself when
// the first one is set and closes after the last one, and a chip does so
// between the others.
func (s *Stage) WithChips(id string, width float32, bar gg.View, filters func() []Picker, more ...gg.View) gg.View {
	all := gg.StateMap[string, *chipLine](s.W, chipLines, 0)
	line, ok := all.Get(id)
	if !ok {
		line = &chipLine{last: map[string]Picker{}, widths: map[string]float32{}, height: chipHeight}
		all.Set(id, line)
	}
	now := filters()
	var set []Picker
	for _, p := range now {
		if p.set() {
			set, line.last[p.ID] = append(set, p), p
		}
	}
	if len(set) > 0 {
		line.set = set
	}
	to := func(on bool) float32 {
		if on {
			return 1
		}
		return 0
	}
	open := Move(s.W, id+":chips", to(len(set) > 0), Swift)
	chip := func(p Picker) gg.View {
		return s.filterChip(p, min(width, mostFitting), func() []Picker {
			for _, now := range filters() {
				if now.ID == p.ID {
					return []Picker{now}
				}
			}
			return nil
		})
	}
	var chips []gg.View
	for _, p := range now {
		share := Move(s.W, id+":chip:"+p.ID, to(p.set()), Swift)
		if last, known := line.last[p.ID]; open == 1 && known {
			if v := line.moving(last, chip(last), share); v != nil {
				chips = append(chips, v)
			}
		}
	}
	if open == 0 {
		return bar
	}
	if open < 1 {
		// all come and go with the line
		for _, p := range line.set {
			chips = append(chips, chip(p))
		}
	}
	const above = 10
	c := Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(above, 0, 0, 0), Radius: gg.NoRadius, Content: []gg.View{Flow(width, 8, append(chips, more...)...)}})
	c.AmendLayout = func(ctx gg.EventCtx) {
		if len(ctx.Layout.Children) > 0 {
			line.height = ctx.Layout.Children[0].Shape.Height
		}
	}
	if open < 1 {
		c.Height, c.Sizing, c.Clip = (above+line.height)*open, gg.FixedFixed, true
		Fade(&c, open)
	}
	return Column(width, 0, bar, gg.Column(c))
}

// moving is the chip v of p as far as share says it is there, nil while there
// is nothing to see of it. The gap beside it opens and closes with it.
func (l *chipLine) moving(p Picker, v gg.View, share float32) gg.View {
	wide := (l.widths[p.ID]+8)*share - 8
	if share <= 0 || share < 1 && l.widths[p.ID] > 0 && wide <= 0 {
		return nil
	}
	c := Bare(gg.ContainerCfg{Sizing: gg.FitFit, Content: []gg.View{v}})
	c.AmendLayout = func(ctx gg.EventCtx) {
		if len(ctx.Layout.Children) > 0 {
			l.widths[p.ID] = ctx.Layout.Children[0].Shape.Width
		}
	}
	if share < 1 {
		c.Width, c.Height, c.Sizing, c.Clip, c.Radius = max(1, wide), chipHeight, gg.FixedFixed, true, gg.NoRadius
		Fade(&c, share)
	}
	return gg.Row(c)
}

func (s *Stage) filterChip(p Picker, most float32, now func() []Picker) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		id := FilterChipID(p.ID)
		path := w.EffID(id)
		opens(w, path)
		text, colors, _ := p.value()
		named := first(p.Prefix, p.Label) + ":"
		beside := s.TextWidth(named, SizeSmall, false) + 5 + 10 + 24 + 4
		views := []gg.View{s.Text(named, s.Muted, SizeSmall, false)}
		for _, c := range colors {
			views = append(views, Dot(c))
			beside += 13
		}
		views = append(views, s.Text(s.Short(text, SizeSmall, true, most-beside), s.Colors.Text, SizeSmall, true),
			gg.Row(Bare(gg.ContainerCfg{ID: FilterOffID(p.ID), Width: 20, Height: 20, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Radius: gg.RadiusPx(4), Hover: gg.HoverStyle{Color: s.Soft},
				A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: "× " + named + " " + text},
				OnClick: func(ctx gg.EventCtx) { ClosePopups(ctx.Window); p.Pick(ctx.Window, nil); ctx.Consume() }, Content: []gg.View{s.Icon(IconCross, 12, s.Muted)}})))
		c := gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, ClickOnEnter: true, Height: chipHeight, Sizing: gg.FitFixed, VAlign: gg.VAlignMiddle, Padding: gg.NewPadding(0, 4, 0, 10), Spacing: gg.SpacingPx(5),
			Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(ButtonRadius), Shadow: s.lift(), Hover: gg.HoverStyle{Color: s.Hover},
			A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: named + " " + text},
			OnKeyDown: func(ctx gg.EventCtx) {
				if filterKeys(path, ctx) {
					return
				}
				if k := ctx.Event.KeyCode; k == gg.KeyDelete || k == gg.KeyBackspace {
					p.Pick(ctx.Window, nil)
					ctx.Consume()
				}
			},
			OnClick: func(ctx gg.EventCtx) { openFilters(ctx, path, now); ctx.Consume() }, Content: views}
		if Focused(w, path) {
			s.Ring(&c)
		}
		return gg.Row(c)
	})
}

// menuSearch is the search field of the open filters.
const menuSearch = layerID + ":" + searchID

func openFilters(ctx gg.EventCtx, path string, filters func() []Picker) {
	w := ctx.Window
	if openAt(w, path) != nil {
		ClosePopups(w)
		return
	}
	openPopup(w, popup{path: path, active: -1, spot: SpotOf(ctx), filters: filters, sub: -1})
	focusFilters(w, openAt(w, path))
}

// focusFilters puts the focus where the keys of the open filters go.
func focusFilters(w *gg.Window, o *popup) {
	if searches(o.filters()) {
		w.SetFocus(menuSearch)
	} else {
		w.SetFocus(o.path)
	}
}

// searches tells whether there is enough for a search field.
func searches(filters []Picker) bool {
	n := 0
	for _, p := range filters {
		n += len(p.Options)
	}
	return n > 8
}

// filterRow is an entry of the open filters: the filter f with its options
// beside it or, with option, one of these.
type filterRow struct {
	f      int
	option *Option
}

// filterEntries are the filters or, if there is one, its options; a search
// looks through the options of all.
func filterEntries(filters []Picker, query string) []filterRow {
	var rows []filterRow
	if len(filters) > 1 {
		for i, p := range filters {
			if strings.Contains(strings.ToLower(p.Label), strings.ToLower(query)) {
				rows = append(rows, filterRow{f: i})
			}
		}
		if query == "" {
			return rows
		}
	}
	for i, p := range filters {
		for _, o := range p.matching(query) {
			rows = append(rows, filterRow{i, &o})
		}
	}
	return rows
}

// filterKeys moves through the open filters of path; it reports whether it
// used the key.
func filterKeys(path string, ctx gg.EventCtx) bool {
	w, k := ctx.Window, ctx.Event.KeyCode
	o := openAt(w, path)
	if o == nil || o.filters == nil {
		return false
	}
	filters := o.filters()
	rows := filterEntries(filters, o.query)
	enter := k == gg.KeyEnter || k == gg.KeySpace && !searches(filters)
	step := func(at *int, d, n int) {
		if n > 0 {
			*at = (max(*at, -d) + d + n) % n
		}
	}
	if o.child != nil && o.child.active >= 0 && o.sub < len(filters) {
		p := filters[o.sub]
		switch {
		case k == gg.KeyEscape || k == gg.KeyLeft:
			o.child, o.sub = nil, -1
		case k == gg.KeyDown:
			step(&o.child.active, 1, len(p.Options))
		case k == gg.KeyUp:
			step(&o.child.active, -1, len(p.Options))
		case enter && o.child.active < len(p.Options):
			p.choose(w, path, p.Options[o.child.active].Value)
		default:
			return false
		}
		if o.child != nil && o.child.scrolls {
			w.ScrollToView(subID + ":" + optionList + ":" + OptionID(o.child.active))
		}
		ctx.Consume()
		return true
	}
	category := o.active >= 0 && o.active < len(rows) && rows[o.active].option == nil
	switch {
	case k == gg.KeyEscape:
		ClosePopups(w)
		w.SetFocus(path)
	case k == gg.KeyDown:
		step(&o.active, 1, len(rows))
		o.child, o.sub = nil, -1
	case k == gg.KeyUp:
		step(&o.active, -1, len(rows))
		o.child, o.sub = nil, -1
	case category && (enter || k == gg.KeyRight || k == gg.KeyLeft && o.query == ""):
		o.beside(w, rows[o.active].f, 0)
	case enter && o.active >= 0 && o.active < len(rows):
		filters[rows[o.active].f].choose(w, path, rows[o.active].option.Value)
	default:
		return false
	}
	if len(rows) > filterRows && o.active >= 0 {
		w.ScrollToView(layerID + ":" + optionList + ":" + filterRowID(filters, rows[o.active]))
	}
	ctx.Consume()
	return true
}

func filterRowID(filters []Picker, r filterRow) string {
	if r.option == nil {
		return FilterRowID(filters[r.f].ID)
	}
	return ChoiceID(filters[r.f].ID, r.option.Value)
}

// filterMenu is the open filters and, beside them, the options of one.
func (s *Stage) filterMenu(o *popup, ww, wh float32) []gg.View {
	filters := o.filters()
	rows := filterEntries(filters, o.query)
	o.active = min(o.active, len(rows)-1)
	if o.sub >= len(filters) {
		o.sub, o.child = -1, nil
	}
	width := float32(filterWidth)
	top := float32(4)
	if searches(filters) {
		top += searchRow
	}
	tall := float32(min(filterRows, max(1, len(rows)))) * optionRow
	x, y := o.place(width, top+tall+4, ww, wh)
	scroll := len(rows) > filterRows

	var side gg.View
	views := make([]gg.View, 0, len(rows))
	for i, r := range rows {
		p := filters[r.f]
		c := s.option(filterRowID(filters, r), optionRow, i == o.active || r.option == nil && r.f == o.sub)
		c.A11YRole = gg.AccessRoleMenuItem
		if r.option == nil {
			c.A11YCfg = gg.A11YCfg{A11YLabel: p.Label}
			c.Content = []gg.View{s.Icon(first(p.Icon, IconFilter), controlIcon, s.Muted), s.Text(s.Short(p.Label, SizeText, false, width-110), s.Colors.Text, SizeText, false), Gap()}
			if p.set() {
				c.Content = append(c.Content, s.Text(strconv.Itoa(len(p.Values)), s.Accent, SizeSmall, true))
			}
			c.Content = append(c.Content, s.Icon(IconRight, 14, s.Muted))
			c.OnMouseMove = func(ctx gg.EventCtx) {
				// on the way to the options beside it, the pointer may cross others
				if dx, dy := ctx.Event.MouseDX, ctx.Event.MouseDY; o.sub >= 0 && dx*dx > dy*dy {
					return
				}
				if o.sub != r.f {
					o.active = i
					o.beside(ctx.Window, r.f, -1)
					ctx.Window.InvalidateLayout()
				}
			}
			c.OnClick = func(ctx gg.EventCtx) {
				o.active = i
				if o.sub != r.f || o.child == nil {
					o.beside(ctx.Window, r.f, -1)
				}
				focusFilters(ctx.Window, o)
				ctx.Consume()
			}
			if r.f == o.sub && o.child != nil && !scroll {
				side = s.filterOptions(p, o, x, y+top+float32(i)*optionRow-4, width, ww, wh)
			}
			views = append(views, gg.Row(c))
			continue
		}
		on := slices.Contains(p.Values, r.option.Value)
		c.A11YCfg, c.Content = gg.A11YCfg{A11YLabel: p.Label + ": " + r.option.Label}, []gg.View{s.box(on)}
		if on {
			c.A11YState = gg.AccessStateSelected
		}
		room := width - 8 - 16 - 24
		if r.option.Color != (gg.Color{}) {
			c.Content, room = append(c.Content, Dot(r.option.Color)), room-16
		}
		if len(filters) > 1 {
			c.Content = append(c.Content, s.Text(p.Label+":", s.Muted, SizeText, false))
			room -= s.TextWidth(p.Label+":", SizeText, false) + 8
		}
		if scroll {
			room -= 10
		}
		c.Content = append(c.Content, s.Text(s.Short(r.option.Label, SizeText, false, room), s.Colors.Text, SizeText, false))
		c.OnClick = func(ctx gg.EventCtx) {
			o.active = i
			p.choose(ctx.Window, o.path, r.option.Value)
			focusFilters(ctx.Window, o)
			ctx.Consume()
		}
		views = append(views, gg.Row(c))
	}
	if len(rows) == 0 {
		text := "–"
		if len(filters) > 0 {
			text = first(filters[0].NoMatches, text)
		}
		views = append(views, gg.Row(Bare(gg.ContainerCfg{Height: optionRow, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 8), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(text, s.Muted, SizeText, false)}})))
	}
	list := Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.PadAll(4), Spacing: gg.NoSpacing, Content: views})
	if scroll {
		list.ID, list.Scrollable, list.ScrollMode, list.Sizing, list.Height = optionList, true, gg.ScrollVerticalOnly, gg.FillFixed, tall+8
		list.Padding, list.ScrollbarCfgY = gg.NewPadding(4, 14, 4, 4), s.Scrollbar()
	}
	content := []gg.View{gg.Column(list)}
	if searches(filters) {
		hint := first(filters[0].SearchText, "…")
		in := s.plain(Input{ID: searchID, Value: o.query, Placeholder: hint, Label: hint, Change: func(_ *gg.Window, v string) {
			o.query, o.sub, o.child, o.active = v, -1, nil, 0
			if v == "" {
				o.active = -1
			}
		}})
		in.OnKeyDown = func(ctx gg.EventCtx) { filterKeys(o.path, ctx) }
		in.OnEnter = func(ctx gg.EventCtx) { filterKeys(o.path, ctx) }
		content = []gg.View{gg.Row(Bare(gg.ContainerCfg{Height: searchRow - 1, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 12), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Icon(IconSearch, 16, s.Muted), s.centered(gg.Input(in))}})), s.Line(), content[0]}
	}
	out := []gg.View{gg.Column(s.floating(layerID, x, y, s.sheet(width, 0, content...)))}
	if side != nil {
		out = append(out, side)
	}
	return out
}

// besides is how far the options beside the filters have come.
const besides = "stage.popup:sub"

// beside shows the options of the filter f, active among them.
func (o *popup) beside(w *gg.Window, f, active int) {
	o.sub, o.child = f, &popup{path: o.path, active: active}
	Begin(w, besides)
}

// filterOptions are those of p, beside the filters at x with its entry at y.
func (s *Stage) filterOptions(p Picker, o *popup, x, y, width, ww, wh float32) gg.View {
	p.Search = false
	p.Pick = func(pick func(*gg.Window, []string)) func(*gg.Window, []string) {
		return func(w *gg.Window, vs []string) { pick(w, vs); focusFilters(w, o) }
	}(p.Pick)
	c := s.optionSheet(p, o.child, o.path, 200)
	at, from := x-c.Width-4, float32(5)
	if at < menuEdge {
		at, from = x+width+4, -5
	}
	if share := Move(s.W, besides, 1, Quick); share < 1 {
		// it comes out of the filters
		Fade(&c, share)
		c.Transform = gg.Translate(from*(1-share), 0)
	}
	tall := min(height(p.Options), listHeight) + 8
	return gg.Column(s.floating(subID, max(menuEdge, min(at, ww-menuEdge-c.Width)), max(menuEdge, min(y, wh-menuEdge-tall)), c))
}

// displayMenu is the open [Display].
func (s *Stage) displayMenu(o *popup, ww, wh float32) gg.View {
	d := o.display()
	inner := float32(displayWidth - 2*displayPad)
	tall := float32(2 * displayPad)
	var views []gg.View
	for i, p := range d.Sections {
		if i > 0 {
			views, tall = append(views, Outset(inner, displayPad, s.Line())), tall+1+2*12
		}
		var chips []gg.View
		rows, used := 1, float32(0)
		for _, x := range p.Options {
			chip, width := s.displayChip(p, x, o)
			if used > 0 && used+chipGap+width > inner {
				rows, used = rows+1, 0
			}
			if used > 0 {
				used += chipGap
			}
			used += width
			chips = append(chips, chip)
		}
		views = append(views, Column(inner, 8, s.Text(p.Label, s.Muted, SizeSmall, false), Flow(inner, chipGap, chips...)))
		tall += 16 + 8 + float32(rows)*(chipHeight+chipGap) - chipGap
	}
	if d.Reset != nil {
		views = append(views, Outset(inner, displayPad, s.Line()), s.Button(Button{ID: "reset", Label: d.ResetLabel, Kind: Link, FlushLeft: true, Icon: IconReload, Do: func(w *gg.Window) { d.Reset(w); w.SetFocus(o.path) }}))
		tall += 1 + 24 + 2*12
	}
	x, y := o.place(displayWidth, tall, ww, wh)
	c := s.sheet(displayWidth, displayPad, views...)
	c.Spacing = gg.SpacingPx(12)
	return gg.Column(s.floating(layerID, x, y, c))
}

func (s *Stage) displayChip(p Picker, x Option, o *popup) (gg.View, float32) {
	on := slices.Contains(p.Values, x.Value)
	width := s.TextWidth(x.Label, SizeSmall, on) + 20 + 1
	if x.Icon != "" {
		width += 14 + 5
	}
	id := ChoiceID(p.ID, x.Value)
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		c := gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, ClickOnEnter: true, Width: width, Height: chipHeight, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Padding: gg.NoPadding, Spacing: gg.SpacingPx(5),
			Color: gg.ColorTransparent, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(ButtonRadius), Hover: gg.HoverStyle{Color: s.Hover},
			A11YRole: gg.AccessRoleCheckbox, A11YCfg: gg.A11YCfg{A11YLabel: p.Label + ": " + x.Label},
			OnKeyDown: func(ctx gg.EventCtx) { escape(o.path, ctx) },
			OnClick:   func(ctx gg.EventCtx) { p.toggle(ctx.Window, x.Value); ctx.Consume() }}
		fg := s.Muted
		if on {
			c.Color, c.ColorBorder, c.A11YState = s.Selected, s.Accent, gg.AccessStateChecked
			c.Hover, fg = gg.HoverStyle{}, s.Accent
		}
		if Focused(w, w.EffID(id)) {
			s.Ring(&c)
		}
		c.Content = []gg.View{s.Text(x.Label, fg, SizeSmall, on)}
		if x.Icon != "" {
			c.Content = append(c.Content, s.Icon(x.Icon, 14, fg))
		}
		return gg.Row(c)
	}), width
}
