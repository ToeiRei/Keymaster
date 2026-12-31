// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws a key fingerprint in groups that are easy to compare, with
// a button to copy it.

package stage

import (
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Fingerprint is that of a key, to be compared with another one.
type Fingerprint struct {
	ID string
	// Value is as ssh-keygen writes it, such as SHA256:abc….
	Value string
	// Label names it, Copy its button that copies the whole value, and
	// Copied tells that it did.
	Label, Copy, Copied string
}

// one group of a fingerprint is as long as one can keep in mind
const (
	printGroup, printSize = 4, 15
	printGap              = 14
)

// Fingerprint draws f in width: in groups of the fixed font, each at its place
// in a grid, with the digits in another color, so that 0 and O, 1 and l are
// not taken for each other.
func (s *Stage) Fingerprint(f Fingerprint, width float32) gg.View {
	kind, code, ok := strings.Cut(f.Value, ":")
	if !ok {
		kind, code = "", f.Value
	}
	st := gg.CurrentTheme().TextStyleDef
	st.Family, st.Size = gg.CurrentTheme().Cfg.MonoFontFamily, printSize
	cell := s.measure(strings.Repeat("0", printGroup), st)
	var groups []gg.View
	for len(code) > 0 {
		n := min(printGroup, len(code))
		groups = append(groups, gg.Row(Bare(gg.ContainerCfg{Width: cell, Sizing: gg.FixedFit, Spacing: gg.NoSpacing, Content: s.runs(code[:n], st)})))
		code = code[n:]
	}
	per := max(1, int((width+printGap)/(cell+printGap)))
	if per < len(groups) {
		// lines of an even number of groups are easier to keep apart
		per = max(1, min(per-per%2, (len(groups)+1)/2))
	}
	var lines []gg.View
	for len(groups) > 0 {
		n := min(per, len(groups))
		lines = append(lines, Row(0, printGap, groups[:n]...))
		groups = groups[n:]
	}
	label := strings.TrimSpace(f.Label + "  " + kind)
	head := []gg.View{s.Text(label, s.Muted, SizeSmall, false), Gap()}
	if f.Copy != "" {
		head = append(head, s.CopyTool(f.ID+"_copy", f.Value, f.Copy, f.Copied))
	}
	return gg.Column(Bare(gg.ContainerCfg{ID: f.ID, Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(6), A11YRole: gg.AccessRoleGroup, A11YCfg: gg.A11YCfg{A11YLabel: f.Label, A11YDescription: f.Value},
		Content: []gg.View{Row(width, 8, head...), Column(width, 6, lines...)}}))
}

// CopyTool is a [Stage.Tool] that copies value; label says so, done that it has.
func (s *Stage) CopyTool(id, value, label, done string) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		copied := gg.StateMap[string, string](w, "stage.copied", 1)
		icon, text := IconCopy, label
		if last, _ := copied.Get("stage.copied"); last == value {
			icon, text = IconCheck, done
		}
		return s.Tool(id, icon, text, func(w *gg.Window) {
			w.SetClipboard(value)
			copied.Set("stage.copied", value)
		})
	})
}

// runs is text with its digits, letters and signs in a color each.
func (s *Stage) runs(text string, st gg.TextStyle) []gg.View {
	kind := func(c byte) gg.Color {
		switch {
		case c >= '0' && c <= '9':
			return s.Accent
		case c == '+' || c == '/' || c == '=':
			return s.Warn
		}
		return s.Colors.Text
	}
	var views []gg.View
	for from, i := 0, 1; i <= len(text); i++ {
		if i < len(text) && kind(text[i]) == kind(text[from]) {
			continue
		}
		st.Color = kind(text[from])
		views = append(views, gg.Text(gg.TextCfg{Text: text[from:i], TextStyle: st, Mode: gg.TextModeSingleLine}))
		from = i
	}
	return views
}
