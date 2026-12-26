// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// CardWidth is the width of a [Card].
const CardWidth = 340

// Card is a panel with a title over content, for a [Cards] layout.
func Card(title string, content ...gg.View) gg.View {
	return onStage(func(s *stage.Stage) gg.View { return s.Panel(CardWidth, title, nil, content...) })
}

// Cards lays cards out in rows that wrap at the width they get.
func Cards(cards ...gg.View) gg.View {
	return gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, SizeBorder: gg.NoBorder, Padding: gg.NoPadding, Spacing: gg.SpacingPx(16), Content: cards})
}

// Field is a label with its value.
type Field struct {
	Label, Value string
}

// Group is a heading over fields; an empty heading has none.
type Group struct {
	Heading string
	Fields  []Field
}

// DetailsCloseID is the ID of the [Details] dialog's close button.
const DetailsCloseID = "kit_details_close"

const (
	detailsWidth  = 720
	detailsChrome = 180
)

// Details shows groups of fields read-only, scrolling when they are taller
// than the window; fields without a value are left out.
func Details(w *gg.Window, title string, groups []Group) {
	Dialog(w, gg.DialogCfg{
		Title:   title,
		Width:   detailsWidth,
		FocusID: DetailsCloseID,
		CustomView: func(w *gg.Window) gg.View {
			return DialogBody(w,
				Scroll(w, "kit_details", detailsChrome, groupViews(stage.New(w), Room(w)-ScrollRoom, groups)...),
				Buttons(PrimaryButton(DetailsCloseID, i18n.T("crud.close"), dismiss)),
			)
		},
	})
}

func groupViews(s *stage.Stage, width float32, groups []Group) []gg.View {
	label := min(180, width/3)
	var out []gg.View
	for _, g := range groups {
		var rows []gg.View
		for _, f := range g.Fields {
			if f.Value == "" {
				continue
			}
			rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadVH(8, 0), Spacing: gg.SpacingPx(16), Content: []gg.View{
				stage.Column(label, 0, s.Paragraph(f.Label, s.Muted, stage.SizeText, false, label)),
				s.Paragraph(f.Value, s.Colors.Text, stage.SizeText, false, width-label-16),
			}})))
		}
		if len(rows) == 0 {
			continue
		}
		var part []gg.View
		if g.Heading != "" {
			part = append(part, s.Text(g.Heading, s.Colors.Text, stage.SizeText, true))
		}
		out = append(out, stage.Column(width, 4, append(part, divided(s, rows)...)...))
	}
	return out
}
