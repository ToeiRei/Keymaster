// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
)

// CardWidth is the width of a [Card].
const CardWidth = 340

// Card is a panel with a title over content, for a [Cards] layout.
func Card(title string, content ...gg.View) gg.View {
	t := gg.CurrentTheme()
	return gg.Column(gg.ContainerCfg{
		Width:   CardWidth,
		Sizing:  gg.FixedFit,
		Color:   t.ColorPanel,
		Radius:  gg.RadiusMedium,
		Padding: gg.PaddingMedium,
		Spacing: gg.SpacingSmall,
		Content: append([]gg.View{gg.Text(gg.TextCfg{Text: title, TextStyle: t.TextStyleTitleSmall})}, content...),
	})
}

// Cards lays cards out in rows that wrap at the width they get.
func Cards(cards ...gg.View) gg.View {
	return gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: cards})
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
	detailsLabel  = 200
	detailsChrome = 180
)

// Details shows groups of fields read-only, scrolling when they are taller
// than the window; fields without a value are left out.
func Details(w *gg.Window, title string, groups []Group) {
	ww, _ := w.WindowSize()
	Dialog(w, gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      title,
		Width:      min(detailsWidth, float32(ww)-40),
		FocusID:    DetailsCloseID,
		CustomView: func(w *gg.Window) gg.View {
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: []gg.View{
				Scroll(w, "kit_details", detailsChrome, groupViews(groups)...),
				Buttons(PrimaryButton(DetailsCloseID, i18n.T("crud.close"), func(w *gg.Window) { w.DialogDismiss() })),
			}})
		},
	})
}

func groupViews(groups []Group) []gg.View {
	t := gg.CurrentTheme()
	var out []gg.View
	for _, g := range groups {
		var rows []gg.View
		for _, f := range g.Fields {
			if f.Value == "" {
				continue
			}
			rows = append(rows, gg.Row(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: []gg.View{
				gg.Column(gg.ContainerCfg{Width: detailsLabel, Sizing: gg.FixedFit, Padding: gg.NoPadding, Content: []gg.View{
					Styled(f.Label, t.TextStyleSecondary),
				}}),
				Wrapped(f.Value),
			}}))
		}
		if len(rows) == 0 {
			continue
		}
		if g.Heading != "" {
			out = append(out, gg.Text(gg.TextCfg{Text: g.Heading, TextStyle: t.TextStyleTitleSmall}))
		}
		out = append(out, gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: rows}))
	}
	return out
}
