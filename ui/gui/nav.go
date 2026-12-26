// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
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
			logo[0] = stage.Cell(28, s.Icon(stage.IconKey, 18, s.Accent))
		} else {
			logo = append(logo, s.Text("Keymaster", s.Colors.Text, 16, true))
		}
		views := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Height: 32, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 8), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: logo}))}
		group := "-"
		var entries []gg.View
		for _, p := range a.nav() {
			if p.group != group {
				group = p.group
				switch {
				case full && group != "":
					entries = append(entries, gg.Row(stage.Bare(gg.ContainerCfg{Height: 32, Sizing: gg.FillFixed, Padding: gg.NewPadding(12, 12, 4, 12), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(tr(group), s.Muted, stage.SizeSmall, false)}})))
				case group != "":
					entries = append(entries, gg.Column(stage.Bare(gg.ContainerCfg{Height: 17, Sizing: gg.FillFixed, Padding: gg.PadVH(8, 0), Content: []gg.View{s.Line()}})))
				}
			}
			entries = append(entries, a.navEntry(s, p, full, stage.Focused(w, navID) && a.cursor == p.id))
		}
		// with the room the list has around it for the focus
		pad := float32(10)
		if !full {
			pad = 6
		}
		views = append(views, a.navScroll(s, width, pad, entries),
			s.Line(), a.navFoot(s, full))
		return gg.Column(stage.Bare(gg.ContainerCfg{ID: navID, Focusable: true, Width: width, Sizing: gg.FixedFill, Color: s.Side, Radius: gg.NoRadius, Padding: gg.NewPadding(24, pad, 12, pad), Spacing: gg.SpacingPx(12),
			A11YRole: gg.AccessRoleList, A11YCfg: gg.A11YCfg{A11YLabel: tr("menu.window_title")}, OnKeyDown: a.navKeys, Content: views}))
	})
}

func (a *app) navEntry(s *stage.Stage, p page, full, under bool) gg.View {
	fg, on := s.Colors.Text, a.page == p.id
	c := gg.ContainerCfg{ID: navItemID(p.id), Height: 32, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 12), Spacing: gg.SpacingPx(10), VAlign: gg.VAlignMiddle, Color: gg.ColorTransparent, SizeBorder: gg.NoBorder, Radius: gg.RadiusPx(6), Hover: gg.HoverStyle{Color: s.Track},
		A11YRole: gg.AccessRoleListItem, A11YCfg: gg.A11YCfg{A11YLabel: p.name()},
		OnClick: func(ctx gg.EventCtx) {
			a.cursor = p.id
			a.show(ctx.Window, p.id)
			ctx.Consume()
		}}
	if on {
		c.Color, c.Hover, c.A11YState = s.Selected, gg.HoverStyle{}, gg.AccessStateSelected
		fg = s.Accent
	}
	if under {
		c.Shadow = &gg.BoxShadow{Color: s.Accent, Spread: 1.5}
		if !on {
			c.Color = s.Side
		}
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
func (a *app) navScroll(s *stage.Stage, width, pad float32, entries []gg.View) gg.View {
	return gg.Column(stage.Bare(gg.ContainerCfg{ID: "nav_scroll", Scrollable: true, ScrollMode: gg.ScrollVerticalOnly, ScrollbarCfgY: s.Scrollbar(),
		Width: width - pad, Sizing: gg.FixedFill, Padding: gg.NewPadding(2, 2+pad, 2, 2), Spacing: gg.NoSpacing, Content: entries}))
}

// navFoot tells which database one works on.
func (a *app) navFoot(s *stage.Stage, full bool) gg.View {
	name := a.opts.Profile
	if name == "" {
		name = tr("gui.connected")
	}
	c := stage.Bare(gg.ContainerCfg{Height: 40, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 14), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: []gg.View{stage.Dot(s.Good)}})
	if !full {
		c.Padding, c.HAlign = gg.NoPadding, gg.HAlignCenter
	} else {
		c.Content = append(c.Content, stage.Column(0, 2, s.Text(s.Short(name, stage.SizeText, false, navWidth-80), s.Colors.Text, stage.SizeText, false), s.Text(tr("menu.database")+": "+a.opts.Database, s.Muted, stage.SizeSmall, false)))
	}
	return gg.Row(c)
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
