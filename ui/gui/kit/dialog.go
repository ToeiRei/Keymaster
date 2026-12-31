// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
)

// go-gui shows one dialog at a time: opening one replaces the one shown.

// builtIn opens a dialog without a view of ours.
func builtIn(w *gg.Window, cfg gg.DialogCfg) {
	s := slotOf(w)
	s.cfg, s.own = nil, false
	w.Dialog(cfg)
}

// Message shows body with an Ok button.
func Message(w *gg.Window, title, body string) {
	builtIn(w, gg.DialogCfg{DialogType: gg.DialogMessage, Title: title, Body: body})
}

// Error shows err; the user copies its text with Ctrl+C.
func Error(w *gg.Window, title string, err error) {
	builtIn(w, gg.DialogCfg{DialogType: gg.DialogMessage, Title: title, Body: err.Error(), TextStyle: gg.CurrentTheme().TextStyleError})
}

// Confirm asks a yes/no question; yes runs on Yes. No is the default, so
// Enter does not confirm a destructive step by accident.
func Confirm(w *gg.Window, title, body string, yes func(*gg.Window)) {
	builtIn(w, gg.DialogCfg{DialogType: gg.DialogConfirm, Title: title, Body: body, OnOkYes: yes})
}

// IDs of the [Choose] dialog's buttons.
const ChooseCancelID = "kit_choose_cancel"

// ChooseID is the ID of the i-th choice of [Choose].
func ChooseID(i int) string { return "kit_choose_" + strconv.Itoa(i) }

// Choose asks body with a button per choice and Cancel, the default; pick
// gets the index of the choice.
func Choose(w *gg.Window, title, body string, choices []string, pick func(w *gg.Window, i int)) {
	Dialog(w, gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      title,
		Width:      520,
		FocusID:    ChooseCancelID,
		CustomView: func(*gg.Window) gg.View {
			buttons := []gg.View{Button(ChooseCancelID, i18n.T("crud.btn_cancel"), func(w *gg.Window) { w.DialogDismiss() })}
			for i, c := range choices {
				buttons = append(buttons, Button(ChooseID(i), c, func(w *gg.Window) {
					w.DialogDismiss()
					pick(w, i)
				}))
			}
			content := []gg.View{Wrapped(body), Buttons(buttons...)}
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: content})
		},
	})
}
