// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// ProfileChoice is a profile to start on: its name and database type.
type ProfileChoice struct {
	Name, Database string
}

// IDs of the profile picker, for tests. The row of a profile is
// PickRowPrefix and its name.
const (
	PickListID    = "pick_profiles"
	PickStartID   = "pick_start"
	PickQuitID    = "pick_quit"
	PickRowPrefix = "pick_profile_"
)

const (
	pickWidth, pickHeight = 460, 620
	// the width of the content, the height of a row and the space between
	pickColumn, pickRow, pickGap = 360, 56, 8
	pickScrollbar                = 14
	// pickChrome is the height of all but the list, with a margin around
	pickChrome = 350
)

// picker is the profile picker's state.
type picker struct {
	choices          []ProfileChoice
	selected, chosen string
}

// PickProfile asks in a small window which profile to start on and returns
// its name; "" when the window is closed without a choice.
func PickProfile(ctx context.Context, choices []ProfileChoice, theme string) (string, error) {
	p := newPicker(choices)
	err := open(ctx, gg.WindowCfg{
		State:  p,
		Title:  "Keymaster",
		Width:  pickWidth,
		Height: pickHeight,

		OnInit: func(w *gg.Window) {
			gg.SetLocale(kit.Locale())
			kit.ApplyTheme(w, theme)
			w.SetView(func(w *gg.Window) gg.View { return stage.WithMenu(w, pickerView(w)) })
			stage.WatchKeys(w)
			quitOnEscape(w)
			w.QueueCommand(func(w *gg.Window) { w.SetFocus(PickListID) })
		},
	})
	return p.chosen, err
}

func newPicker(choices []ProfileChoice) *picker {
	p := &picker{choices: choices}
	if len(choices) > 0 {
		p.selected = choices[0].Name
	}
	return p
}

// start takes the selected profile and closes the window.
func (p *picker) start(w *gg.Window) {
	if p.selected != "" {
		p.chosen = p.selected
		w.Close()
	}
}

// quitOnEscape closes the window on Escape, before the list takes the key.
func quitOnEscape(w *gg.Window) {
	_ = w.RegisterCommand(gg.Command{
		ID:       "pick_escape",
		Shortcut: gg.Shortcut{Key: gg.KeyEscape},
		Global:   true,
		Execute:  func(_ *gg.Event, w *gg.Window) { w.Close() },
	})
}

// move selects the profile by places after the selected one and shows it.
func (p *picker) move(w *gg.Window, by int) {
	i := slices.IndexFunc(p.choices, func(c ProfileChoice) bool { return c.Name == p.selected })
	if len(p.choices) == 0 {
		return
	}
	p.selected = p.choices[min(max(i+by, 0), len(p.choices)-1)].Name
	if ids := w.ResolveID(PickRowPrefix + p.selected); len(ids) == 1 {
		w.ScrollToView(ids[0])
	}
}

// keys moves through the profiles and starts the selected one.
func (p *picker) keys(ctx gg.EventCtx) {
	switch ctx.Event.KeyCode {
	case gg.KeyUp:
		p.move(ctx.Window, -1)
	case gg.KeyDown:
		p.move(ctx.Window, 1)
	case gg.KeyHome:
		p.move(ctx.Window, -len(p.choices))
	case gg.KeyEnd:
		p.move(ctx.Window, len(p.choices))
	case gg.KeyEnter:
		p.start(ctx.Window)
	default:
		return
	}
	ctx.Consume()
}

// pickerView is, in the middle of the window, the profiles to start on.
func pickerView(w *gg.Window) gg.View {
	p, s := gg.State[picker](w), stage.New(w)
	width := min(pickColumn, s.Width-2*kit.Margin)
	views := []gg.View{pickPicture(s), s.Centered("Keymaster", s.Colors.Text, stage.SizeTitle, true, width)}
	text := tr("profile.pick")
	if len(p.choices) == 0 {
		text = tr("profile.none")
	}
	views = append(views, s.Centered(text, s.Muted, stage.SizeText, false, width))
	if len(p.choices) > 0 {
		views = append(views, p.list(w, s, width))
	}
	var buttons []gg.View
	buttons = append(buttons, kit.Button(PickQuitID, tr("gui.pick_quit"), func(w *gg.Window) { w.Close() }), stage.Gap())
	if len(p.choices) == 0 {
		// the message is to be passed on
		buttons = append(buttons, kit.Button("pick_copy", tr("profile.copy_text"), func(w *gg.Window) { w.SetClipboard(text) }, kit.Icon(stage.IconCopy)))
	} else {
		buttons = append(buttons, kit.PrimaryButton(PickStartID, tr("gui.pick_start"), p.start, kit.Disabled(p.selected == "")))
	}
	views = append(views, stage.Row(width, 8, buttons...))
	return gg.Column(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFill, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(16), Content: views}))
}

// list is the profiles, one of them selected. It scrolls if they do not fit
// the window.
func (p *picker) list(w *gg.Window, s *stage.Stage, width float32) gg.View {
	all := float32(len(p.choices))*(pickRow+pickGap) - pickGap
	height := min(all, max(2*(pickRow+pickGap), s.Height-pickChrome))
	// a scrollbar gets room beside the rows
	rowWidth := width
	if all > height {
		rowWidth -= pickScrollbar
	}
	rows := make([]gg.View, len(p.choices))
	focused := stage.Focused(w, w.EffID(PickListID))
	for i, c := range p.choices {
		rows[i] = p.row(s, c, rowWidth, focused)
	}
	cfg := stage.Bare(gg.ContainerCfg{ID: PickListID, Focusable: true, A11YRole: gg.AccessRoleList, A11YCfg: gg.A11YCfg{A11YLabel: tr("profile.pick")},
		Width: width, Height: height, Sizing: gg.FixedFixed, Spacing: gg.SpacingPx(pickGap), OnKeyDown: p.keys, Content: rows})
	if all > height {
		cfg.Scrollable, cfg.ScrollMode, cfg.ScrollbarCfgY = true, gg.ScrollVerticalOnly, s.Scrollbar()
	}
	return gg.Column(cfg)
}

// row is a profile to select: its name and database type.
func (p *picker) row(s *stage.Stage, c ProfileChoice, width float32, focused bool) gg.View {
	on := c.Name == p.selected
	// the border and padding, the mark and the space beside it
	text := width - 2*16 - 16 - 12
	cfg := gg.ContainerCfg{ID: PickRowPrefix + c.Name, A11YRole: gg.AccessRoleListItem, A11YCfg: gg.A11YCfg{A11YLabel: c.Name + ", " + c.Database},
		Width: width, Height: pickRow, Sizing: gg.FixedFixed, Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(1),
		Radius: gg.RadiusPx(10), Padding: gg.PadVH(7, 15), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
		OnClick: func(ctx gg.EventCtx) {
			p.selected = c.Name
			ctx.Window.SetFocus(ctx.Window.ResolveID(PickListID)[0])
			ctx.Consume()
		}}
	mark, border := s.Colors.Card, s.Control
	if on {
		// the wider border comes out of the padding, nothing moves
		cfg.Color, cfg.ColorBorder, cfg.SizeBorder, cfg.Padding, cfg.Hover, cfg.A11YState = s.Selected, s.Accent, gg.BorderPx(2), gg.PadVH(6, 14), gg.HoverStyle{}, gg.AccessStateSelected
		mark, border = s.Accent, s.Accent
		if focused {
			cfg.Shadow = &gg.BoxShadow{Color: s.Accent, Spread: 1.5}
		}
	}
	name := s.Short(c.Name, stage.SizeText, true, text)
	label := stage.Column(text, 2,
		s.Text(name, s.Colors.Text, stage.SizeText, true),
		s.Text(c.Database, s.Muted, stage.SizeSmall, false))
	if name != c.Name {
		label = s.Hint(cfg.ID+"_tip", c.Name, label)
	}
	dot := gg.Row(stage.Bare(gg.ContainerCfg{Width: 16, Height: 16, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(8), Color: mark, ColorBorder: border, SizeBorder: gg.BorderPx(1.5)}))
	if on {
		dot = gg.Row(gg.ContainerCfg{Width: 16, Height: 16, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(8), Color: s.Colors.Card, ColorBorder: s.Accent,
			SizeBorder: gg.BorderPx(5), Padding: gg.NoPadding})
	}
	cfg.Content = []gg.View{dot, label}
	return gg.Row(cfg)
}

// pickPicture is a wireframe of a database with its profiles.
func pickPicture(s *stage.Stage) gg.View {
	card, line, control := s.Hex(s.Colors.Card), s.Hex(s.Colors.Line), s.Hex(s.Control)
	mark, selected := s.Hex(s.Mark), s.Hex(s.Selected)
	var b strings.Builder
	fmt.Fprintf(&b, `<rect x="4" y="30" width="192" height="72" rx="36" fill="%s"/>`, selected)
	// the cylinder
	fmt.Fprintf(&b, `<path d="M62 30V98C62 105 79 111 100 111S138 105 138 98V30" fill="%s" stroke="%s" stroke-width="1.5"/>`, card, control)
	fmt.Fprintf(&b, `<ellipse cx="100" cy="30" rx="38" ry="13" fill="%s" stroke="%s" stroke-width="1.5"/>`, card, control)
	for _, y := range []int{53, 76} {
		fmt.Fprintf(&b, `<path d="M62 %dC62 %d 79 %d 100 %dS138 %d 138 %d" fill="none" stroke="%s" stroke-width="1.5"/>`, y, y+7, y+13, y+13, y+7, y, line)
	}
	fmt.Fprintf(&b, `<rect x="74" y="56" width="32" height="5" rx="2.5" fill="%s"/>`, mark)
	fmt.Fprintf(&b, `<rect x="74" y="80" width="44" height="5" rx="2.5" fill="%s"/>`, line)
	// the key to it
	fmt.Fprintf(&b, `<circle cx="146" cy="92" r="21" fill="%s"/><circle cx="146" cy="92" r="17" fill="%s"/>`, card, s.Hex(s.Fill))
	fmt.Fprintf(&b, `<g transform="translate(137 83) scale(.75)"><path d="%s" fill="none" stroke="#ffffff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></g>`, stage.IconKey)
	return stage.Picture(b.String(), 200, 120, 200)
}
