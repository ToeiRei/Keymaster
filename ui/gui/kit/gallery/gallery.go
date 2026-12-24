// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package gallery shows the kit's building blocks for developers, behind
// --test. Its texts are not translated.
package gallery

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the dialog buttons.
const (
	MessageID = "gallery_message"
	ErrorID   = "gallery_error"
	ConfirmID = "gallery_confirm"
	ChooseID  = "gallery_choose"
	DetailsID = "gallery_details"
	BusyID    = "gallery_busy"
)

type row struct {
	name string
	size int
}

// Page is the gallery.
type Page struct {
	form   *form.Form
	table  *table.Table[row]
	status string

	text, secret, choice, color string
	number                      int
	check                       bool
	tags                        []string
	date                        time.Time
}

// New is the gallery page.
func New() *Page {
	p := &Page{choice: "b", tags: []string{"red"}}
	p.form = form.New(
		form.NewText("gallery_text", "Text (required)", &p.text).Required(),
		form.NewText("gallery_secret", "Masked text", &p.secret).Masked(),
		form.Number("gallery_number", "Number 1-10", &p.number, 1, 10),
		form.NewSelect("gallery_select", "Select", &p.choice, func() []form.Option {
			return []form.Option{{Value: "a", Label: "Alpha"}, {Value: "b", Label: "Beta"}, {Value: "c", Label: "Gamma"}}
		}),
		form.NewCheck("gallery_check", "Checkbox", &p.check),
		form.NewChoices("gallery_tags", "Choices", &p.tags, func() []string { return []string{"red", "green", "blue"} }).
			Colors(func(s string) string { return s }),
		form.NewColor("gallery_color", "Color", &p.color, "auto", func() string { return "gray" }),
		form.Date("gallery_date", "Date", &p.date),
		form.Note(func() string { return "A note under the fields." }),
	)
	rows := make([]row, 40)
	for i := range rows {
		rows[i] = row{"row " + strconv.Itoa(i+1), (i * 37) % 101}
	}
	p.table = table.New("gallery_table", func(r row) string { return r.name },
		table.Column[row]{ID: "name", Title: "Name", Text: func(r row) string { return r.name }},
		table.Column[row]{ID: "size", Title: "Size", Text: func(r row) string { return strconv.Itoa(r.size) },
			Look: func(r row) table.Look {
				switch {
				case r.size > 90:
					return table.Look{Color: "red"}
				case r.size > 70:
					return table.Look{Tone: kit.ToneWarn}
				}
				return table.Look{}
			}},
	).Multi().QuickFilter("search...").MaxHeight(260).Chips(func(r row) []table.Chip {
		if r.size%3 != 0 {
			return nil
		}
		return []table.Chip{{Text: "third", Color: "cyan"}, {Text: "chip", Color: "#7c3aed"}}
	})
	p.table.SetItems(rows)
	return p
}

// chips shows a chip and a ring in every hue.
func chips() gg.View {
	filled, rings := make([]gg.View, len(kit.Hues)), make([]gg.View, len(kit.Hues))
	for i, h := range kit.Hues {
		filled[i], rings[i] = kit.Chip(h, h), kit.Ring(h, h)
	}
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: []gg.View{wrap(filled...), wrap(rings...)}})
}

// wrap lines buttons up, wrapping at the width they get.
func wrap(buttons ...gg.View) gg.View {
	return gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: buttons})
}

// View shows every building block once.
func (p *Page) View(w *gg.Window) gg.View {
	say := func(s string) func(*gg.Window) { return func(*gg.Window) { p.status = s } }
	buttons := wrap(
		kit.Button("gallery_button", "Button", say("button")),
		kit.PrimaryButton("gallery_primary", "Primary", say("primary")),
		kit.Button("gallery_disabled", "Disabled", say("disabled"), kit.Disabled(true)),
	)
	dialogs := wrap(
		kit.Button(MessageID, "Message", func(w *gg.Window) { kit.Message(w, "Message", "Just so you know.") }),
		kit.Button(ErrorID, "Error", func(w *gg.Window) { kit.Error(w, "Error", errors.New("something broke")) }),
		kit.Button(ConfirmID, "Confirm", func(w *gg.Window) {
			kit.Confirm(w, "Confirm", "Really?", func(*gg.Window) { p.status = "confirmed" })
		}),
		kit.Button(ChooseID, "Choose", func(w *gg.Window) {
			kit.Choose(w, "Choose", "Pick one.", []string{"One", "Two"}, func(_ *gg.Window, i int) { p.status = fmt.Sprint("chose ", i) })
		}),
		kit.Button(DetailsID, "Details", func(w *gg.Window) {
			kit.Details(w, "Details", []kit.Group{
				{Fields: []kit.Field{{Label: "Name", Value: "gallery"}}},
				{Heading: "More", Fields: []kit.Field{{Label: "Long", Value: "a value long enough to wrap onto a second line in the dialog, to see how that looks"}}},
			})
		}),
		kit.Button(BusyID, "Busy", func(w *gg.Window) {
			kit.Busy(w, "Working for 3 seconds", func(ctx context.Context) error {
				select {
				case <-time.After(3 * time.Second):
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}, func(_ *gg.Window, err error) { p.status = fmt.Sprint("busy done: ", err) })
		}),
	)
	validate := kit.Buttons(kit.PrimaryButton("gallery_validate", "Validate", func(*gg.Window) {
		p.status = fmt.Sprint("valid: ", p.form.Validate())
	}))
	content := []gg.View{
		kit.Muted("Status: " + p.status),
		kit.Cards(
			kit.Card("Buttons", buttons),
			kit.Card("Dialogs", dialogs),
			kit.Card("Texts", kit.Wrapped("Wrapped text"), kit.Muted("Muted text"),
				kit.Styled("Warning", gg.CurrentTheme().TextStyleWarning), kit.Styled("Error", gg.CurrentTheme().TextStyleError),
				kit.Path("Path", `C:\Users\someone\AppData\Local\keymaster\keymaster.default.log`)),
			kit.Card("Chips", chips()),
		),
		kit.Title("Form"),
		gg.Column(gg.ContainerCfg{MaxWidth: 640, Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium,
			Content: []gg.View{p.form.View(w), validate}}),
		kit.Title("Table"),
		p.table.View(w),
	}
	return kit.Scroll(w, "gallery_scroll", 120, content...)
}
