// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package form

import (
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// Look is how an element draws its parts. Every element takes it from
// [LookOf], so only disabled elements look off; a field waiting for input
// reads as active, just without the accent of the focused one.
type Look struct {
	Label, Value, Decor, Placeholder lipgloss.Style
}

// LookOf is the look of the element c renders.
func LookOf(c *kit.Ctx) Look { return lookFor(c.Theme(), c.Disabled(), c.Focused()) }

func lookFor(st *theme.Styles, disabled, focused bool) Look {
	switch {
	case disabled:
		d := st.ButtonDisabled
		return Look{d, d, d, d}
	case focused:
		return Look{st.SelectedParent.Bold(true), st.Text, st.SelectedParent, st.Muted}
	}
	return Look{st.Text.Bold(true), st.Text, st.Muted, st.Muted}
}

// ValueOr is the style of a value, or of the placeholder shown instead.
func (l Look) ValueOr(empty bool) lipgloss.Style {
	if empty {
		return l.Placeholder
	}
	return l.Value
}
