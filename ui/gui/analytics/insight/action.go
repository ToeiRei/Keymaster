// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file gives actions of the audit log their icons and their results a
// word and a color.

package insight

import (
	"strings"

	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// ActionIcon is the symbol of an action of the audit log.
func ActionIcon(action string) string {
	switch {
	case strings.Contains(action, "deploy"):
		return stage.IconUpload
	case strings.Contains(action, "verif"):
		return stage.IconVerify
	case strings.Contains(action, "rotate"):
		return stage.IconReload
	}
	kind, _, _ := strings.Cut(action, ".")
	for prefix, icon := range map[string]string{"account": stage.IconAccount, "public_key": stage.IconKey, "system_key": stage.IconReload, "rule": stage.IconRule, "link": stage.IconRule,
		"tag": stage.IconTag, "device": stage.IconDevice, "data": stage.IconData} {
		if strings.HasPrefix(kind, prefix) {
			return icon
		}
	}
	return stage.IconLog
}

// ResultLabel is the word for a [Result] and its tone, "" if it says nothing.
func ResultLabel(r string) (string, stage.Tone) {
	switch r {
	case "success":
		return i18n.T("gui.dashboard.result_success"), stage.ToneGood
	case "error", "failed":
		return i18n.T("gui.dashboard.result_failed"), stage.ToneBad
	case "partial":
		return i18n.T("gui.dashboard.result_partial"), stage.ToneWarn
	}
	return "", stage.ToneNone
}
