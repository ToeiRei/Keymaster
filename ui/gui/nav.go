// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"cmp"
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

const (
	navID    = "nav"
	navWidth = 220
	// narrowNav shows only icons, in windows up to narrowWindow
	narrowNav, narrowWindow = 56, 960
)

// navItemID is the ID of the navigation entry id.
func navItemID(id string) string { return "nav_" + id }

// navSize is the width of the navigation in the window w.
func navSize(w *gg.Window) float32 {
	if ww, _ := w.WindowSize(); ww <= narrowWindow {
		return narrowNav
	}
	return navWidth
}

// navView is one control: the arrow keys move its cursor, Enter and Space
// show the entry under it.
func navView(w *gg.Window) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		a, s, width := gg.State[app](w), stage.New(w), navSize(w)
		full := width == navWidth
		focused := w.IsFocus(navID)
		if !focused {
			a.cursor = a.page
		}
		logo := []gg.View{stage.Cell(20, s.Icon(stage.IconKey, 18, s.Accent))}
		if !full {
			logo[0] = s.Hint("nav_version", "Keymaster "+buildvars.Version, stage.Cell(28, s.Icon(stage.IconKey, 18, s.Accent)))
		} else {
			logo = append(logo, stage.Column(0, 0, s.Text("Keymaster", s.Colors.Text, 16, true), s.Text(buildvars.Version, s.Muted, stage.SizeSmall, false)))
		}
		views := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Height: 36, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 8), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: logo}))}
		// beside the entries; the lines between the groups go from edge to edge
		pad := float32(10)
		if !full {
			pad = 6
		}
		group := "-"
		var entries []gg.View
		// where the entries begin, for the mark behind the current one
		at, high, tops := float32(-1), float32(0), []float32(nil)
		for _, p := range a.nav() {
			if p.group != group {
				group = p.group
				switch {
				case full && group != "":
					entries = append(entries, gg.Row(stage.Bare(gg.ContainerCfg{Height: 32, Sizing: gg.FillFixed, Padding: gg.NewPadding(12, pad+14, 4, pad+14), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(tr(group), s.Muted, stage.SizeSmall, false)}})))
					high += 32
				case group != "":
					entries = append(entries, gg.Column(stage.Bare(gg.ContainerCfg{Height: 17, Sizing: gg.FillFixed, Padding: gg.PadVH(8, 0), Content: []gg.View{s.Line()}})))
					high += 17
				}
			}
			if a.page == p.id {
				at = float32(len(tops))
			}
			tops = append(tops, high)
			high += navEntryHeight
			entries = append(entries, gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.PadVH(0, pad+2), Content: []gg.View{
				a.navEntry(s, p, full, stage.Focused(w, navID) && a.cursor == p.id)}})))
		}
		var mark []gg.View
		if at >= 0 {
			// it glides to the page that is opened
			y, _ := stage.Between(append(tops, high), stage.Move(w, navID+":mark", at, stage.Swift))
			mark = []gg.View{stage.At(pad+2, y, gg.Row(stage.Bare(gg.ContainerCfg{Width: width - 2*(pad+2), Height: navEntryHeight, Sizing: gg.FixedFixed, Color: s.Selected, Radius: gg.RadiusPx(6)})))}
		}
		views = []gg.View{
			gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.PadVH(0, pad), Content: views})),
			gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFill, Padding: gg.NewPadding(22, 0, 0, 0), Content: []gg.View{a.navScroll(s, width, high, append(mark, stage.At(0, 0, stage.Column(width, 0, entries...))))}})),
			s.Line(), a.navFoot(s, width, full)}
		return gg.Column(stage.Bare(gg.ContainerCfg{ID: navID, Focusable: true, Width: width, Sizing: gg.FixedFill, Color: s.Side, Radius: gg.NoRadius, Padding: gg.NewPadding(24, 0, 0, 0), Spacing: gg.NoSpacing,
			A11YRole: gg.AccessRoleList, A11YCfg: gg.A11YCfg{A11YLabel: tr("menu.window_title")}, OnKeyDown: a.navKeys, Content: views}))
	})
}

// navEntryHeight is how high an entry is.
const navEntryHeight = 32

func (a *app) navEntry(s *stage.Stage, p page, full, under bool) gg.View {
	fg, on := s.Colors.Text, a.page == p.id
	c := gg.ContainerCfg{ID: navItemID(p.id), Height: navEntryHeight, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 12), Spacing: gg.SpacingPx(10), VAlign: gg.VAlignMiddle, Color: gg.ColorTransparent, SizeBorder: gg.NoBorder, Radius: gg.RadiusPx(6), Hover: gg.HoverStyle{Color: s.Track},
		A11YRole: gg.AccessRoleListItem, A11YCfg: gg.A11YCfg{A11YLabel: p.name()},
		OnClick: func(ctx gg.EventCtx) {
			a.cursor = p.id
			a.show(ctx.Window, p.id)
			ctx.Consume()
		}}
	if on {
		c.Hover, c.A11YState = gg.HoverStyle{}, gg.AccessStateSelected
		fg = s.Accent
	}
	if under {
		s.Ring(&c)
	}
	icon := s.Icon(p.icon, 18, fg)
	if !full {
		c.Padding, c.HAlign, c.Width, c.Sizing = gg.NoPadding, gg.HAlignCenter, narrowNav-16, gg.FixedFixed
		c.Content = []gg.View{icon}
		return gg.WithTooltip(s.W, gg.WithTooltipCfg{ID: c.ID + "_tip", Text: p.name(), Delay: stage.HintDelay, Anchor: gg.Some(gg.FloatMiddleRight), TieOff: gg.Some(gg.FloatMiddleLeft), Content: []gg.View{gg.Row(c)}})
	}
	c.Content = []gg.View{icon, s.Text(p.name(), fg, stage.SizeText, on)}
	return gg.Row(c)
}

// navScroll is the list of the pages. Its scrollbar is in the space beside
// the entries, not over them.
func (a *app) navScroll(s *stage.Stage, width, high float32, content []gg.View) gg.View {
	return gg.Column(stage.Bare(gg.ContainerCfg{ID: "nav_scroll", Scrollable: true, ScrollMode: gg.ScrollVerticalOnly, ScrollbarCfgY: s.Scrollbar(),
		Width: width, Sizing: gg.FixedFill, Padding: gg.PadVH(2, 0), Spacing: gg.NoSpacing,
		Content: []gg.View{gg.Canvas(stage.Bare(gg.ContainerCfg{Width: width, Height: high, Sizing: gg.FixedFixed, Content: content}))}}))
}

// NavDatabaseID is the ID of the foot of the navigation.
const NavDatabaseID = "nav_connection"

// databaseNames are the types of databases as one writes them.
var databaseNames = map[string]string{"sqlite": "SQLite", "postgres": "PostgreSQL", "mysql": "MySQL"}

// navFoot tells which database one works on, and leads to it.
func (a *app) navFoot(s *stage.Stage, width float32, full bool) gg.View {
	const side, tile = 8, 32
	pad := float32(8)
	if !full {
		// a row as wide as its symbol
		pad = (width - tile - 2*side) / 2
	}
	kind := cmp.Or(databaseNames[a.opts.Database], a.opts.Database, tr("gui.connected"))
	name := cmp.Or(a.opts.Profile, tr("menu.database"))
	row := width - 2*pad
	content := []gg.View{s.Tile(stage.IconData, tile, s.Accent, s.Selected)}
	if full {
		text := row - 2*side - tile - 2*12 - 16
		content = append(content, stage.Column(text, 2,
			s.Text(s.Short(name, stage.SizeText, true, text), s.Colors.Text, stage.SizeText, true),
			stage.Row(text, 6, stage.Dot(s.Good), s.Text(s.Short(kind, stage.SizeSmall, false, text-14), s.Muted, stage.SizeSmall, false))),
			s.Icon(stage.IconRight, 16, s.Muted))
	}
	open := func(w *gg.Window) { a.cursor = "database"; a.show(w, "database") }
	button := s.RowButton(NavDatabaseID, tr("menu.database")+": "+name+", "+kind, row, 48, false, open, content...)
	if !full {
		button = s.Hint(NavDatabaseID+"_tip", name+"\n"+kind, button)
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadVH(8, pad), Content: []gg.View{button}}))
}

func (a *app) navKeys(ctx gg.EventCtx) {
	nav := a.nav()
	i := slices.IndexFunc(nav, func(p page) bool { return p.id == a.cursor })
	switch ctx.Event.KeyCode {
	case gg.KeyDown:
		i = min(i+1, len(nav)-1)
	case gg.KeyUp:
		i = max(i-1, 0)
	case gg.KeyHome:
		i = 0
	case gg.KeyEnd:
		i = len(nav) - 1
	case gg.KeyEnter, gg.KeySpace:
		a.show(ctx.Window, a.cursor)
	default:
		return
	}
	a.cursor = nav[max(i, 0)].id
	ctx.Consume()
}

func pageView(w *gg.Window) gg.View {
	a := gg.State[app](w)
	ww, _ := w.WindowSize()
	room := float32(ww) - navSize(w) - 2*kit.Margin
	return kit.Within(w, room, func() gg.View {
		title := a.page
		for _, p := range a.nav() {
			if p.id == a.page {
				title = p.name()
			}
		}
		body := kit.Muted(tr("gui.pending"))
		var head gg.View
		if p := a.pages[a.page]; p != nil {
			a.seen[a.page] = true
			body = p.View(w)
			var actions []gg.View
			if h, ok := p.(kit.Headed); ok {
				actions = h.Actions(w)
			}
			subtitle := ""
			if t, ok := p.(kit.Subtitled); ok {
				subtitle = t.Subtitle()
			}
			head = kit.HeaderWith(title, subtitle, actions...)
			if b, ok := p.(kit.Backed); ok {
				if h := b.Header(w); h != nil {
					head = h
				}
			}
		} else {
			head = kit.Header(title)
		}
		// not as wide as the body, which has its scrollbar beside the room
		head = gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Content: []gg.View{head}}))
		return gg.Column(gg.ContainerCfg{
			ID:         pageID,
			Sizing:     gg.FillFill,
			SizeBorder: gg.NoBorder,
			Padding:    gg.PadAll(kit.Margin),
			Spacing:    gg.SpacingPx(20),
			Content:    []gg.View{head, body},
		})
	})
}
