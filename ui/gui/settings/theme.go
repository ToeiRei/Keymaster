// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package settings

import (
	"fmt"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

const (
	tileGap = 8
	// tilePad is the room in a tile around its picture, with its border
	tilePad = 8
	// the view box of a theme's picture, and its largest width
	pictureW, pictureH, pictureMost = 96, 60, 168
)

// tiles are the themes to pick from, each with a small picture of a window.
func (p *Page) tiles(s *stage.Stage, width float32) gg.View {
	each := float32(int((width - 2*tileGap) / 3))
	views := make([]gg.View, 0, 3)
	for _, name := range kit.Themes() {
		views = append(views, p.tile(s, name, each))
	}
	return stage.Row(width, tileGap, views...)
}

func (p *Page) tile(s *stage.Stage, name string, width float32) gg.View {
	label, icon := i18n.T("gui.theme_"+name), stage.IconSliders
	switch name {
	case kit.LightTheme:
		icon = stage.IconSun
	case kit.DarkTheme:
		icon = stage.IconMoon
	}
	pw := min(width-2*tilePad, pictureMost)
	ph := pw * pictureH / pictureW
	id := stage.ChoiceID(ThemeID, name)
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		on := p.prefs.Theme == name
		c := gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, ClickOnEnter: true, A11YRole: gg.AccessRoleRadioButton, A11YCfg: gg.A11YCfg{A11YLabel: label},
			Width: width, Height: ph + 2*tilePad + 8 + 20, Sizing: gg.FixedFixed, Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(1), Radius: gg.RadiusPx(10),
			Padding: gg.PadAll(tilePad - 1), Spacing: gg.SpacingPx(8), HAlign: gg.HAlignCenter, Hover: gg.HoverStyle{Color: s.Hover},
			OnClick: func(ctx gg.EventCtx) {
				ctx.Consume()
				if p.prefs.Theme != name {
					p.prefs.Theme, p.changed = name, true
				}
			}}
		fg := s.Colors.Text
		if on {
			// the wider border comes out of the padding, nothing moves
			c.Color, c.ColorBorder, c.SizeBorder, c.Padding, c.Hover, c.A11YState = s.Selected, s.Accent, gg.BorderPx(2), gg.PadAll(tilePad-2), gg.HoverStyle{}, gg.AccessStateChecked
			fg = s.Accent
		}
		if stage.Focused(w, w.EffID(id)) {
			c.Shadow = &gg.BoxShadow{Color: s.Accent, Spread: 1.5}
		}
		c.Content = []gg.View{
			preview(name, pw),
			stage.Row(0, 6, s.Icon(icon, 16, fg), s.Text(s.Short(label, stage.SizeText, on, width-2*tilePad-22), fg, stage.SizeText, on)),
		}
		return gg.Column(c)
	})
}

// look are the colors of a theme's picture; they stand for that theme, not
// for the one shown.
type look struct{ back, side, card, line, bar, mark string }

var (
	lightLook = look{"#fbfbfc", "#eef0f4", "#ffffff", "#dfe3ea", "#828c9c", "#2857c5"}
	darkLook  = look{"#17191d", "#0f1114", "#24282e", "#3a4049", "#7d8796", "#5b8cf0"}
)

// preview is a small window in the theme name; the system one is half of
// each.
func preview(name string, width float32) gg.View {
	var b strings.Builder
	draw := func(l look, from float32) {
		rect := func(x, y, w, h, r float32, fill string) {
			if x+w <= from {
				return
			}
			if x < from {
				// cut off on the left: only the right corners stay round
				fmt.Fprintf(&b, `<path d="M%g %gH%gQ%g %g %g %gV%gQ%g %g %g %gH%gZ" fill="%s"/>`,
					from, y, x+w-r, x+w, y, x+w, y+r, y+h-r, x+w, y+h, x+w-r, y+h, from, fill)
				return
			}
			fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill="%s"/>`, x, y, w, h, r, fill)
		}
		rect(1, 1, 94, 58, 6, l.back)
		rect(1, 1, 24, 58, 6, l.side)
		rect(6, 8, 13, 4, 2, l.mark)
		for _, y := range []float32{16, 24, 32} {
			rect(6, y, 13, 4, 2, l.line)
		}
		rect(31, 8, 28, 5, 2.5, l.bar)
		rect(31, 19, 58, 33, 4, l.card)
		rect(37, 26, 40, 4, 2, l.line)
		rect(37, 34, 46, 4, 2, l.line)
		rect(65, 43, 18, 5, 2.5, l.mark)
	}
	if name == kit.DarkTheme {
		draw(darkLook, 0)
	} else {
		draw(lightLook, 0)
	}
	if name == kit.SystemTheme {
		draw(darkLook, pictureW/2)
	}
	b.WriteString(`<rect x="0.5" y="0.5" width="95" height="59" rx="6.5" fill="none" stroke="#828c9c" stroke-width="1"/>`)
	return stage.Picture(b.String(), pictureW, pictureH, width)
}
