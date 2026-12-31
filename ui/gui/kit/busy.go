// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"context"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
)

// BusyCancelID is the ID of the [Busy] dialog's cancel button.
const BusyCancelID = "kit_busy_cancel"

// Busy runs work off the frame thread behind a dialog with title and a
// Cancel button, which cancels work's context; done gets work's error once
// the dialog is closed, and may open the next one.
func Busy(w *gg.Window, title string, work func(context.Context) error, done func(*gg.Window, error)) {
	ctx, cancel := context.WithCancel(w.Ctx())
	cancelling := false
	stop := func() { cancelling = true; cancel() }
	Dialog(w, gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      title,
		Width:      420,
		FocusID:    BusyCancelID,
		OnCancelNo: func(*gg.Window) { stop() },
		CustomView: func(*gg.Window) gg.View {
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: []gg.View{
				gg.ProgressBar(gg.ProgressBarCfg{ID: "kit_busy_bar", Indefinite: true, Sizing: gg.FillFixed, Height: 6,
					A11YCfg: gg.A11YCfg{A11YLabel: title}}),
				Buttons(Button(BusyCancelID, i18n.T("crud.btn_cancel"), func(*gg.Window) { stop() }, Disabled(cancelling))),
			}})
		},
	})
	Go(w, func(context.Context) error { return work(ctx) }, func(w *gg.Window, err error) {
		cancel()
		if w.DialogIsVisible() {
			w.DialogDismiss()
		}
		done(w, err)
	})
}
