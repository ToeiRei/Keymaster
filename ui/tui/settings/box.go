// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package settings

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/tiles"
)

// focusable is a form of a box, as the page moves focus between them.
type focusable interface {
	kit.Component
	FocusFirst()
	FocusLast()
}

// box frames a form of the page under a title.
type box struct {
	title fmt.Stringer
	form  focusable
	// keys reports whether the form has anything to focus
	keys bool
}

// [box] implements [kit.Component]
var _ kit.Component = (*box)(nil)

// [box] implements [kit.Container]
var _ kit.Container = (*box)(nil)

func newBox[T any](title fmt.Stringer, f *form.Form[T], keys bool) *box {
	return &box{title, f, keys}
}

func (b *box) Children() []kit.Component { return []kit.Component{b.form} }

func (b *box) FocusedChild() kit.Component {
	if b.keys {
		return b.form
	}
	return nil
}

// naturalWidth is the width the box needs for its form at most w wide.
func (b *box) naturalWidth(c *kit.Ctx, w int) int {
	return lipgloss.Width(c.Render(b.form, max(1, w-4), 1000)) + 4
}

// Render draws the form w-4 wide inside the frame.
func (b *box) Render(c *kit.Ctx, w, h int) string {
	inner := c.RenderAt(b.form, 2, 1, max(1, w-4), max(1, h-2))
	return tiles.Frame(c.Theme(), b.title.String(), strings.Split(inner, "\n"), w)
}
