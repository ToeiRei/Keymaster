// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package stage

import (
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
)

const (
	// TitleRoom is the height of a [TitleBar] whose window has none of its own.
	TitleRoom = 32
	// titleTool is the size of a [TitleTool], controlRoom the width of a
	// button that closes, maximizes or minimizes the window.
	titleTool, controlRoom = 28, 46
	// titleIcon draws the symbol of a tool as high as the buttons of a Mac are.
	titleIcon = 22
	titleGap  = 4
)

// IDs of the buttons a [TitleBar] draws where the system does not.
const (
	MinimizeID = "window_minimize"
	MaximizeID = "window_maximize"
	CloseID    = "window_close"
)

// TitleTool is a button at the start of the [TitleBar]; it is pale without Do.
type TitleTool struct {
	ID, Icon, Label string
	Do              func(*gg.Window)
}

// TitleHeight is the height of the [TitleBar], 0 where the system draws one.
func TitleHeight(w *gg.Window) float32 {
	if w.Config.Decorations != gg.DecorationHiddenTitlebar {
		return 0
	}
	if h := w.TitlebarArea().Height; h > 0 {
		return h
	}
	// filling the screen there is none, but the tools are still wanted
	return TitleRoom
}

// Under is the height of the window under its [TitleBar].
func Under(w *gg.Window) float32 {
	_, height := w.WindowSize()
	return float32(height) - TitleHeight(w)
}

// TitleBar is v under the title bar of a window that has its content up to
// the top, so that there is room for tools and the [Opening] can fill it. On
// a Mac the system draws its buttons over it, elsewhere they are part of it.
// v is returned as it is where the system draws the title bar.
func TitleBar(w *gg.Window, title string, tools []TitleTool, v gg.View) gg.View {
	height := TitleHeight(w)
	if height == 0 {
		return v
	}
	s, area := New(w), w.TitlebarArea()
	ww, _ := w.WindowSize()
	lead := area.LeadingInset + 10
	if area.NativeControls {
		// go-gui leaves 8 beside them; the first symbol is a little further
		// from them than they are from each other
		lead = area.LeadingInset - 2
	}
	left := lead
	parts := []gg.View{drag(lead, nil)}
	for _, t := range tools {
		parts = append(parts, s.titleTool(t))
		left += titleTool + titleGap
	}
	right := area.TrailingInset
	var controls []gg.View
	if area != (gg.TitlebarArea{}) && !area.NativeControls {
		controls = s.windowControls(w, height-1)
		right += float32(len(controls)) * controlRoom
	}
	// in the middle of the window, or as near to it as the tools let it
	middle := float32(ww) - left - right
	name := s.Short(title, SizeSmall, true, max(0, middle-32))
	at := (float32(ww)-s.TextWidth(name, SizeSmall, true))/2 - left
	at = max(16, min(at, middle-16-s.TextWidth(name, SizeSmall, true)))
	parts = append(parts, drag(middle, gg.Row(Bare(gg.ContainerCfg{Padding: gg.NewPadding(0, 0, 0, at), Content: []gg.View{s.Text(name, s.Muted, SizeSmall, true)}}))))
	bar := gg.Row(Bare(gg.ContainerCfg{Height: height - 1, Sizing: gg.FillFixed, Color: s.Side, Radius: gg.NoRadius, Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Content: append(parts, controls...)}))
	return gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{bar,
		// fainter than other lines: it only sets the frame apart
		gg.Row(Bare(gg.ContainerCfg{Height: 1, Sizing: gg.FillFixed, Color: Faint(s.Colors.Line, .45), Radius: gg.NoRadius})),
		gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{v}}))}}))
}

const pressed = "stage.titlepress"

// doubleClick is how soon a second press follows the first.
const doubleClick = 400 * time.Millisecond

// drag is a part of the title bar that moves the window, and maximizes it
// with a double click.
func drag(width float32, v gg.View) gg.View {
	c := Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFill, Radius: gg.NoRadius, VAlign: gg.VAlignMiddle, OnMouseDown: func(ctx gg.EventCtx) {
		if ctx.Event.MouseButton != gg.MouseLeft {
			return
		}
		m := gg.StateMap[string, time.Time](ctx.Window, pressed, 1)
		if last, ok := m.Get(pressed); ok && time.Since(last) < doubleClick {
			m.Delete(pressed)
			maximize(ctx.Window)
		} else {
			m.Set(pressed, time.Now())
			ctx.Window.StartWindowDrag()
		}
		ctx.Consume()
	}})
	if v != nil {
		c.Content = []gg.View{v}
	}
	return gg.Row(c)
}

func maximize(w *gg.Window) {
	if w.IsMaximized() {
		w.Restore()
	} else {
		w.Maximize()
	}
}

func (s *Stage) titleTool(t TitleTool) gg.View {
	c := Bare(gg.ContainerCfg{ID: t.ID, Width: titleTool, Height: titleTool - 2, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(6), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
		A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: t.Label}, Content: []gg.View{s.icon(t.Icon, titleIcon, 1.5, s.Muted)}})
	if t.Do == nil {
		c.Disabled, c.Opacity = true, gg.Some[float32](.4)
	} else {
		c.Hover = gg.HoverStyle{Color: s.SideHover}
		c.OnClick = func(ctx gg.EventCtx) { t.Do(ctx.Window); ctx.Consume() }
	}
	return gg.Row(Bare(gg.ContainerCfg{Width: titleTool + titleGap, Height: titleTool - 2, Sizing: gg.FixedFixed, Content: []gg.View{s.Hint(t.ID+"_tip", t.Label, Glow(c))}}))
}

// closeFill is what other windows have behind the cross pointed at.
var closeFill = rgb(0xc42b1c)

// windowControls are the buttons of the window as Windows and most of Linux
// have them.
func (s *Stage) windowControls(w *gg.Window, height float32) []gg.View {
	size, label := "M6.5 6.5h11v11h-11z", "gui.window_maximize"
	if w.IsMaximized() {
		size, label = "M6 9h9v9h-9z M9 9V6h9v9h-3", "gui.window_restore"
	}
	control := func(id, icon, label string, do func(*gg.Window)) gg.View {
		return gg.ViewFunc(func(w *gg.Window) gg.View {
			fill, fg := s.SideHover, s.Colors.Text
			if id == CloseID {
				fill, fg = closeFill, blend(fg, white, near(w, w.EffID(id)))
			}
			return Glow(Bare(gg.ContainerCfg{ID: id, Width: controlRoom, Height: height, Sizing: gg.FixedFixed, Radius: gg.NoRadius, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: fill},
				A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: i18n.T(label)}, OnClick: func(ctx gg.EventCtx) { do(ctx.Window); ctx.Consume() }, Content: []gg.View{s.icon(icon, 18, 1.3, fg)}}))
		})
	}
	return []gg.View{
		control(MinimizeID, "M6.5 12h11", "gui.window_minimize", (*gg.Window).Minimize),
		control(MaximizeID, size, label, maximize),
		control(CloseID, "M7 7l10 10 M17 7L7 17", "gui.window_close", gg.DispatchCloseRequest),
	}
}
