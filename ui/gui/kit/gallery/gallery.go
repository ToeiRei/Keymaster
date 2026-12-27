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
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the dialog buttons.
const (
	MessageID = "gallery_message"
	ErrorID   = "gallery_error"
	ConfirmID = "gallery_confirm"
	ChooseID  = "gallery_choose"
	DetailsID = "gallery_details"
	AskID     = "gallery_ask"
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

	text, secret, key, choice, color string
	number                           int
	check                            bool
	tags                             []string
	date                             time.Time
}

// New is the gallery page.
func New() *Page {
	p := &Page{choice: "b", tags: []string{"red"}}
	p.form = form.New(
		form.NewText("gallery_text", "Text (required)", &p.text).Required(),
		form.NewText("gallery_secret", "Masked text", &p.secret).Masked(),
		form.NewPrivateKey("gallery_key", "Private key, never shown", &p.key),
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
		table.Column[row]{ID: "name", Title: "Name", Fill: true, Text: func(r row) string { return r.name }, Sub: func(row) string { return "a second line" }},
		table.Column[row]{ID: "tags", Title: "Tags", Width: 180, Rank: 1, Tags: func(r row) []table.Chip {
			if r.size%3 != 0 {
				return nil
			}
			return []table.Chip{{Text: "third", Color: "cyan"}, {Text: "chip", Color: "#7c3aed"}}
		}},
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
	).Multi().MaxHeight(260).Menu(func([]row) []stage.Item {
		say := func(*gg.Window) { p.status = "menu" }
		return []stage.Item{{ID: "gallery_ping", Icon: stage.IconVerify, Label: "Check", Do: say}, {ID: "gallery_drop", Icon: stage.IconTrash, Label: "Remove", Danger: true, Line: true, Do: say}}
	})
	p.table.SetItems(rows)
	return p
}

// chips shows a chip in every hue.
func chips() gg.View {
	views := make([]gg.View, len(kit.Hues))
	for i, h := range kit.Hues {
		views[i] = kit.Chip(h, h)
	}
	return wrap(views...)
}

// wrap lines buttons up, wrapping at the width they get.
func wrap(buttons ...gg.View) gg.View {
	return gg.Wrap(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Spacing: gg.SpacingPx(8), Content: buttons}))
}

// avatars shows the initials and the built-in pictures.
func avatars(s *stage.Stage) gg.View {
	views := []gg.View{s.Avatar(stage.Avatar{Name: "Key Master"}, 40)}
	for _, m := range stage.Motifs {
		views = append(views, s.Avatar(stage.Avatar{Motif: m}, 40))
	}
	return wrap(views...)
}

// backdrops shows the patterns behind the pages.
func backdrops(s *stage.Stage) gg.View {
	var views []gg.View
	for _, name := range stage.Backdrops {
		views = append(views, s.BackdropPreview(name, 120, 64))
	}
	return wrap(views...)
}

// View shows every building block once.
func (p *Page) View(w *gg.Window) gg.View {
	say := func(s string) func(*gg.Window) { return func(*gg.Window) { p.status = s } }
	options := []stage.Option{{Value: "a", Label: "Alpha"}, {Value: "b", Label: "Beta"}, {Value: "c", Label: "Gamma"}}
	pick := func(_ *gg.Window, v string) { p.choice = v }
	buttons := wrap(
		kit.Button("gallery_button", "Button", say("button")),
		kit.PrimaryButton("gallery_primary", "Primary", say("primary")),
		kit.Button("gallery_disabled", "Disabled", say("disabled"), kit.Disabled(true)),
		kit.PrimaryButton("gallery_danger", "Delete", say("danger"), kit.Danger()),
		kit.SymbolButton("gallery_symbol", stage.IconReload, "Reload", say("symbol")),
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
		kit.Button(AskID, "Password", func(w *gg.Window) {
			kit.Go(w, func(ctx context.Context) error {
				_, err := kit.AskSecret(ctx, w, "Password", "This needs a password", "wrong password")
				return err
			}, func(*gg.Window, error) { p.status = "password done" })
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
	s, room := stage.New(w), kit.Room(w)
	fields := kit.Within(w, min(room, 640), func() gg.View { return p.form.View(w) })
	rows := kit.Within(w, room, func() gg.View { return p.table.View(w) })
	nothing := crud.NoMatches(s, "gallery_none", room, "query", false, say("cleared"))
	nothing.Height, nothing.Sizing = 360, gg.FixedFixed
	content := []gg.View{
		kit.Muted("Status: " + p.status),
		s.Banner(room, stage.ToneNone, stage.IconInfo, "Banner", "Something about the whole page.", kit.Button("gallery_banner", "Look", say("banner"))),
		s.Banner(room, stage.ToneWarn, stage.IconWarn, "Warning", ""),
		s.Banner(room, stage.ToneBad, stage.IconWarn, "Failure", "With a reason."),
		kit.Cards(
			kit.Card("Buttons", buttons),
			kit.Card("Dialogs", dialogs),
			kit.Card("Texts", kit.Wrapped("Wrapped text"), kit.Muted("Muted text"),
				kit.Path("Path", `C:\Users\someone\AppData\Local\keymaster\keymaster.default.log`)),
			kit.Card("Chips", chips()),
			kit.Card("Logo", stage.Row(0, 24, s.Logo("gallery_logo_small", 24), s.Logo("gallery_logo", 64)), s.Loading("gallery_loading", "Loading", kit.CardWidth-32)),
			kit.Card("Controls",
				s.Segment("gallery_segment", options, p.choice, 0, pick),
				s.Switch("gallery_switch", "Switch", "with a hint", p.check, kit.CardWidth-32, func(*gg.Window) { p.check = !p.check }),
				gg.Row(stage.Bare(gg.ContainerCfg{Height: 40, Sizing: gg.FitFixed, Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: []gg.View{
					s.CheckZone("gallery_zone", "Column of checkboxes", p.check, 40, 40, func(gg.EventCtx) { p.check = !p.check }), kit.Muted("all of its height")}})),
				s.Choosable("gallery_choosable", "Card to choose", 160, 40, p.check, func(*gg.Window) { p.check = !p.check }, kit.Muted("Choosable")),
				s.Hint("gallery_hint", "Explains it after a moment", stage.Row(0, 0, kit.Muted("Hint"))),
				s.Details("gallery_mark", "Mark", []stage.Detail{{Color: s.Good, Label: "good", Value: "3"}, {Color: s.Bad, Label: "bad", Value: "1"}},
					gg.Row(stage.Bare(gg.ContainerCfg{ID: "gallery_mark", Width: 40, Height: 16, Sizing: gg.FixedFixed, Color: s.Accent, Radius: gg.RadiusPx(3)}))),
				s.TextDetails("gallery_cut", "Cut list", []stage.Detail{{Label: "one"}, {Label: "two"}, {Label: "and 3 more"}},
					gg.Row(stage.Bare(gg.ContainerCfg{ID: "gallery_cut", Content: []gg.View{kit.Muted("one, two…")}}))),
				s.MoreButton("gallery_more", "More", []stage.Item{{ID: "gallery_more_entry", Label: "Entry", Do: say("entry")}}, nil),
				s.MenuButton(stage.Button{ID: "gallery_menu", Label: "Menu"}, []stage.Item{{ID: "gallery_entry", Label: "Entry", Do: say("entry")}})),
		),
		s.Section("Parts"),
		s.Fingerprint(stage.Fingerprint{ID: "gallery_print", Value: "SHA256:O0l1Iabcdefghijklmnopqrstuvwxyz0123456789+/", Label: "Fingerprint", Copy: "Copy", Copied: "Copied"}, min(room, 480)),
		s.Switcher("gallery_switcher", "Switcher", 220, 48, false, func() []stage.Item { return []stage.Item{{ID: "gallery_other", Label: "Other", Do: say("other")}} },
			s.Tile(stage.IconData, 28, s.Accent, s.Selected), kit.Muted("Switcher")),
		avatars(s), backdrops(s),
		gg.Column(nothing),
		s.Section("Form"), fields, validate,
		s.Section("Table"), rows,
	}
	return kit.PageScroll(w, "gallery_scroll", content...)
}
