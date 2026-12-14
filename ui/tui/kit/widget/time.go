// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

// FormatTime shows a time in the local zone; the zero time is never.
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return i18n.T("crud.never")
	}
	return t.Local().Format("2006-01-02 15:04")
}
