// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// go-gui shows one dialog at a time: opening one replaces the one shown.

// dialogPad is the room around a dialog's content.
const dialogPad = 24

// scrollBeside is the part of it the scrollbar of a [Scroll] is in.
const scrollBeside = 14

// Dialog opens cfg, a custom dialog, in the look all of them share. Its
// width gives way to a narrow window; [Room] is that of its content.
// [AskSecret] can interrupt it.
func Dialog(w *gg.Window, cfg gg.DialogCfg) {
	s := slotOf(w)
	s.cfg, s.own = &cfg, false
	s.open(w)
}

// note is a [Dialog] that is read or answered first: a question of
// [AskSecret] waits until it is closed.
func note(w *gg.Window, cfg gg.DialogCfg) {
	s := slotOf(w)
	s.cfg, s.own = nil, false
	dress(w, cfg)
}

// dress opens cfg in the look of the dialogs.
func dress(w *gg.Window, cfg gg.DialogCfg) {
	s := stage.New(w)
	cfg.DialogType = gg.DialogCustom
	cfg.Width = min(cfg.Width, s.Width-32)
	title := gg.CurrentTheme().TextStyleDef.Bold()
	title.Size = 18
	cfg.TitleTextStyle = title
	cfg.Padding, cfg.SizeBorder, cfg.Radius = gg.NewPadding(dialogPad, dialogPad-scrollBeside, dialogPad, dialogPad), gg.BorderPx(.5), gg.RadiusPx(12)
	view, width := cfg.CustomView, cfg.Width
	cfg.CustomView = func(w *gg.Window) gg.View {
		// the width follows a window that is resized
		room := width - 2*dialogPad
		return gg.Column(stage.Bare(gg.ContainerCfg{Width: room + scrollBeside, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, scrollBeside, 0, 0), Content: []gg.View{stage.Pointed(w, Within(w, room, func() gg.View { return view(w) }))}}))
	}
	stage.ClosePopups(w)
	w.Dialog(cfg)
}

// DialogBody lays the parts of a dialog out under each other. It reaches
// into the dialog's margin, or the scrollbar of a [Scroll] would be cut.
func DialogBody(w *gg.Window, parts ...gg.View) gg.View {
	return gg.Column(gg.ContainerCfg{Width: Room(w) + scrollBeside, Sizing: gg.FixedFit, SizeBorder: gg.NoBorder, Padding: gg.NewPadding(0, scrollBeside, 0, 0), Spacing: gg.SpacingPx(20), Content: parts})
}

// IDs of the buttons of [Message], [Error] and [Confirm].
const (
	OKID  = "kit_ok"
	YesID = "kit_yes"
	NoID  = "kit_no"
)

const askWidth = 440

func dismiss(w *gg.Window) { w.DialogDismiss() }

// Message shows body with an Ok button.
func Message(w *gg.Window, title, body string) {
	note(w, gg.DialogCfg{Title: title, Width: askWidth, FocusID: OKID, CustomView: func(w *gg.Window) gg.View {
		s := stage.New(w)
		return DialogBody(w, s.Paragraph(body, s.Muted, stage.SizeText, false, Room(w)), Buttons(PrimaryButton(OKID, i18n.T("popup.ok"), dismiss)))
	}})
}

// ErrorCopyID is the ID of the button that copies the text of an [Error].
const ErrorCopyID = "kit_error_copy"

// Error shows err, with a button to copy its text.
func Error(w *gg.Window, title string, err error) {
	copied := false
	note(w, gg.DialogCfg{Title: title, Width: 520, FocusID: OKID, CustomView: func(w *gg.Window) gg.View {
		s := stage.New(w)
		icon, label := stage.IconCopy, i18n.T("gui.flow.copy")
		if copied {
			icon, label = stage.IconCheck, i18n.T("gui.flow.copied")
		}
		text := gg.Row(stage.Bare(gg.ContainerCfg{Width: Room(w), Sizing: gg.FixedFit, Color: s.BadArea, Radius: gg.RadiusPx(8), Padding: gg.PadAll(12), Spacing: gg.SpacingPx(10),
			Content: []gg.View{s.Icon(stage.IconWarn, 18, s.Bad), s.Paragraph(err.Error(), s.Bad, stage.SizeText, false, Room(w)-24-28)}}))
		return DialogBody(w, text, Buttons(
			Button(ErrorCopyID, label, func(w *gg.Window) { w.SetClipboard(err.Error()); copied = true }, Icon(icon)),
			PrimaryButton(OKID, i18n.T("popup.ok"), dismiss)))
	}})
}

// Confirm asks a yes/no question; yes runs on Yes. No is the default, so
// Enter does not confirm a destructive step by accident.
func Confirm(w *gg.Window, title, body string, yes func(*gg.Window)) {
	confirm(w, title, body, i18n.T("gui.no"), PrimaryButton(YesID, i18n.T("gui.yes"), func(w *gg.Window) { w.DialogDismiss(); yes(w) }))
}

// ConfirmDanger asks before something that cannot be undone; label is the
// verb on the button that does it.
func ConfirmDanger(w *gg.Window, title, body, label string, yes func(*gg.Window)) {
	confirm(w, title, body, i18n.T("crud.btn_cancel"), PrimaryButton(YesID, label, func(w *gg.Window) { w.DialogDismiss(); yes(w) }, Danger()))
}

func confirm(w *gg.Window, title, body, no string, yes gg.View) {
	note(w, gg.DialogCfg{Title: title, Width: askWidth, FocusID: NoID, CustomView: func(w *gg.Window) gg.View {
		s := stage.New(w)
		return DialogBody(w, s.Paragraph(body, s.Muted, stage.SizeText, false, Room(w)), Buttons(Button(NoID, no, dismiss), yes))
	}})
}

// ChooseCancelID is the ID of the [Choose] dialog's cancel button.
const ChooseCancelID = "kit_choose_cancel"

// ChooseID is the ID of the i-th choice of [Choose].
func ChooseID(i int) string { return "kit_choose_" + strconv.Itoa(i) }

// Choose asks body with a button per choice and Cancel, the default; pick
// gets the index of the choice. Two choices stand beside Cancel, more are
// a list.
func Choose(w *gg.Window, title, body string, choices []string, pick func(w *gg.Window, i int)) {
	choose := func(i int) func(*gg.Window) {
		return func(w *gg.Window) {
			w.DialogDismiss()
			pick(w, i)
		}
	}
	note(w, gg.DialogCfg{Title: title, Width: 480, FocusID: ChooseCancelID, CustomView: func(w *gg.Window) gg.View {
		s, room := stage.New(w), Room(w)
		cancel := Button(ChooseCancelID, i18n.T("crud.btn_cancel"), dismiss)
		text := s.Paragraph(body, s.Muted, stage.SizeText, false, room)
		if len(choices) == 1 {
			return DialogBody(w, text, Buttons(cancel, PrimaryButton(ChooseID(0), choices[0], choose(0))))
		}
		rows := make([]gg.View, len(choices))
		for i, c := range choices {
			rows[i] = s.RowButton(ChooseID(i), c, room-1, 44, false, choose(i), s.Text(s.Short(c, stage.SizeText, true, room-60), s.Colors.Text, stage.SizeText, true), stage.Gap(), s.Icon(stage.IconRight, 16, s.Muted))
		}
		return DialogBody(w, text, gg.Column(s.Card(room, divided(s, rows)...)), Buttons(cancel))
	}})
}

// divided puts lines between rows.
func divided(s *stage.Stage, rows []gg.View) []gg.View {
	var out []gg.View
	for i, r := range rows {
		if i > 0 {
			out = append(out, s.Line())
		}
		out = append(out, r)
	}
	return out
}
