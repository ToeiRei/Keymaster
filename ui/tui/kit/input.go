// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// scope is one source of bindings in dispatch order.
type scope struct {
	node     *node
	bindings []Binding
}

// scopes lists bindings in dispatch order: capture, focus path leaf to root,
// fallback.
func (a *App) scopes() (capture scope, path []scope, fallback scope) {
	base := a.layers[0].node
	if a.opts.capture != nil && base != nil {
		capture = scope{base, a.opts.capture(base.ctx)}
	}
	for _, n := range slices.Backward(a.focusPath()) {
		s := scope{node: n}
		if k, ok := n.comp.(Keyed); ok {
			s.bindings = k.Bindings(n.ctx)
		}
		path = append(path, s)
	}
	if a.opts.fallback != nil && base != nil {
		fallback = scope{base, a.opts.fallback(base.ctx)}
	}
	return
}

// active reports whether the binding runs on its key.
func (b Binding) active() bool { return b.Do != nil && b.Key.Enabled() }

func matchBinding(k tea.KeyPressMsg, bs []Binding) (Binding, bool) {
	for _, b := range bs {
		if b.active() && key.Matches(k, b.Key) {
			return b, true
		}
	}
	return Binding{}, false
}

func (a *App) dispatchKey(k tea.KeyPressMsg) tea.Cmd {
	capture, path, fallback := a.scopes()
	if b, ok := matchBinding(k, capture.bindings); ok {
		return b.Do(capture.node.ctx)
	}
	for _, s := range path {
		if b, ok := matchBinding(k, s.bindings); ok {
			return b.Do(s.node.ctx)
		}
		if ke, ok := s.node.comp.(KeyEater); ok {
			if handled, cmd := ke.HandleKey(s.node.ctx, k); handled {
				return cmd
			}
		}
	}
	if b, ok := matchBinding(k, fallback.bindings); ok {
		return b.Do(fallback.node.ctx)
	}
	return nil
}

// HelpGroup is the visible bindings of one scope.
type HelpGroup struct {
	Bindings []Binding
	ctx      *Ctx
}

// Run triggers a binding of the group like a key press would.
func (g HelpGroup) Run(b Binding) tea.Cmd {
	if b.Do == nil || g.ctx == nil {
		return nil
	}
	return b.Do(g.ctx)
}

// Help returns the bindings that currently act, most specific scope first.
// A binding whose keys are all taken by an earlier one in dispatch order is
// left out, so help shows exactly what a key press would do.
func (a *App) Help() []HelpGroup {
	capture, path, fallback := a.scopes()
	claimed := map[string]bool{}
	visible := func(s scope) HelpGroup {
		g := HelpGroup{ctx: s.node.ctxOrNil()}
		for _, b := range s.bindings {
			if !b.Key.Enabled() {
				continue
			}
			shadowed := true
			for _, k := range b.Key.Keys() {
				if !claimed[k] {
					shadowed = false
				}
				claimed[k] = true
			}
			if !shadowed && !b.Hidden {
				g.Bindings = append(g.Bindings, b)
			}
		}
		return g
	}

	// capture claims its keys first but is listed last
	captureGroup := visible(capture)
	var groups []HelpGroup
	for _, s := range path {
		groups = append(groups, visible(s))
	}
	groups = append(groups, visible(fallback), captureGroup)
	return slices.DeleteFunc(groups, func(g HelpGroup) bool { return len(g.Bindings) == 0 })
}

func (n *node) ctxOrNil() *Ctx {
	if n == nil {
		return nil
	}
	return n.ctx
}

func (a *App) dispatchMouse(msg tea.MouseMsg) tea.Cmd {
	m := msg.Mouse()
	ev := MouseEvent{Kind: mouseKind(msg), Button: m.Button, Mod: m.Mod}

	l := a.inputLayer()
	hit := a.hit(l.node, m.X, m.Y)
	if hit == nil {
		if ev.Kind == MouseClick && ev.Button == tea.MouseLeft && l != a.layers[0] {
			return a.clickOutside()
		}
		return nil
	}
	// a disabled subtree ignores the mouse; the parent above it gets the event
	for n := hit; n != nil; n = n.parent {
		if disabled(n) {
			hit = n.parent
		}
	}
	if hit == nil {
		return nil
	}
	if ev.Kind == MouseClick {
		// only components that take keys take focus; clicking a header or
		// the key help must not steal it
		for n := hit; n != nil; n = n.parent {
			if focusable(n.comp) {
				a.focusNode(n)
				break
			}
		}
	}
	for n := hit; n != nil; n = n.parent {
		mh, ok := n.comp.(MouseHandler)
		if !ok || n.frame != a.frame {
			continue
		}
		ev.X, ev.Y = m.X-n.x, m.Y-n.y
		if handled, cmd := mh.HandleMouse(n.ctx, ev); handled {
			return cmd
		}
	}
	return nil
}

func mouseKind(msg tea.MouseMsg) MouseKind {
	switch msg.(type) {
	case tea.MouseClickMsg:
		return MouseClick
	case tea.MouseReleaseMsg:
		return MouseRelease
	case tea.MouseWheelMsg:
		return MouseWheel
	}
	return MouseMotion
}

// clickOutside runs the first ClickOutside binding on the layer's focus path,
// leaf to root, after a click outside the layer or on its frame. Capture and
// fallback bindings never run on a click outside.
func (a *App) clickOutside() tea.Cmd {
	_, path, _ := a.scopes()
	for _, s := range path {
		for _, b := range s.bindings {
			if b.ClickOutside && b.active() {
				return b.Do(s.node.ctx)
			}
		}
	}
	return nil
}

func focusable(c Component) bool {
	switch c.(type) {
	case Keyed, KeyEater, Focuser:
		return true
	}
	return false
}

// hit finds the deepest placed node under x,y; later children win overlaps.
func (a *App) hit(n *node, x, y int) *node {
	if n == nil || !n.contains(a.frame, x, y) {
		return nil
	}
	for _, v := range slices.Backward(n.children) {
		if h := a.hit(v, x, y); h != nil {
			return h
		}
	}
	return n
}
