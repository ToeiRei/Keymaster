// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// Ctx is a mounted component's handle to the runtime.
type Ctx struct {
	app  *App
	node *node
}

func (c *Ctx) ID() ID        { return c.node.id }
func (c *Ctx) App() *App     { return c.app }
func (c *Ctx) Mounted() bool { return c.app.mounted(c.node) }

// Context is cancelled when the component unmounts.
func (c *Ctx) Context() context.Context { return c.node.context }

// Size is the size granted by the last render.
func (c *Ctx) Size() (w, h int) { return c.node.gw, c.node.gh }

func (c *Ctx) Theme() *theme.Styles { return c.app.styles }

// Focused reports whether the component is on the focus path.
func (c *Ctx) Focused() bool {
	return slices.Contains(c.app.focus, c.node)
}

// Disabled reports whether the component or one of its ancestors is disabled.
func (c *Ctx) Disabled() bool {
	for n := c.node; n != nil; n = n.parent {
		if disabled(n) {
			return true
		}
	}
	return false
}

// Render renders a child without telling the runtime where it is placed;
// mouse events over it go to the nearest placed ancestor.
func (c *Ctx) Render(child Component, w, h int) string {
	return c.app.render(child, nil, 0, 0, w, h)
}

// RenderAt renders a child placed at x,y relative to this component, which
// makes it a mouse target.
func (c *Ctx) RenderAt(child Component, x, y, w, h int) string {
	return c.app.render(child, c.node, x, y, w, h)
}

// Go runs fn off the update loop and delivers its result to this component's
// Handle, even when a popup covers it. Results after unmount are dropped.
func (c *Ctx) Go(fn func(ctx context.Context) tea.Msg) tea.Cmd {
	ctx := c.node.context
	return wrap(c.node.id, func() tea.Msg { return fn(ctx) })
}

// Send delivers msg to this component's Handle.
func (c *Ctx) Send(msg tea.Msg) tea.Cmd {
	return wrap(c.node.id, func() tea.Msg { return msg })
}

// Emit broadcasts msg to every mounted component.
func (c *Ctx) Emit(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

// Open opens comp in a new layer on top. The layer is added right after the
// current update, not via a message round trip.
func (c *Ctx) Open(comp Component, opts ...LayerOpt) LayerID {
	return c.app.openLayer(c.node.id, comp, opts)
}

// OpenFor opens comp in a new layer; when the popup calls [Ctx.Resolve] with
// a T, onResult runs if the opener is still mounted.
func OpenFor[T any](c *Ctx, comp Component, onResult func(T) tea.Cmd, opts ...LayerOpt) LayerID {
	owner := c.node
	app := c.app
	resolve := func(result any, resolved bool) tea.Cmd {
		v, ok := result.(T)
		// a nil result is the zero T, e.g. a nil error
		ok = ok || result == nil
		if !resolved || !ok || !app.mounted(owner) {
			return nil
		}
		return onResult(v)
	}
	onClose := func(l *layer) { l.onClose = resolve }
	return c.app.openLayer(owner.id, comp, append([]LayerOpt{onClose}, opts...))
}

// Close closes the layer this component lives in.
func (c *Ctx) Close() {
	if c.node.layer != nil {
		c.app.closeLayer(c.node.layer.id, nil, false)
	}
}

// Resolve closes the own layer and hands v to the opener (see [OpenFor]).
func (c *Ctx) Resolve(v any) {
	if c.node.layer != nil {
		c.app.closeLayer(c.node.layer.id, v, true)
	}
}

// CloseLayer closes a layer by id, e.g. one this component opened.
func (c *Ctx) CloseLayer(id LayerID) { c.app.closeLayer(id, nil, false) }

// Focus moves focus to this component via the ancestors' [FocusSetter]s.
func (c *Ctx) Focus() { c.app.focusNode(c.node) }

// Nearest returns the closest ancestor (or self) of type T, e.g. a router.
func Nearest[T any](c *Ctx) (T, bool) {
	for n := c.node; n != nil; n = n.parent {
		if t, ok := n.comp.(T); ok {
			return t, true
		}
	}
	var zero T
	return zero, false
}

func (a *App) render(child Component, parent *node, x, y, w, h int) string {
	if child == nil || w <= 0 || h <= 0 {
		return ""
	}
	n := a.byComp[child]
	if n == nil {
		// not mounted yet; render detached
		n = &node{comp: child, context: a.context}
		n.ctx = &Ctx{a, n}
	}
	n.gw, n.gh = w, h
	if parent != nil && parent.frame == a.frame {
		n.x, n.y, n.w, n.h, n.frame = parent.x+x, parent.y+y, w, h, a.frame
	}
	return lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(child.Render(n.ctx, w, h))
}

func (a *App) focusNode(n *node) {
	for child, p := n, n.parent; p != nil; child, p = p, p.parent {
		if fs, ok := p.comp.(FocusSetter); ok {
			fs.FocusChild(child.comp)
		}
	}
}
