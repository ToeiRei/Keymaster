// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the row that shows what is in use and opens a menu to
// change it.

package stage

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// Switcher is a row, width by height, that shows what is in use as views and
// opens a menu to change it; on marks it while a page from the menu is shown.
// The items are asked for when it opens.
func (s *Stage) Switcher(id, label string, width, height float32, on bool, items func() []Item, views ...gg.View) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		path := w.EffID(id)
		opens(w, path)
		open := func(ctx gg.EventCtx) { OpenMenu(ctx.Window, path, SpotOf(ctx), items()); ctx.Consume() }
		c := gg.ContainerCfg{ID: id, Focusable: true, ClickOnEnter: true, ClickOnSpace: true, Width: width, Height: height, Sizing: gg.FixedFixed,
			Color: gg.ColorTransparent, SizeBorder: gg.NoBorder, Radius: gg.RadiusPx(ButtonRadius), Hover: gg.HoverStyle{Color: s.Hover},
			Padding: gg.PadVH(0, 8), Spacing: gg.SpacingPx(10), VAlign: gg.VAlignMiddle, A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: label}, Content: views, OnClick: open,
			OnKeyDown: func(ctx gg.EventCtx) {
				if o := openAt(ctx.Window, path); o != nil {
					menuKeys(path, o.items, ctx)
				} else if ctx.Event.KeyCode == gg.KeyDown {
					open(ctx)
				}
			}}
		if on {
			c.Color, c.Hover = s.Track, gg.HoverStyle{}
		}
		switch {
		case openAt(w, path) != nil:
			c.Color, c.A11YState = s.Hover, gg.AccessStateExpanded
		case Focused(w, path):
			s.Ring(&c)
		}
		return Glow(c)
	})
}
