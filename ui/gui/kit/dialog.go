// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// go-gui shows one dialog at a time: opening one replaces the one shown.

// Message shows body with an Ok button.
func Message(w *gg.Window, title, body string) {
	w.Dialog(gg.DialogCfg{DialogType: gg.DialogMessage, Title: title, Body: body})
}

// Error shows err; the user copies its text with Ctrl+C.
func Error(w *gg.Window, title string, err error) {
	w.Dialog(gg.DialogCfg{DialogType: gg.DialogMessage, Title: title, Body: err.Error(), TextStyle: gg.CurrentTheme().TextStyleError})
}

// Confirm asks a yes/no question; yes runs on Yes. No is the default, so
// Enter does not confirm a destructive step by accident.
func Confirm(w *gg.Window, title, body string, yes func(*gg.Window)) {
	w.Dialog(gg.DialogCfg{DialogType: gg.DialogConfirm, Title: title, Body: body, OnOkYes: yes})
}
