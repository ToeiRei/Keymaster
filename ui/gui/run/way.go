// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the steps from Keymaster to a host and where a failure
// broke the way.

package run

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Way is the picture of the way from Keymaster to a host.
type Way struct {
	// Broken is the step at which it broke, 0 for none, and Icon why.
	Broken int
	Icon   string
	// Arrived is set once all of it is known to work.
	Arrived bool
	// Light is how far a light on it has come, from 0 for none to 1.
	Light float32
}

// WayTo is the way a failure ended. Broken is 0 if nobody knows where.
func WayTo(failure client.Failure) Way {
	switch failure {
	case client.FailureName:
		return Way{Broken: 1, Icon: stage.IconSearch}
	case client.FailureTimeout:
		return Way{Broken: 2, Icon: stage.IconLog}
	case client.FailureRoute:
		return Way{Broken: 2, Icon: stage.IconOff}
	case client.FailureRefused:
		return Way{Broken: 3, Icon: stage.IconOff}
	case client.FailureHostKey:
		return Way{Broken: 3, Icon: stage.IconVerify}
	case client.FailureLogin:
		return Way{Broken: 4, Icon: stage.IconKey}
	}
	return Way{}
}

// The circle of a step, and the light that runs along the lines.
const (
	stepSize  = 32
	lightSize = 6
)

// View draws the steps that went well, the one at which the way broke and
// those it never came to.
func (y Way) View(s *stage.Stage, width float32) gg.View {
	steps := []struct{ icon, label string }{
		{stage.IconHome, "Keymaster"},
		{stage.IconSearch, i18n.T("gui.way.name")},
		{stage.IconGlobe, i18n.T("gui.way.network")},
		{stage.IconAccount, "SSH"},
		{stage.IconKey, i18n.T("gui.way.login")},
	}
	each := width / float32(len(steps))
	// a line is drawn in one piece: halves would show where they meet
	length := each - stepSize - 8
	bar := func(width float32, c gg.Color) gg.View {
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: 2, Sizing: gg.FixedFixed, Color: c, Radius: gg.RadiusPx(1)}))
	}
	reached := y.Broken
	if y.Arrived {
		reached = len(steps)
	}
	at := y.Light * float32(len(steps)-1)

	var way, labels []gg.View
	for i, step := range steps {
		circle := stage.Bare(gg.ContainerCfg{Width: stepSize, Height: stepSize, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(stepSize / 2), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle})
		broken := y.Broken > 0 && i == y.Broken
		fg, label, line := s.Muted, s.Muted, s.Colors.Line
		switch {
		case i < reached:
			circle.Color, fg, line = s.GoodArea, s.Good, s.Good
			if i > 0 {
				step.icon = stage.IconCheck
			}
		case broken:
			circle.Color, circle.ColorBorder, circle.SizeBorder, fg, label, step.icon, line = s.WarnArea, s.Warn, gg.BorderPx(1.5), s.Warn, s.Colors.Text, y.Icon, s.Warn
		case i == 0:
			circle.Color, fg = s.Selected, s.Mark
		default:
			circle.ColorBorder, circle.SizeBorder = s.Control, gg.BorderPx(1)
		}
		circle.Content = []gg.View{s.Icon(step.icon, 16, fg)}
		switch on := at - float32(i-1); {
		case i == 0:
		case broken:
			var dashes []gg.View
			for range int(length / 8) {
				dashes = append(dashes, bar(4, line))
			}
			way = append(way, gg.Row(stage.Bare(gg.ContainerCfg{Width: length, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(4), HAlign: gg.HAlignCenter, Content: dashes})))
		default:
			// a canvas, so that the light moves nothing else
			views := []gg.View{stage.At(0, (lightSize-2)/2, bar(length, line))}
			if y.Light > 0 && on > 0 && on < 1 {
				light := stage.Bare(gg.ContainerCfg{Width: lightSize, Height: lightSize, Sizing: gg.FixedFixed, Color: s.Mark, Radius: gg.RadiusPx(lightSize / 2)})
				views = append(views, stage.At(on*(length-lightSize), 0, gg.Row(light)))
			}
			way = append(way, gg.Canvas(stage.Bare(gg.ContainerCfg{Width: length, Height: lightSize, Sizing: gg.FixedFixed, Content: views})))
		}
		way = append(way, gg.Row(circle))
		labels = append(labels, gg.Row(stage.Bare(gg.ContainerCfg{Width: each, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Content: []gg.View{
			s.Text(s.Short(step.label, stage.SizeSmall, broken, each), label, stage.SizeSmall, broken)}})))
	}
	return stage.Column(width, 6,
		gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(4), Content: way})),
		gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.NoSpacing, Content: labels})))
}
