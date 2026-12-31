// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws drop-down lists, menus and the popups they open in, with
// mouse and keyboard handling.

package stage

import (
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// popups holds the one open list, menu or calendar of a window.
const popups = "stage.popup"

// popup is what an open list, menu or calendar remembers. path is the ID of
// the control it belongs to.
type popup struct {
	// from is the [Stage.MoreTool] that opened it for the control path
	from   string
	path   string
	active int
	// scrolls is set while the list is longer than the room for it
	scrolls bool
	// width and height are those of the window it was opened in
	width, height int
	query         string
	month         time.Time
	// items are those of a menu drawn over the window, at the spot
	items []Item
	spot  Spot
	// filters and display are what else opens there; sub is the filter
	// whose options, child, are shown beside the others, -1 for none
	filters func() []Picker
	display func() Display
	sub     int
	child   *popup
	// dates is a period being chosen
	dates *choosing
}

// IDs of what is over the window: the menu and what opens beside it.
const (
	layerID = "menu"
	subID   = "menu_sub"
)

// Spot is a part of the window a menu opens at.
type Spot struct{ X, Y, Width, Height float32 }

// SpotOf is where the control of ctx is.
func SpotOf(ctx gg.EventCtx) Spot {
	at := ctx.Layout.Shape
	return Spot{at.X, at.Y, at.Width, at.Height}
}

// Middle is the square size wide in the middle of at.
func (at Spot) Middle(size float32) Spot {
	return Spot{at.X + (at.Width-size)/2, at.Y + (at.Height-size)/2, size, size}
}

// SpotAt is where the pointer is; ctx is that of the control under it.
func SpotAt(ctx gg.EventCtx) Spot {
	at := ctx.Layout.Shape
	return Spot{X: at.X + ctx.Event.MouseX, Y: at.Y + ctx.Event.MouseY}
}

// unfolded is how far the open popup has come.
const unfolded = "stage.popup"

func openPopup(w *gg.Window, p popup) {
	p.width, p.height = w.WindowSize()
	gg.StateMap[string, *popup](w, popups, 1).Set(popups, &p)
	Begin(w, unfolded)
	w.SetFocus(p.path)
	w.InvalidateLayout()
}

// openAt is the open popup of the control path, nil if there is none. It
// closes once the focus went elsewhere or the window got another size.
func openAt(w *gg.Window, path string) *popup {
	m := gg.StateMapRead[string, *popup](w, popups)
	if m == nil {
		return nil
	}
	p, ok := m.Get(popups)
	if !ok || p.path != path {
		return nil
	}
	if width, height := w.WindowSize(); width != p.width || height != p.height {
		m.Delete(popups)
		return nil
	}
	if f := w.FocusID(); f != path && !strings.HasPrefix(f, path+":") && !strings.HasPrefix(f, layerID+":") {
		m.Delete(popups)
		return nil
	}
	return p
}

// PopupOpen reports whether a list, menu or calendar is open.
func PopupOpen(w *gg.Window) bool {
	m := gg.StateMapRead[string, *popup](w, popups)
	if m == nil {
		return false
	}
	p, ok := m.Get(popups)
	return ok && openAt(w, p.path) != nil
}

// ClosePopups closes an open list, menu or calendar. Whatever fills a window
// calls it for clicks beside all controls.
func ClosePopups(w *gg.Window) {
	if m := gg.StateMapRead[string, *popup](w, popups); m != nil {
		m.Delete(popups)
	}
	w.InvalidateLayout()
}

// sheet is a surface floating under its parent, in front of everything.
func (s *Stage) sheet(width, pad float32, views ...gg.View) gg.ContainerCfg {
	c := gg.ContainerCfg{Float: true, FloatAutoFlip: true, FloatAnchor: gg.FloatBottomLeft, FloatTieOff: gg.FloatTopLeft, FloatOffsetY: 4, Width: width, Sizing: gg.FixedFit,
		Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(MenuRadius), Shadow: &gg.BoxShadow{Color: gg.RGBA(0, 0, 0, 46), OffsetY: 6, BlurRadius: 20},
		Padding: gg.PadAll(pad), Spacing: gg.NoSpacing, Content: views,
		// nothing gets through to what is under it, nor does the wheel once
		// its list is at the end
		OnClick: func(ctx gg.EventCtx) { ctx.Consume() }, OnMouseDown: func(ctx gg.EventCtx) { ctx.Consume() }, OnMouseScroll: func(ctx gg.EventCtx) { ctx.Consume() }, OnHover: keepHover}
	Enter(&c, Move(s.W, unfolded, 1, Quick), -5, 1)
	return c
}

// keepHover ends the search for what the pointer is on: go-gui looks under any
// surface that has no OnHover, and would light up what lies there.
func keepHover(gg.EventCtx) {}

// openers are the paths of the controls that open something.
const openers = "stage.openers"

// opens notes that the control path opens something: a press on it goes
// through what another one has open.
func opens(w *gg.Window, path string) {
	gg.StateMap[string, bool](w, openers, 512).Set(path, true)
}

// onOpener tells whether the press of ctx, which is on what is over the
// window, is on a control that opens something, other than own.
func onOpener(ctx gg.EventCtx, own string) bool {
	m := gg.StateMapRead[string, bool](ctx.Window, openers)
	if m == nil {
		return false
	}
	root := ctx.Layout
	for root.Parent != nil {
		root = root.Parent
	}
	x, y := ctx.Layout.Shape.X+ctx.Event.MouseX, ctx.Layout.Shape.Y+ctx.Event.MouseY
	_, on := root.FindLayout(func(l gg.Layout) bool {
		at := l.Shape
		if at == nil || at.ID == "" || at.ID == own || x < at.X || y < at.Y || x > at.X+at.Width || y > at.Y+at.Height {
			return false
		}
		opener, _ := m.Get(at.ID)
		return opener
	})
	return on
}

// shield is under what opened below a control and over all else: a press
// beside the list of the control path only closes it, the wheel closes it and
// scrolls on. The right button goes through, to open another menu, and so
// does a press on another control that opens something.
func shield(w *gg.Window, path string) gg.View {
	width, height := w.WindowSize()
	// around its control, wherever that is
	return gg.Row(Bare(gg.ContainerCfg{Float: true, FloatAnchor: gg.FloatMiddleCenter, FloatTieOff: gg.FloatMiddleCenter, Width: 3 * float32(width), Height: 3 * float32(height), Sizing: gg.FixedFixed, Radius: gg.NoRadius, OnHover: keepHover,
		OnMouseDown: func(ctx gg.EventCtx) {
			ClosePopups(ctx.Window)
			if ctx.Event.MouseButton != gg.MouseRight && !onOpener(ctx, path) {
				ctx.Consume()
			}
		},
		OnMouseScroll: func(ctx gg.EventCtx) { ClosePopups(ctx.Window) }}))
}

// Picker is a field that chooses from a list, one or, with Many, any number
// of its options.
type Picker struct {
	ID string
	// Label names it for a screen reader, Prefix is shown before the value,
	// "Tag:", as filters do.
	Label, Prefix string
	// Empty is shown while nothing is chosen, Face whatever is.
	Empty   string
	Face    string
	Icon    string
	Options []Option
	Values  []string
	// Many keeps the list open and shows checkboxes, Search has a field to
	// narrow the options down.
	Many, Search bool
	// Width is the field's width; 0 fits the text.
	Width    float32
	Bad      bool
	Disabled bool
	// SearchText is in the empty search field, NoMatches instead of the
	// options if it finds none.
	SearchText, NoMatches string
	// Other is the option for what was typed in the search and is none of the
	// Options, if that can be chosen.
	Other func(typed string) (Option, bool)
	// Pick gets the new values, in the order of the options.
	Pick func(w *gg.Window, values []string)
}

const (
	optionList  = "list"
	searchID    = "search"
	optionRow   = 32
	optionTall  = 48
	listHeight  = 8*optionRow + 4
	mostFitting = 280
)

// OptionID is the ID of the i-th option of an open [Picker], counting those
// its search leaves.
func OptionID(i int) string { return "option_" + strconv.Itoa(i) }

// set tells whether p has a value other than "".
func (p Picker) set() bool { return len(p.Values) > 0 && (len(p.Values) > 1 || p.Values[0] != "") }

// matching are the options query leaves.
func (p Picker) matching(query string) []Option {
	if query == "" {
		return p.Options
	}
	var out []Option
	for _, o := range p.Options {
		if strings.Contains(strings.ToLower(o.Label+" "+o.Hint), strings.ToLower(query)) {
			out = append(out, o)
		}
	}
	if p.Other != nil {
		if o, ok := p.Other(query); ok {
			out = append(out, o)
		}
	}
	return out
}

func (p Picker) choose(w *gg.Window, path, value string) {
	if !p.Many {
		ClosePopups(w)
		w.SetFocus(path)
		p.Pick(w, []string{value})
		return
	}
	p.toggle(w, value)
}

// toggle picks value or, of many, adds or removes it.
func (p Picker) toggle(w *gg.Window, value string) {
	if !p.Many {
		p.Pick(w, []string{value})
		return
	}
	var out []string
	for _, o := range p.Options {
		if slices.Contains(p.Values, o.Value) != (o.Value == value) {
			out = append(out, o.Value)
		}
	}
	p.Pick(w, out)
}

func (p Picker) open(ctx gg.EventCtx, path string) {
	w, first := ctx.Window, 0
	for i, o := range p.Options {
		if !p.Many && slices.Contains(p.Values, o.Value) {
			first = i
		}
	}
	openPopup(w, popup{path: path, active: first, spot: SpotOf(ctx)})
	// what is chosen is in sight, whatever was scrolled to before
	w.ScrollVerticalTo(path+":"+optionList, min(0, listHeight/2-height(p.Options[:first])))
	if p.Search {
		w.SetFocus(path + ":" + searchID)
	}
}

// keys moves through the open list, or opens it.
func (p Picker) keys(path string) func(gg.EventCtx) {
	return func(ctx gg.EventCtx) {
		w, k := ctx.Window, ctx.Event.KeyCode
		o := openAt(w, path)
		if o == nil {
			if k == gg.KeyDown || k == gg.KeyUp || k == gg.KeyEnter || k == gg.KeySpace {
				p.open(ctx, path)
				ctx.Consume()
			}
			return
		}
		options := p.matching(o.query)
		last := len(options) - 1
		switch {
		case k == gg.KeyEscape:
			ClosePopups(w)
			w.SetFocus(path)
		case k == gg.KeyDown && len(options) > 0:
			o.active = (o.active + 1) % len(options)
		case k == gg.KeyUp && len(options) > 0:
			o.active = (o.active + len(options) - 1) % len(options)
		case k == gg.KeyPageDown && last >= 0:
			o.active = min(o.active+pageRows, last)
		case k == gg.KeyPageUp && last >= 0:
			o.active = max(o.active-pageRows, 0)
		case k == gg.KeyHome && !p.Search:
			o.active = 0
		case k == gg.KeyEnd && !p.Search && last >= 0:
			o.active = last
		case !p.Search && k >= gg.KeyA && k <= gg.KeyZ && ctx.Event.Modifiers == 0:
			// the next option that starts with the letter
			for i := range options {
				j := (o.active + 1 + i) % len(options)
				if strings.HasPrefix(strings.ToLower(options[j].Label), string(rune('a'+int(k-gg.KeyA)))) {
					o.active = j
					break
				}
			}
		case (k == gg.KeyEnter || k == gg.KeySpace && !p.Search) && o.active < len(options):
			p.choose(w, path, options[o.active].Value)
		default:
			return
		}
		if o.scrolls {
			w.ScrollToView(path + ":" + optionList + ":" + OptionID(o.active))
		}
		ctx.Consume()
	}
}

func height(options []Option) (h float32) {
	for _, o := range options {
		if o.Hint != "" {
			h += optionTall
		} else {
			h += optionRow
		}
	}
	return h
}

// value is what the field shows: the chosen labels and their colors.
func (p Picker) value() (text string, colors []gg.Color, icon string) {
	if p.Face != "" {
		return p.Face, nil, ""
	}
	var names []string
	for _, o := range p.Options {
		if slices.Contains(p.Values, o.Value) {
			names = append(names, o.Label)
			icon = o.Icon
			if o.Color != (gg.Color{}) && len(colors) < 3 {
				colors = append(colors, o.Color)
			}
		}
	}
	if len(names) == 0 {
		return p.Empty, nil, ""
	}
	text = strings.Join(names[:min(2, len(names))], ", ")
	if len(names) > 2 {
		text += " +" + strconv.Itoa(len(names)-2)
	}
	if len(names) > 1 {
		icon = ""
	}
	return text, colors, icon
}

// Picker draws p.
func (s *Stage) Picker(p Picker) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		path := w.EffID(p.ID)
		if !p.Disabled {
			opens(w, path)
		}
		o := openAt(w, path)
		if o == nil && w.FocusID() == path+":"+searchID {
			w.SetFocus(path)
		}
		text, colors, icon := p.value()
		icon = first(icon, p.Icon)
		filter, on := p.Prefix != "", p.set() && p.Face == ""
		fg, bold := s.Colors.Text, on && (filter || p.Many)
		if p.Disabled || !on && !filter && !p.Many && p.Face == "" {
			fg = s.Muted
		}
		// what stands beside the value
		beside := float32(20 + 16 + 8)
		var before []gg.View
		if icon != "" {
			c := s.Muted
			if on && filter {
				c = s.Accent
			}
			before, beside = append(before, s.Icon(icon, controlIcon, c)), beside+controlIcon+8
		}
		if n := float32(len(colors)); n > 0 {
			dots := make([]gg.View, len(colors))
			for i, c := range colors {
				dots[i] = Dot(c)
			}
			before, beside = append(before, Row(0, 4, dots...)), beside+n*12+4
		}
		named := p.Prefix + ":"
		prefix := s.TextWidth(named, SizeText, false)
		if filter {
			beside += prefix + 5
		}
		width := p.Width
		if width == 0 {
			width = min(mostFitting, beside+s.TextWidth(text, SizeText, bold)+2)
		}
		label := s.Text(s.Short(text, SizeText, bold, width-beside), fg, SizeText, bold)
		if filter {
			label = Row(0, 5, s.Text(named, s.Muted, SizeText, false), label)
		}
		c := s.field(o != nil || Focused(w, path), w.IsHovered(path), p.Bad, p.Disabled)
		c.ID, c.Width, c.Sizing, c.Padding = p.ID, width, gg.FixedFixed, gg.PadVH(0, 10)
		c.A11YRole, c.A11YCfg = gg.AccessRoleComboBox, gg.A11YCfg{A11YLabel: strings.TrimSpace(first(p.Label, p.Prefix) + " " + text)}
		c.Content = append(before, label, Gap(), s.Icon(IconDown, 16, s.Muted))
		if c.SizeBorder.Or(0) < 2 && !p.Bad && !p.Disabled {
			if on && filter {
				c.Color, c.ColorBorder = s.Selected, s.Accent
			}
		}
		if !p.Disabled {
			c.Focusable, c.OnKeyDown = true, p.keys(path)
			c.OnClick = func(ctx gg.EventCtx) {
				if openAt(ctx.Window, path) != nil {
					ClosePopups(ctx.Window)
				} else {
					p.open(ctx, path)
				}
				ctx.Consume()
			}
		}
		if o != nil {
			c.Content = append(c.Content, shield(w, path), s.options(p, o, path, width))
		}
		return gg.Row(thick(c))
	})
}

func first(texts ...string) string {
	for _, t := range texts {
		if t != "" {
			return t
		}
	}
	return ""
}

// pageRows are the options Page Up and Page Down go past.
const pageRows = 6

func (s *Stage) options(p Picker, o *popup, path string, width float32) gg.View {
	return gg.Column(s.optionSheet(p, o, path, width))
}

// optionSheet is the open list; without an active option none is marked.
func (s *Stage) optionSheet(p Picker, o *popup, path string, width float32) gg.ContainerCfg {
	options := p.matching(o.query)
	o.active = max(-1, min(o.active, len(options)-1))
	marks, dots, icons := false, false, false
	for _, x := range p.Options {
		dots, icons = dots || x.Color != (gg.Color{}), icons || x.Icon != ""
		need := s.TextWidth(first(x.Label, x.Hint), SizeText, true) + 60 + s.TextWidth(x.Note, SizeSmall, false)
		if x.Hint != "" {
			need = max(need, s.TextWidth(x.Hint, SizeSmall, false)+60)
		}
		width = max(width, min(340, need+24))
	}
	marks = p.Many
	// the room for the list under its control or, if that is more, above it
	most, at := float32(listHeight), o.spot
	ww, wh := s.W.WindowSize()
	extra := float32(8 + 1)
	if p.Search {
		extra += searchRow
	}
	below, above := float32(wh)-menuEdge-4-at.Y-at.Height, at.Y-4-menuEdge
	own := at.Height > 0
	up := own && below < min(height(options), most)+extra && above > below
	if own {
		width = min(width, float32(ww)-2*menuEdge)
		most = max(3*optionRow, min(most, max(below, above)-extra))
	}
	o.scrolls = height(options) > most
	var rows []gg.View
	for i, x := range options {
		on := slices.Contains(p.Values, x.Value)
		tall := float32(optionRow)
		var views []gg.View
		inner := width - 8 - 16 - 14
		if marks {
			views, inner = append(views, s.box(on)), inner-24
		}
		if icons {
			v := Cell(controlIcon, Column(0, 0))
			if x.Icon != "" {
				v = s.Icon(x.Icon, controlIcon, s.Muted)
			}
			views, inner = append(views, v), inner-controlIcon-8
		} else if dots {
			c := x.Color
			if c == (gg.Color{}) {
				c = gg.ColorTransparent
			}
			views, inner = append(views, Dot(c)), inner-16
		}
		if x.Note != "" {
			inner -= s.TextWidth(x.Note, SizeSmall, false) + 8
		}
		if !marks {
			inner -= 24
		}
		bold := on && !marks
		label := s.Text(s.Short(x.Label, SizeText, bold, inner), s.Colors.Text, SizeText, bold)
		if x.Hint != "" {
			tall = optionTall
			label = Column(0, 2, label, s.Text(s.Short(x.Hint, SizeSmall, false, inner), s.Muted, SizeSmall, false))
		}
		views = append(views, label, Gap())
		if x.Note != "" {
			views = append(views, s.Text(x.Note, s.Muted, SizeSmall, false))
		}
		if bold {
			views = append(views, s.Icon(IconCheck, 16, s.Accent))
		}
		c := s.option(OptionID(i), tall, i == o.active, views...)
		c.A11YRole, c.A11YCfg = gg.AccessRoleListItem, gg.A11YCfg{A11YLabel: x.Label}
		if on {
			c.A11YState = gg.AccessStateSelected
		}
		if own {
			// pointer and keys share one mark
			c.Hover = gg.HoverStyle{}
			c.OnMouseMove = func(ctx gg.EventCtx) {
				if o.active != i {
					o.active = i
					ctx.Window.InvalidateLayout()
				}
			}
		}
		c.OnClick = func(ctx gg.EventCtx) {
			if o.active >= 0 {
				o.active = i
			}
			p.choose(ctx.Window, path, x.Value)
			ctx.Consume()
		}
		rows = append(rows, gg.Row(c))
	}
	if len(options) == 0 {
		rows = append(rows, gg.Row(Bare(gg.ContainerCfg{Height: 40, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 8), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(first(p.NoMatches, "–"), s.Muted, SizeText, false)}})))
	}
	list := Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.PadAll(4), Spacing: gg.NoSpacing, Content: rows})
	if o.scrolls {
		list.ID, list.Scrollable, list.ScrollMode, list.Sizing, list.Height = optionList, true, gg.ScrollVerticalOnly, gg.FillFixed, most+8
		list.Padding, list.ScrollbarCfgY = gg.NewPadding(4, 14, 4, 4), s.Scrollbar()
	}
	views := []gg.View{gg.Column(list)}
	if p.Search {
		in := s.plain(Input{ID: searchID, Value: o.query, Placeholder: first(p.SearchText, "…"), Label: p.Label, Change: func(w *gg.Window, v string) {
			o.query, o.active = v, 0
			if o.scrolls {
				w.ScrollVerticalTo(path+":"+optionList, 0)
			}
		}})
		in.OnKeyDown = p.keys(path)
		in.OnEnter = func(ctx gg.EventCtx) {
			if left := p.matching(o.query); o.active < len(left) {
				p.choose(ctx.Window, path, left[o.active].Value)
			}
			ctx.Consume()
		}
		views = []gg.View{gg.Row(Bare(gg.ContainerCfg{Height: 36, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 12), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Icon(IconSearch, 16, s.Muted), s.centered(gg.Input(in))}})), s.Line(), views[0]}
	}
	c := s.sheet(width, 0, views...)
	if own {
		c.FloatAutoFlip = false
		if at.X+width > float32(ww)-menuEdge {
			// it ends with its control, not at the edge of the window
			c.FloatOffsetX = max(menuEdge-at.X, min(at.Width-width, float32(ww)-menuEdge-width-at.X))
		}
		if up {
			c.FloatAnchor, c.FloatTieOff, c.FloatOffsetY = gg.FloatTopLeft, gg.FloatBottomLeft, -4
		}
	}
	return c
}

// option is a row of a list or menu.
func (s *Stage) option(id string, tall float32, active bool, views ...gg.View) gg.ContainerCfg {
	c := Bare(gg.ContainerCfg{ID: id, Height: tall, Sizing: gg.FillFixed, Hover: gg.HoverStyle{Color: s.Hover}, Radius: gg.RadiusPx(ItemRadius), Padding: gg.PadVH(0, 8), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: views})
	if active {
		c.Color = s.Hover
	}
	return c
}

// Item is an entry of a menu; a nil Do disables it.
type Item struct {
	ID, Icon, Label string
	// Note is at the right end, such as a shortcut.
	Note string
	// Danger marks what cannot be undone, Line has a line above it.
	Danger, Line bool
	// Head is no entry but names the ones below it, On marks the one in use.
	Head, On bool
	Do       func(*gg.Window)
}

// MenuWidth is the width of a menu of items.
func (s *Stage) MenuWidth(items []Item) float32 {
	width := float32(180)
	for _, it := range items {
		if it.Head {
			width = max(width, s.TextWidth(it.Label, SizeSmall, false)+24)
			continue
		}
		end := s.TextWidth(it.Note, SizeSmall, false)
		if it.On {
			end = controlIcon
		}
		width = max(width, s.TextWidth(it.Label, SizeText, false)+end+controlIcon+24+8+24)
	}
	return width
}

// menuPad is the room around the entries of a menu; its lines go through it.
const menuPad = 4

// headRow is the height of a name in a menu, close to what it names.
const headRow = 26

// menuWidth is that of the menu o: under or over a wide control, such as a
// [Stage.Switcher], it is as wide as that.
func (s *Stage) menuWidth(o *popup) float32 {
	width := s.MenuWidth(o.items)
	if at := o.spot; at.Height > 0 && at.Width <= 280 {
		width = max(width, at.Width)
	}
	return width
}

func (s *Stage) menu(items []Item, o *popup) gg.ContainerCfg {
	width := s.menuWidth(o)
	var rows []gg.View
	for i, it := range items {
		if it.Line && i > 0 {
			rows = append(rows, gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NewPadding(4, -menuPad, 4, -menuPad), Content: []gg.View{s.Line()}})))
		}
		if it.Head {
			rows = append(rows, gg.Row(Bare(gg.ContainerCfg{ID: it.ID, Height: headRow, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 8), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(it.Label, s.Muted, SizeSmall, false)}})))
			continue
		}
		fg, ic := s.Colors.Text, s.Muted
		if it.Danger {
			fg, ic = s.Bad, s.Bad
		}
		end := s.Text(it.Note, s.Muted, SizeSmall, false)
		if it.On {
			ic, end = s.Accent, s.Icon(IconCheck, controlIcon, s.Accent)
		}
		c := s.option(it.ID, optionRow, i == o.active, s.Icon(first(it.Icon, IconRight), controlIcon, ic), s.Text(it.Label, fg, SizeText, false), Gap(), end)
		c.A11YRole, c.A11YCfg = gg.AccessRoleMenuItem, gg.A11YCfg{A11YLabel: it.Label}
		if it.On {
			c.A11YState = gg.AccessStateChecked
		}
		if it.Do == nil {
			c.Opacity, c.Disabled, c.Hover = gg.Some[float32](.45), true, gg.HoverStyle{}
		} else {
			c.OnClick = func(ctx gg.EventCtx) { ClosePopups(ctx.Window); it.Do(ctx.Window); ctx.Consume() }
		}
		rows = append(rows, gg.Row(c))
	}
	return s.sheet(width, menuPad, rows...)
}

// menuKeys moves through the open menu of path; it reports whether it used
// the key.
func menuKeys(path string, items []Item, ctx gg.EventCtx) bool {
	w, o := ctx.Window, openAt(ctx.Window, path)
	if o == nil {
		return false
	}
	step := func(d int) {
		for range items {
			o.active = (o.active + d + len(items)) % len(items)
			if items[o.active].Do != nil {
				return
			}
		}
	}
	switch ctx.Event.KeyCode {
	case gg.KeyEscape:
		ClosePopups(w)
	case gg.KeyDown:
		step(1)
	case gg.KeyUp:
		step(-1)
	case gg.KeyEnter, gg.KeySpace:
		if o.active >= 0 && o.active < len(items) && items[o.active].Do != nil {
			ClosePopups(w)
			items[o.active].Do(w)
		}
	default:
		return false
	}
	ctx.Consume()
	return true
}

// MenuButton is b with a menu of items under it; b.Do is not used.
func (s *Stage) MenuButton(b Button, items []Item) gg.View {
	b.items = items
	b.Do = func(*gg.Window) {}
	return s.Button(b)
}

// OpenMenu opens a menu of items at a spot, for the control path, whose keys
// [MenuKeys] has first. [WithMenu] draws it.
func OpenMenu(w *gg.Window, path string, at Spot, items []Item) {
	if o := openAt(w, path); o != nil && o.spot == at {
		// its button was pressed again
		ClosePopups(w)
		return
	}
	if len(items) > 0 {
		openPopup(w, popup{path: path, active: -1, spot: at, items: items})
	}
}

// MenuOpen reports whether the control path has its menu open.
func MenuOpen(w *gg.Window, path string) bool { return openAt(w, path) != nil }

// MenuFrom reports whether the open menu of path is from a [Stage.MoreTool]: that
// shows then where it belongs, and what the menu is for needs no look of its own.
func MenuFrom(w *gg.Window, path string) bool {
	o := openAt(w, path)
	return o != nil && o.from != ""
}

// openFrom is the popup the tool from opened, nil if it has none open.
func openFrom(w *gg.Window, from string) *popup {
	if m := gg.StateMapRead[string, *popup](w, popups); m != nil {
		if o, ok := m.Get(popups); ok && o.from == from {
			return openAt(w, o.path)
		}
	}
	return nil
}

// MenuKeys lets the open menu of path have a key first.
func MenuKeys(path string, ctx gg.EventCtx) bool {
	o := openAt(ctx.Window, path)
	return o != nil && menuKeys(path, o.items, ctx)
}

// menuEdge is what stays free between a menu and the edges of the window.
const menuEdge = 8

// WithMenu is the window's content v, under the menu that is open. It is
// where there is room for all of it, whatever its control is in.
func WithMenu(w *gg.Window, v gg.View) gg.View {
	v = Pointed(w, v)
	m := gg.StateMapRead[string, *popup](w, popups)
	if m == nil {
		return v
	}
	o, ok := m.Get(popups)
	if !ok || len(o.items) == 0 && o.filters == nil && o.display == nil && o.dates == nil || openAt(w, o.path) == nil {
		return v
	}
	// drawn last, when all it is over has its state
	layer := gg.ViewFunc(func(w *gg.Window) gg.View {
		s := New(w)
		width, height := w.WindowSize()
		ww, wh := float32(width), float32(height)
		var views []gg.View
		switch {
		case o.filters != nil:
			views = s.filterMenu(o, ww, wh)
		case o.display != nil:
			views = []gg.View{s.displayMenu(o, ww, wh)}
		case o.dates != nil:
			views = []gg.View{s.periodMenu(o, ww, wh)}
		default:
			x, y := o.place(s.menuWidth(o), menuHeight(o.items), ww, wh)
			views = []gg.View{gg.Column(s.floating(layerID, x, y, s.menu(o.items, o)))}
		}
		// like the shield of a list: a press beside it only closes it, the
		// wheel closes it and scrolls on; its own button closes it with the
		// click, the right button opens another menu, and another control
		// what it has
		shut := func(ctx gg.EventCtx) {
			if e, at := ctx.Event, o.spot; at.Height == 0 || e.MouseX < at.X || e.MouseY < at.Y || e.MouseX > at.X+at.Width || e.MouseY > at.Y+at.Height {
				ClosePopups(ctx.Window)
				if e.Type == gg.EventMouseDown && e.MouseButton != gg.MouseRight && !onOpener(ctx, o.path) {
					ctx.Consume()
				}
			}
		}
		return gg.Row(Bare(gg.ContainerCfg{Float: true, FloatAnchor: gg.FloatTopLeft, FloatTieOff: gg.FloatTopLeft, Width: ww, Height: wh, Sizing: gg.FixedFixed, Radius: gg.NoRadius,
			OnMouseDown: shut, OnMouseScroll: shut, OnHover: keepHover, Content: views}))
	})
	return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{v, layer}}))
}

// floating places c at x, y in the window and keeps the presses on it.
func (s *Stage) floating(id string, x, y float32, c gg.ContainerCfg) gg.ContainerCfg {
	c.ID, c.FloatAutoFlip, c.FloatAnchor, c.FloatOffsetX, c.FloatOffsetY = id, false, gg.FloatTopLeft, x, y
	return c
}

// place is where a menu goes in a window: under its control and in line with
// its right end, or with its corner at the pointer; else over it, or as low
// as it fits.
func (o *popup) place(width, height, ww, wh float32) (x, y float32) {
	at := o.spot
	x, y = at.X, at.Y
	if at.Height > 0 {
		x, y = at.X+at.Width-width, at.Y+at.Height+4
		if over := at.Y - 4 - height; y+height > wh-menuEdge && over >= menuEdge {
			y = over
		}
	}
	return max(menuEdge, min(x, ww-menuEdge-width)), max(menuEdge, min(y, wh-menuEdge-height))
}

// menuHeight is that of a menu of items, with its lines and borders.
func menuHeight(items []Item) float32 {
	h := float32(len(items))*optionRow + 9
	for i, it := range items {
		if it.Line && i > 0 {
			h += 9
		}
		if it.Head {
			h -= optionRow - headRow
		}
	}
	return h
}
