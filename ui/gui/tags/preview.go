// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the preview of a rule with keys on the left, accounts on
// the right and lines between.

package tags

import (
	"math"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Measures of the preview of a rule: the height of what is in it, the room
// from tile to tile, a tile's height and how many are shown at most.
const (
	previewHeight = 200
	tileStep      = 40
	tileHeight    = 32
	tileMost      = 5
)

// preview shows who comes where: the keys on the left, the accounts on the
// right and lines between them that flow; badge is when the rule ends.
func preview(s *stage.Stage, width float32, keys, accounts []string, light *stage.Rounds, badge string) gg.View {
	inner := width - 48
	middle := max(56, float32(int(inner*.22)))
	tile := float32(int((inner - middle) / 2))
	left, nl := tiles(s, "rule_preview_keys", stage.IconKey, keys, tile)
	right, nr := tiles(s, "rule_preview_accounts", stage.IconAccount, accounts, tile)

	line, flow := s.Control, s.Fill
	phase, moves := light.Pass(0)
	if !moves {
		phase = -1
	}
	version := uint64(math.Float32bits(phase)) ^ uint64(nl*7+nr*31)<<32 ^ uint64(middle)<<44 ^ uint64(flow.B)<<24
	lines := gg.DrawCanvas(gg.DrawCanvasCfg{ID: "rule_preview_lines", Width: middle, Height: previewHeight, Sizing: gg.FixedFixed, Color: gg.ColorTransparent, Version: version,
		OnDraw: func(dc *gg.DrawContext) {
			curve := func(x0, y0, x1, y1 float32) {
				c1, c2 := x0+(x1-x0)*.56, x0+(x1-x0)*.44
				dc.CubicBezier(x0, y0, c1, y0, c2, y1, x1, y1, line, 1.5)
				if !moves {
					return
				}
				var points []float32
				for i := range 9 {
					t := min(1, phase+float32(i)*.018)
					u := 1 - t
					points = append(points, u*u*u*x0+3*u*u*t*c1+3*u*t*t*c2+t*t*t*x1, u*u*u*y0+3*u*u*t*y0+3*u*t*t*y1+t*t*t*y1)
				}
				dc.Polyline(points, flow, 2)
			}
			mid := float32(previewHeight) / 2
			for i := range nl {
				curve(0, tileCenter(i, nl), middle/2, mid)
			}
			for i := range nr {
				curve(middle/2, mid, middle, tileCenter(i, nr))
			}
		}})
	circle := stage.Bare(gg.ContainerCfg{Width: 40, Height: 40, Sizing: gg.FixedFixed,
		Color: s.Colors.Card, ColorBorder: s.Colors.Line, Radius: gg.RadiusPx(20), Shadow: &gg.BoxShadow{Color: s.Shadow, OffsetY: 1, BlurRadius: 3},
		HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: []gg.View{s.Icon(stage.IconRule, 18, s.Accent)}})
	// Bare has no border
	circle.SizeBorder = gg.BorderPx(.5)
	between := []gg.View{lines, gg.Row(circle)}
	if badge != "" {
		between = append(between, gg.Row(stage.Bare(gg.ContainerCfg{Padding: gg.NewPadding(76, 0, 0, 0),
			Content: []gg.View{s.Badge(badge, stage.ToneWarn)}})))
	}
	label := strings.Join(keys, ", ") + " → " + strings.Join(accounts, ", ")
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Color: s.Soft, Radius: gg.RadiusPx(16), Padding: gg.PadVH(16, 24), Spacing: gg.NoSpacing,
		A11YRole: gg.AccessRoleImage, A11YCfg: gg.A11YCfg{A11YLabel: label},
		Content: []gg.View{left, gg.Stack(stage.Bare(gg.ContainerCfg{Width: middle, Height: previewHeight, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: between})), right}}))
}

// tileCenter is the height of the middle of tile i of n.
func tileCenter(i, n int) float32 {
	return previewHeight/2 + (float32(i)-float32(n-1)/2)*tileStep
}

// tiles is one side of the preview: a tile per name, the last one counting
// those left out, and an outline if there is none. n is how many tiles the
// lines start or end at.
func tiles(s *stage.Stage, id, icon string, names []string, width float32) (gg.View, int) {
	shown := names
	if len(names) > tileMost {
		shown = names[:tileMost-1]
	}
	box := func(c gg.ContainerCfg) gg.ContainerCfg {
		c.Width, c.Height, c.Sizing = width, tileHeight, gg.FixedFixed
		c.Radius, c.Padding, c.Spacing, c.VAlign = gg.RadiusPx(8), gg.PadVH(0, 10), gg.SpacingPx(8), gg.VAlignMiddle
		return c
	}
	var views []gg.View
	for i, name := range shown {
		short := s.Short(name, stage.SizeText, false, width-44)
		tile := box(stage.Bare(gg.ContainerCfg{Color: s.Colors.Card, ColorBorder: s.Colors.Line,
			Shadow: &gg.BoxShadow{Color: s.Shadow, OffsetY: 1, BlurRadius: 2}, Content: []gg.View{s.Icon(icon, 16, s.Accent), s.Text(short, s.Colors.Text, stage.SizeText, false)}}))
		tile.SizeBorder = gg.BorderPx(.5)
		view := gg.Row(tile)
		if short != name {
			view = s.Hint(id+"_"+strconv.Itoa(i), name, view)
		}
		views = append(views, view)
	}
	if rest := len(names) - len(shown); rest > 0 {
		views = append(views, gg.Row(box(stage.Bare(gg.ContainerCfg{Color: s.Soft, Content: []gg.View{s.Text(i18n.T("gui.rules.preview_more", rest), s.Muted, stage.SizeText, false)}}))))
	}
	n := len(views)
	if n == 0 {
		line := s.Control
		outline := gg.DrawCanvas(gg.DrawCanvasCfg{ID: id + "_outline", Width: width, Height: tileHeight, Sizing: gg.FixedFixed, Color: gg.ColorTransparent, Version: uint64(width) ^ uint64(line.B)<<32,
			OnDraw: func(dc *gg.DrawContext) {
				// the corners, clockwise from the top right one
				var points []float32
				for e, m := range [][2]float32{{width - 9, 9}, {width - 9, 23}, {9, 23}, {9, 9}} {
					for i := range 7 {
						a := (float64(e)-1)*math.Pi/2 + float64(i)*math.Pi/12
						points = append(points, m[0]+8*float32(math.Cos(a)), m[1]+8*float32(math.Sin(a)))
					}
				}
				dc.DashedPolyline(append(points, points[0], points[1]), line, 1, 4, 3)
			}})
		c := box(stage.Bare(gg.ContainerCfg{Content: []gg.View{outline, s.Text(i18n.T("gui.rules.preview_none"), s.Muted, stage.SizeText, false)}}))
		c.HAlign, c.Padding = gg.HAlignCenter, gg.NoPadding
		views = append(views, gg.Stack(c))
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Height: previewHeight, Sizing: gg.FixedFixed, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(tileStep - tileHeight), Content: views})), n
}
