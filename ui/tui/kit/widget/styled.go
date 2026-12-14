// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// Styled is a text that draws itself in the theme, e.g. a colored tag, as a
// group title; String is the plain text.
type Styled interface {
	fmt.Stringer
	Styled(st *theme.Styles) string
}

// paint renders s in st, leaving the parts that bring their own style (from
// an SGR sequence to its reset) as they are, so a colored chip keeps its
// color in a highlighted row and the highlight goes on after it.
func paint(st lipgloss.Style, s string) string {
	if !strings.Contains(s, "\x1b[") {
		return st.Render(s)
	}
	var out, plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			out.WriteString(st.Render(plain.String()))
			plain.Reset()
		}
	}
	styled := false
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "\x1b[") {
			if j := strings.IndexByte(s[i:], 'm'); j >= 0 {
				seq := s[i : i+j+1]
				if seq == "\x1b[m" || seq == "\x1b[0m" {
					if styled {
						out.WriteString(seq)
					}
					styled = false
				} else {
					flush()
					out.WriteString(seq)
					styled = true
				}
				i += j + 1
				continue
			}
		}
		if styled {
			out.WriteByte(s[i])
		} else {
			plain.WriteByte(s[i])
		}
		i++
	}
	flush()
	if styled {
		out.WriteString("\x1b[m")
	}
	return out.String()
}
