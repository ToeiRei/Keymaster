// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// Label is static text, wrapped to the width.
type Label struct{ text fmt.Stringer }

// [Label] implements [Element]
var _ Element = (*Label)(nil)

// [Label] implements [Sizer]
var _ Sizer = (*Label)(nil)

func NewLabel(text fmt.Stringer) *Label { return &Label{text} }

func (l *Label) Elements() []Element { return []Element{l} }

func (l *Label) Value() any      { return nil }
func (l *Label) SetValue(any)    {}
func (l *Label) Reset()          {}
func (l *Label) Focusable() bool { return false }

func (l *Label) NaturalWidth() int { return lipgloss.Width(str(l.text)) }

func (l *Label) Render(c *kit.Ctx, w, h int) string {
	return c.Theme().Text.Width(w).Render(str(l.text))
}

// Spacer is an empty row of the given height.
type Spacer struct{ height int }

// [Spacer] implements [Element]
var _ Element = (*Spacer)(nil)

// [Spacer] implements [Sizer]
var _ Sizer = (*Spacer)(nil)

func NewSpacer(height int) *Spacer { return &Spacer{height} }

func (s *Spacer) Elements() []Element { return []Element{s} }

func (s *Spacer) Value() any        { return nil }
func (s *Spacer) SetValue(any)      {}
func (s *Spacer) Reset()            {}
func (s *Spacer) Focusable() bool   { return false }
func (s *Spacer) NaturalWidth() int { return 1 }

func (s *Spacer) Render(c *kit.Ctx, w, h int) string {
	return strings.Repeat("\n", max(0, s.height-1)) + " "
}

// Hidden carries a value without showing it, e.g. a record's id.
type Hidden struct {
	id    string
	value any
}

// [Hidden] implements [Element]
var _ Element = (*Hidden)(nil)

// [Hidden] implements [Sizer]
var _ Sizer = (*Hidden)(nil)

func NewHidden(id string) *Hidden { return &Hidden{id: id} }

func (hv *Hidden) Elements() []Element { return []Element{hv} }

func (hv *Hidden) ID() string { return hv.id }

func (hv *Hidden) Value() any                         { return hv.value }
func (hv *Hidden) SetValue(v any)                     { hv.value = v }
func (hv *Hidden) Reset()                             { hv.value = nil }
func (hv *Hidden) Focusable() bool                    { return false }
func (hv *Hidden) NaturalWidth() int                  { return 0 }
func (hv *Hidden) Render(c *kit.Ctx, w, h int) string { return "" }

// Heading is a section title.
type Heading struct{ text fmt.Stringer }

// [Heading] implements [Element]
var _ Element = (*Heading)(nil)

// [Heading] implements [Sizer]
var _ Sizer = (*Heading)(nil)

func NewHeading(text fmt.Stringer) *Heading { return &Heading{text} }

func (hd *Heading) Elements() []Element { return []Element{hd} }

func (hd *Heading) Value() any        { return nil }
func (hd *Heading) SetValue(any)      {}
func (hd *Heading) Reset()            {}
func (hd *Heading) Focusable() bool   { return false }
func (hd *Heading) NaturalWidth() int { return ansi.StringWidth(str(hd.text)) }

func (hd *Heading) Render(c *kit.Ctx, w, h int) string {
	return c.Theme().SectionTitle.Render(ansi.Truncate(str(hd.text), w, "…"))
}

// Separator is a horizontal rule across the row, in the color of Styles.Rule.
type Separator struct{}

// [Separator] implements [Element]
var _ Element = (*Separator)(nil)

// [Separator] implements [Sizer]
var _ Sizer = (*Separator)(nil)

func NewSeparator() *Separator { return &Separator{} }

func (s *Separator) Elements() []Element { return []Element{s} }

func (s *Separator) Value() any        { return nil }
func (s *Separator) SetValue(any)      {}
func (s *Separator) Reset()            {}
func (s *Separator) Focusable() bool   { return false }
func (s *Separator) NaturalWidth() int { return 1 }

func (s *Separator) Render(c *kit.Ctx, w, h int) string {
	line := lipgloss.NewStyle().Foreground(c.Theme().Rule.GetBorderTopForeground())
	return line.Render(strings.Repeat("─", max(0, w)))
}
