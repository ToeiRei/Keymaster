// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws tags that can be added and removed where they are shown.

package stage

import (
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
)

// TagEdit are tags one changes where they are shown: a cross takes the place
// of the dot of a tag that is pointed at, a click opens its menu, and a chip at
// the end adds one.
type TagEdit struct {
	// ID with "_" and an index is a tag, with "_remove" below that its cross,
	// and with "_add" the chip that adds one.
	ID   string
	Tags []Tag
	// Add chooses the tag to add; its Label is on the chip.
	Add Picker
	// Items is the menu of a tag, which should also have what Remove does.
	Items       func(tag string) []Item
	Remove      func(w *gg.Window, tag string)
	RemoveLabel func(tag string) string
	OnEscape    func(*gg.Window)
}

// tagMark is the room of the dot, in which the cross appears.
const tagMark = 14

// TagID is the ID of the i-th tag of the [TagEdit] called id.
func TagID(id string, i int) string { return id + "_" + strconv.Itoa(i) }

// EditTags draws e in as many lines as it takes.
func (s *Stage) EditTags(e TagEdit, width float32) gg.View {
	views := make([]gg.View, 0, len(e.Tags)+1)
	for i, t := range e.Tags {
		views = append(views, s.editTag(e, TagID(e.ID, i), t, width))
	}
	return Flow(width, 6, append(views, s.addTag(e))...)
}

func (s *Stage) editTag(e TagEdit, id string, t Tag, width float32) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		path := w.EffID(id)
		opens(w, path)
		items := e.Items(t.Text)
		lit := w.IsHovered(path) || Focused(w, path) || openAt(w, path) != nil
		hue := t.Color
		if hue == (gg.Color{}) {
			hue = s.Control
		}
		mark := Cell(tagMark, Dot(hue))
		if lit {
			mark = s.Hint(id+"_tip", e.RemoveLabel(t.Text), gg.Row(Bare(gg.ContainerCfg{ID: "remove", Width: tagMark, Height: tagMark, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(4), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
				Hover: gg.HoverStyle{Color: Faint(s.Colors.Text, 2*toolShare/255.)}, OnHover: keepHover, A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: e.RemoveLabel(t.Text)},
				Content: []gg.View{s.icon(IconCross, 12, 2.2, s.Colors.Text)},
				OnClick: func(ctx gg.EventCtx) { ClosePopups(ctx.Window); e.Remove(ctx.Window, t.Text); ctx.Consume() }})))
		}
		c := Edged(Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnEnter: true, ClickOnSpace: true, Height: tagHeight, Sizing: gg.FitFixed, Color: s.Soft, Radius: gg.RadiusPx(6), Padding: gg.NewPadding(0, 8, 0, 5), Spacing: gg.SpacingPx(4), VAlign: gg.VAlignMiddle,
			A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: t.Text},
			Content: []gg.View{mark, s.Text(s.Short(t.Text, SizeSmall, false, min(tagMost, width)-34), s.Colors.Text, SizeSmall, false)},
			OnClick: func(ctx gg.EventCtx) { OpenMenu(ctx.Window, path, SpotOf(ctx), items); ctx.Consume() },
			OnMouseDown: func(ctx gg.EventCtx) {
				if ctx.Event.MouseButton == gg.MouseRight {
					OpenMenu(ctx.Window, path, SpotAt(ctx), items)
					ctx.Consume()
				}
			},
			OnKeyDown: func(ctx gg.EventCtx) {
				switch k := ctx.Event.KeyCode; {
				case menuKeys(path, items, ctx):
					return
				case k == gg.KeyDown:
					OpenMenu(ctx.Window, path, SpotOf(ctx), items)
				case k == gg.KeyDelete || k == gg.KeyBackspace:
					e.Remove(ctx.Window, t.Text)
				case k == gg.KeyEscape && e.OnEscape != nil:
					e.OnEscape(ctx.Window)
				default:
					return
				}
				ctx.Consume()
			}}), hue)
		if lit {
			c.Color = s.Hover
		}
		if openAt(w, path) != nil {
			// Enter chooses from the menu then
			c.ClickOnEnter, c.ClickOnSpace = false, false
		}
		if Focused(w, path) {
			s.Ring(&c)
		}
		return gg.Row(c)
	})
}

// addTag is the chip that opens the list of tags to add.
func (s *Stage) addTag(e TagEdit) gg.View {
	p := e.Add
	p.ID = e.ID + "_add"
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		path := w.EffID(p.ID)
		opens(w, path)
		o := openAt(w, path)
		if o == nil && w.FocusID() == path+":"+searchID {
			w.SetFocus(path)
		}
		keys := p.keys(path)
		c := Bare(gg.ContainerCfg{ID: p.ID, Focusable: true, Height: tagHeight, Sizing: gg.FitFixed, Radius: gg.RadiusPx(6), Color: gg.ColorTransparent, Padding: gg.NewPadding(0, 8, 0, 5), Spacing: gg.SpacingPx(4), VAlign: gg.VAlignMiddle,
			Hover: gg.HoverStyle{Color: s.Hover}, A11YRole: gg.AccessRoleComboBox, A11YCfg: gg.A11YCfg{A11YLabel: p.Label},
			Content: []gg.View{Cell(tagMark, s.icon(IconPlus, 14, 1.8, s.Muted)), s.Text(p.Label, s.Muted, SizeSmall, false)},
			OnKeyDown: func(ctx gg.EventCtx) {
				if ctx.Event.KeyCode == gg.KeyEscape && openAt(ctx.Window, path) == nil && e.OnEscape != nil {
					e.OnEscape(ctx.Window)
					ctx.Consume()
					return
				}
				keys(ctx)
			},
			OnClick: func(ctx gg.EventCtx) {
				if openAt(ctx.Window, path) != nil {
					ClosePopups(ctx.Window)
				} else {
					p.open(ctx, path)
				}
				ctx.Consume()
			}})
		c = Edged(c, s.Muted)
		if o != nil {
			c.Color = s.Hover
			c.Content = append(c.Content, shield(w, path), s.options(p, o, path, 240))
		}
		if Focused(w, path) {
			s.Ring(&c)
		}
		return gg.Row(c)
	})
}
