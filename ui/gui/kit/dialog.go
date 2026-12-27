// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// go-gui shows one dialog at a time: opening one replaces the one shown.

// dialogPad is the room around a dialog's content.
const dialogPad = 24

// scrollBeside is the part of it the scrollbar of a [Scroll] is in.
const scrollBeside = 14

// Leave tells whether a click beside a dialog closes it now, like Esc does. nil
// blocks: only its buttons and Esc end the dialog, and a click beside it points
// at it.
type Leave func() bool

// ClickAway is the [Leave] of a dialog one only reads, or that loses nothing.
func ClickAway() bool { return true }

// Dialog opens cfg, a custom dialog, in the look all of them share, over the
// darkened window. Its width gives way to a narrow window; [Room] is that of
// its content. [AskSecret] can interrupt it.
//
// leave is [ClickAway] for what one reads, nil for what must be answered or
// still runs, and for a form whether nothing was entered yet.
func Dialog(w *gg.Window, cfg gg.DialogCfg, leave Leave) {
	s := slotOf(w)
	s.cfg, s.leave, s.own = &cfg, leave, false
	s.open(w)
}

// note is a [Dialog] that is read or answered first: a question of
// [AskSecret] waits until it is closed.
func note(w *gg.Window, cfg gg.DialogCfg, leave Leave) {
	s := slotOf(w)
	s.cfg, s.leave, s.own = nil, nil, false
	dress(w, cfg, leave)
}

// nudged is set for a moment after a click beside a blocking dialog.
const nudged = "kit.dialog.nudged"

// dress opens cfg in the look of the dialogs. go-gui's dialog is as large as
// the window and darkens it; the card in its middle is the dialog one sees.
func dress(w *gg.Window, cfg gg.DialogCfg, leave Leave) {
	view, width, name, cancel := cfg.CustomView, cfg.Width, cfg.Title, cfg.OnCancelNo
	cfg.DialogType, cfg.Title, cfg.Width = gg.DialogCustom, "", 0
	cfg.MinWidth, cfg.MaxWidth = gg.Some[float32](0), gg.Some[float32](1<<20)
	cfg.Color, cfg.Padding, cfg.SizeBorder, cfg.Radius = gg.ColorTransparent, gg.NoPadding, gg.NoBorder, gg.NoRadius
	beside := func(ctx gg.EventCtx) {
		ctx.Consume()
		if leave != nil && leave() {
			ctx.Window.DialogDismiss()
			if cancel != nil {
				cancel(ctx.Window)
			}
			return
		}
		nudge(ctx.Window)
	}
	draw := func(w *gg.Window, p float32) gg.View {
		s := stage.New(w)
		ww, wh := w.WindowSize()
		// both follow a window that is resized
		wide := min(width, float32(ww)-32)
		room := wide - 2*dialogPad
		card := gg.ContainerCfg{Width: wide, Sizing: gg.FixedFit, Padding: gg.NewPadding(dialogPad, dialogPad-scrollBeside, dialogPad, dialogPad), Spacing: gg.SpacingPx(14),
			Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(stage.DialogRadius), Shadow: &gg.BoxShadow{Color: gg.RGBA(0, 0, 0, 70), OffsetY: 12, BlurRadius: 36},
			A11YCfg: gg.A11YCfg{A11YLabel: name},
			// what is in the card is not beside it
			OnClick: func(ctx gg.EventCtx) { ctx.Consume() }}
		if on, _ := gg.StateMap[string, bool](w, nudged, 1).Get(nudged); on {
			card.ColorBorder, card.SizeBorder = s.Accent, gg.BorderPx(1.5)
		}
		if name != "" {
			card.Content = append(card.Content, s.Paragraph(name, s.Colors.Text, 18, true, room))
		}
		card.Content = append(card.Content, gg.Column(stage.Bare(gg.ContainerCfg{Width: room + scrollBeside, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, scrollBeside, 0, 0),
			Content: []gg.View{Within(w, room, func() gg.View { return view(w) })}})))
		// it steps forward while the window behind it goes dark
		stage.Enter(&card, p, 8, .97)
		return stage.Pointed(w, gg.Column(stage.Bare(gg.ContainerCfg{Width: float32(ww), Height: float32(wh), Sizing: gg.FixedFixed, Color: s.Dim.WithOpacity(p), Radius: gg.NoRadius,
			HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, OnClick: beside, Content: []gg.View{gg.Column(card)}})))
	}
	cfg.CustomView = func(w *gg.Window) gg.View {
		stage.FreshSave(w)
		// see [Leaving]
		leavingOf(w).Set(leaving, draw)
		return draw(w, stage.Move(w, entered, 1, stage.Swift))
	}
	stage.ClosePopups(w)
	if !w.DialogIsVisible() {
		stage.Begin(w, entered)
	}
	w.Dialog(cfg)
}

// entered is how far the open dialog has come.
const entered = "kit.dialog"

// nudge points at the open dialog for a moment.
func nudge(w *gg.Window) {
	gg.StateMap[string, bool](w, nudged, 1).Set(nudged, true)
	w.AnimationAdd(&gg.Animate{AnimID: nudged, Delay: 350 * time.Millisecond, Callback: func(_ *gg.Animate, w *gg.Window) {
		gg.StateMap[string, bool](w, nudged, 1).Set(nudged, false)
	}})
	w.InvalidateLayout()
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
	}}, ClickAway)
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
		text := gg.Row(stage.Edged(stage.Bare(gg.ContainerCfg{Width: Room(w), Sizing: gg.FixedFit, Color: s.BadArea, Radius: gg.RadiusPx(8), Padding: gg.PadAll(12), Spacing: gg.SpacingPx(10),
			Content: []gg.View{s.Icon(stage.IconWarn, 18, s.Bad), s.Paragraph(err.Error(), s.Bad, stage.SizeText, false, Room(w)-24-28)}}), s.Bad))
		return DialogBody(w, text, Buttons(
			Button(ErrorCopyID, label, func(w *gg.Window) { w.SetClipboard(err.Error()); copied = true }, Icon(icon)),
			PrimaryButton(OKID, i18n.T("popup.ok"), dismiss)))
	}}, nil)
}

// Confirm asks a yes/no question; yes runs on Yes. No is the default, so
// Enter does not confirm a destructive step by accident.
func Confirm(w *gg.Window, title, body string, yes func(*gg.Window)) {
	confirm(w, title, body, i18n.T("gui.no"), PrimaryButton(YesID, i18n.T("gui.yes"), func(w *gg.Window) { w.DialogDismiss(); yes(w) }), ClickAway)
}

// ConfirmDanger asks before something that cannot be undone; label is the
// verb on the button that does it.
func ConfirmDanger(w *gg.Window, title, body, label string, yes func(*gg.Window)) {
	confirm(w, title, body, i18n.T("crud.btn_cancel"), PrimaryButton(YesID, label, func(w *gg.Window) { w.DialogDismiss(); yes(w) }, Danger()), nil)
}

func confirm(w *gg.Window, title, body, no string, yes gg.View, leave Leave) {
	note(w, gg.DialogCfg{Title: title, Width: askWidth, FocusID: NoID, CustomView: func(w *gg.Window) gg.View {
		s := stage.New(w)
		return DialogBody(w, s.Paragraph(body, s.Muted, stage.SizeText, false, Room(w)), Buttons(Button(NoID, no, dismiss), yes))
	}}, leave)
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
			rows[i] = s.ListRow(ChooseID(i), c, room, 44, choose(i), s.Text(s.Short(c, stage.SizeText, true, room-60), s.Colors.Text, stage.SizeText, true), stage.Gap(), s.Icon(stage.IconRight, 16, s.Muted))
		}
		return DialogBody(w, text, gg.Column(s.Sheet(room, "", nil, rows...)), Buttons(cancel))
	}}, ClickAway)
}
