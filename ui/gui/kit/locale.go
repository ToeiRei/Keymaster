// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Locale is go-gui's locale for the current language: dates and numbers
// from go-gui's preset, the texts of its own buttons from our translations.
func Locale() gg.Locale {
	l := gg.LocaleEnUS
	if strings.HasPrefix(i18n.GetLang(), "de") {
		l = gg.LocaleDeDE
	}
	l.StrOK = i18n.T("popup.ok")
	l.StrCancel = i18n.T("crud.btn_cancel")
	l.StrYes = i18n.T("gui.yes")
	l.StrNo = i18n.T("gui.no")
	l.StrSave = i18n.T("crud.btn_save")
	l.StrDelete = i18n.T("crud.delete")
	l.StrReset = i18n.T("crud.btn_reset")
	l.StrSubmit = i18n.T("deploy.op_submit")
	return l
}
