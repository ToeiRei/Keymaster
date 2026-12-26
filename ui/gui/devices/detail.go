// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package devices

import (
	"cmp"
	"fmt"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// detail is the device beside the list.
func (p *Page) detail(s *stage.Stage, d client.Device, width float32) gg.View {
	inner := width - 32
	tone := map[string]stage.Tone{active: stage.ToneGood, locked: stage.ToneBad, removed: stage.ToneMuted}[state(d)]
	views := []gg.View{stage.Column(inner, 8,
		s.Paragraph(d.Name, s.Colors.Text, stage.SizeTitle, true, inner), s.Badge(auditdisplay.DeviceState(d), tone))}
	if state(d) == locked {
		views = append(views, s.Paragraph(i18n.T("gui.devices.locked_text", client.MaxUnlockAttempts), s.Muted, stage.SizeText, false, inner))
	}
	views = append(views, s.Facts(inner,
		[2]string{i18n.T("devices.col_last_seen"), when(d.LastSeen)},
		[2]string{i18n.T("devices.col_address"), cmp.Or(d.LastAddress, "–")},
		[2]string{i18n.T("gui.devices.added"), when(d.Added)}),
		s.Labelled(i18n.T("devices.col_fingerprint"), s.Input(stage.Input{ID: "device_fingerprint", Label: i18n.T("devices.col_fingerprint"), Value: d.Fingerprint, Width: inner,
			ReadOnly: true, Mono: true, Copy: i18n.T("gui.flow.copy")}), "", "", inner))
	var buttons []gg.View
	if state(d) == locked {
		buttons = append(buttons, s.Button(stage.Button{ID: UnlockID + "_detail", Label: i18n.T("devices.unlock"), Icon: stage.IconVerify, Kind: stage.Primary,
			Do: func(w *gg.Window) { p.unlock(w, []client.Device{d}) }}))
	}
	buttons = append(buttons, s.Button(stage.Button{ID: RollbackID + "_detail", Label: i18n.T("devices.rollback"), Icon: stage.IconReload,
		Do: func(w *gg.Window) { p.rollback(w, d) }}))
	views = append(views, stage.Row(inner, 8, buttons...))
	c := s.Card(width, gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadAll(16), Spacing: gg.SpacingPx(16), Content: views})))
	c.Sizing = gg.FixedFill
	return gg.Column(c)
}

// picture shows a laptop and a phone that reach the server.
func picture(s *stage.Stage) gg.View {
	return tags.Sketch(s, stage.IconDevice, func(ink tags.Ink) string {
		var b strings.Builder
		line := `stroke="` + ink.Line + `" stroke-width="1.5"`
		mark := `stroke="` + ink.Mark + `" stroke-width="1.5"`
		fmt.Fprintf(&b, `<path d="M156 92C180 92 180 104 204 104M148 144C180 144 180 112 204 112" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round" stroke-dasharray="4 5"/>`, ink.Mark)
		// the laptop
		b.WriteString(ink.Rect(108, 70, 48, 32, 4, ink.Card, mark))
		b.WriteString(ink.Rect(102, 104, 60, 5, 2.5, ink.Control, ""))
		b.WriteString(ink.Rect(116, 80, 24, 5, 2.5, ink.Line, ""))
		b.WriteString(ink.Rect(116, 89, 32, 5, 2.5, ink.Line, ""))
		// the phone
		b.WriteString(ink.Rect(124, 124, 24, 40, 5, ink.Card, mark))
		b.WriteString(ink.Rect(130, 132, 12, 4, 2, ink.Line, ""))
		b.WriteString(ink.Rect(130, 140, 8, 4, 2, ink.Line, ""))
		// the server
		for _, y := range []float32{84, 110} {
			b.WriteString(ink.Rect(204, y, 60, 22, 5, ink.Card, line))
			fmt.Fprintf(&b, `<circle cx="215" cy="%g" r="3" fill="%s"/>`, y+11, ink.Mark)
			b.WriteString(ink.Rect(224, y+8, 30, 6, 3, ink.Line, ""))
		}
		return b.String()
	})
}
