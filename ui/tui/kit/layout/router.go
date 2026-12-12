// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package layout

import (
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// Router is a page stack. The top page is shown and focused; pages below stay
// mounted, so their pending results still arrive. Pages reach it via
// kit.Nearest[*layout.Router](c).
type Router struct {
	// Guard asks before [Router.Leave] throws away unsaved changes and calls
	// discard to go ahead. Without it, leaving never asks.
	Guard func(c *kit.Ctx, discard func() tea.Cmd) tea.Cmd

	pages []kit.Component
}

// [Router] implements [kit.Component]
var _ kit.Component = (*Router)(nil)

// [Router] implements [kit.Container]
var _ kit.Container = (*Router)(nil)

// [Router] implements [kit.Guarded]
var _ kit.Guarded = (*Router)(nil)

func NewRouter(initial kit.Component) *Router {
	return &Router{pages: []kit.Component{initial}}
}

func (r *Router) Push(page kit.Component) { r.pages = append(r.pages, page) }

// Pop removes the top page unless it is the last one.
func (r *Router) Pop() bool {
	if len(r.pages) <= 1 {
		return false
	}
	r.pages = r.pages[:len(r.pages)-1]
	return true
}

// Replace swaps the top page.
func (r *Router) Replace(page kit.Component) { r.pages[len(r.pages)-1] = page }

// Reset drops all pages and shows page.
func (r *Router) Reset(page kit.Component) { r.pages = []kit.Component{page} }

// Unsaved reports unsaved changes on any page (see [kit.Guarded]).
func (r *Router) Unsaved() bool { return kit.Unsaved(r.pages...) }

// Leave runs then, after asking the [Router.Guard] if a page has unsaved
// changes.
func (r *Router) Leave(c *kit.Ctx, then func() tea.Cmd) tea.Cmd {
	if r.Guard == nil || !r.Unsaved() {
		return then()
	}
	return r.Guard(c, then)
}

// Navigate replaces all pages with page, guarded like [Router.Leave].
func (r *Router) Navigate(c *kit.Ctx, page kit.Component) tea.Cmd {
	return r.Leave(c, func() tea.Cmd { r.Reset(page); return nil })
}

func (r *Router) Depth() int         { return len(r.pages) }
func (r *Router) Top() kit.Component { return r.pages[len(r.pages)-1] }

func (r *Router) Children() []kit.Component   { return r.pages }
func (r *Router) FocusedChild() kit.Component { return r.Top() }

func (r *Router) Render(c *kit.Ctx, w, h int) string {
	return c.RenderAt(r.Top(), 0, 0, w, h)
}
