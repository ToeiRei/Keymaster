// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"fmt"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

const (
	dialogWidth  = 720
	dialogChrome = 180
)

// show shows everything about the entry of r, with ways to its account and key.
func show(w *gg.Window, r record) {
	groups := auditdisplay.Entry(r.entry, r.sections)
	to := func(p kit.Place) func(*gg.Window) {
		return func(w *gg.Window) {
			w.DialogDismiss()
			kit.GoTo(w, p)
		}
	}
	kit.Dialog(w, gg.DialogCfg{
		Title:   i18n.T("auditlog.entry_title"),
		Width:   dialogWidth,
		FocusID: kit.DetailsCloseID,
		CustomView: func(w *gg.Window) gg.View {
			s, room := stage.New(w), kit.Room(w)
			var buttons []gg.View
			if r.account != "" {
				buttons = append(buttons, kit.Button(AccountID, i18n.T("auditlog.show_account"), to(kit.Place{Page: "accounts", Key: r.account}), kit.Icon(stage.IconAccount)))
			}
			if r.key != "" {
				buttons = append(buttons, kit.Button(KeyID, i18n.T("auditlog.show_key"), to(kit.Place{Page: "publickeys", Key: r.key}), kit.Icon(stage.IconKey)))
			}
			buttons = append(buttons, kit.PrimaryButton(kit.DetailsCloseID, i18n.T("crud.close"), func(w *gg.Window) { w.DialogDismiss() }))
			return kit.DialogBody(w,
				kit.Scroll(w, "auditlog_entry", dialogChrome, groupViews(s, room-kit.ScrollRoom, groups)...),
				kit.Buttons(buttons...),
			)
		},
	})
}

// groupViews are the groups as labelled rows; rows without a value are left
// out.
func groupViews(s *stage.Stage, width float32, groups []auditdisplay.Group) []gg.View {
	label := min(180, width/3)
	var out []gg.View
	for _, g := range groups {
		var rows []gg.View
		for _, d := range g.Rows {
			if d.Value == "" {
				continue
			}
			if len(rows) > 0 {
				rows = append(rows, s.Line())
			}
			rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadVH(8, 0), Spacing: gg.SpacingPx(16), Content: []gg.View{
				stage.Column(label, 0, s.Paragraph(d.Key, s.Muted, stage.SizeText, false, label)),
				s.Paragraph(d.Value, s.Colors.Text, stage.SizeText, false, width-label-16),
			}})))
		}
		if len(rows) == 0 {
			continue
		}
		if g.Heading != "" {
			rows = append([]gg.View{s.Text(g.Heading, s.Colors.Text, stage.SizeText, true)}, rows...)
		}
		out = append(out, stage.Column(width, 4, rows...))
	}
	return out
}

// picture is a wireframe of the log with the place of the first entry.
func picture(s *stage.Stage) gg.View {
	card, line, control := s.Hex(s.Colors.Card), s.Hex(s.Colors.Line), s.Hex(s.Control)
	mark, selected := s.Hex(s.Mark), s.Hex(s.Selected)
	var b strings.Builder
	rect := func(x, y, w, h, r float32, fill string) {
		fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill="%s"/>`, x, y, w, h, r, fill)
	}
	circle := func(x, y, r float32, fill, stroke, dash string) {
		fmt.Fprintf(&b, `<circle cx="%g" cy="%g" r="%g" fill="%s" stroke="%s" stroke-width="1.5" stroke-dasharray="%s"/>`, x, y, r, fill, stroke, dash)
	}
	rect(16, 48, 288, 112, 56, selected)
	fmt.Fprintf(&b, `<rect x="40" y="20" width="240" height="168" rx="12" fill="%s" stroke="%s" stroke-width="1.5"/>`, card, control)
	fmt.Fprintf(&b, `<path d="M88 20V188" stroke="%s" stroke-width="1.5"/>`, line)
	circle(58, 36, 4, mark, mark, "")
	rect(52, 52, 24, 6, 3, mark)
	for y := float32(68); y <= 116; y += 16 {
		rect(52, y, 24, 6, 3, line)
	}
	rect(104, 40, 56, 8, 4, control)
	fmt.Fprintf(&b, `<path d="M112 68V156" stroke="%s" stroke-width="2" stroke-linecap="round"/>`, line)
	circle(112, 72, 7, selected, mark, "3 3")
	fmt.Fprintf(&b, `<rect x="128" y="64" width="120" height="16" rx="8" fill="%s" stroke="%s" stroke-width="1.5" stroke-dasharray="5 4"/>`, selected, mark)
	circle(112, 108, 5, card, control, "")
	rect(128, 101, 96, 6, 3, line)
	rect(128, 111, 62, 5, 2.5, line)
	circle(112, 144, 5, card, control, "")
	rect(128, 137, 78, 6, 3, line)
	rect(128, 147, 44, 5, 2.5, line)
	circle(272, 160, 26, card, card, "")
	circle(272, 160, 22, s.Hex(s.Fill), s.Hex(s.Fill), "")
	fmt.Fprintf(&b, `<g transform="translate(261 149) scale(.917)"><path d="%s" fill="none" stroke="#ffffff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></g>`, stage.IconLog)
	return stage.Picture(b.String(), 320, 208, min(288, s.Width-120))
}
