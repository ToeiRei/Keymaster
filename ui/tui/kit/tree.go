// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
)

type node struct {
	id       ID
	comp     Component
	parent   *node
	layer    *layer
	children []*node
	ctx      *Ctx
	context  context.Context
	cancel   context.CancelFunc

	// size granted by the last render
	gw, gh int
	// screen rect of the last frame; only valid when frame == App.frame
	x, y, w, h int
	frame      uint64
}

func (n *node) contains(frame uint64, x, y int) bool {
	return n.frame == frame && x >= n.x && y >= n.y && x < n.x+n.w && y < n.y+n.h
}

// reconcile mounts components that appeared in the tree and unmounts the ones
// that left it, until the tree is stable (Mount may add children).
func (a *App) reconcile() tea.Cmd {
	var cmds []tea.Cmd
	for range 16 {
		seen := make(map[*node]bool, len(a.byID))
		var added []*node
		for _, l := range a.layers {
			l.node = a.sync(l.root, nil, l, seen, &added)
		}

		var removed []*node
		for _, n := range a.byID {
			if !seen[n] {
				removed = append(removed, n)
			}
		}
		for _, n := range removed {
			a.unmount(n)
		}
		for _, n := range added {
			if m, ok := n.comp.(Mounter); ok {
				cmds = append(cmds, m.Mount(n.ctx))
			}
		}

		if len(added) == 0 && len(removed) == 0 {
			break
		}
	}
	return tea.Batch(cmds...)
}

func (a *App) sync(comp Component, parent *node, l *layer, seen map[*node]bool, added *[]*node) *node {
	if comp == nil {
		return nil
	}
	n := a.byComp[comp]
	if n != nil && seen[n] {
		// a component can only live at one place in the tree
		return nil
	}
	if n == nil {
		n = a.newNode(comp)
		*added = append(*added, n)
	}
	n.parent, n.layer = parent, l
	seen[n] = true

	n.children = n.children[:0]
	if ct, ok := comp.(Container); ok {
		for _, child := range ct.Children() {
			if cn := a.sync(child, n, l, seen, added); cn != nil {
				n.children = append(n.children, cn)
			}
		}
	}
	return n
}

func (a *App) newNode(comp Component) *node {
	a.lastID++
	ctx, cancel := context.WithCancel(a.context)
	n := &node{id: a.lastID, comp: comp, context: ctx, cancel: cancel}
	n.ctx = &Ctx{a, n}
	a.byComp[comp] = n
	a.byID[n.id] = n
	return n
}

func (a *App) unmount(n *node) {
	if u, ok := n.comp.(Unmounter); ok {
		u.Unmount(n.ctx)
	}
	n.cancel()
	delete(a.byComp, n.comp)
	delete(a.byID, n.id)
}

func (a *App) mounted(n *node) bool {
	return n != nil && a.byID[n.id] == n
}

// chain follows FocusedChild from the layer root down to the leaf.
func (a *App) chain(l *layer) []*node {
	var path []*node
	for n := l.node; n != nil; {
		path = append(path, n)
		ct, ok := n.comp.(Container)
		if !ok {
			break
		}
		next := a.byComp[ct.FocusedChild()]
		if next == nil || next.parent != n {
			break
		}
		n = next
	}
	return path
}

// inputLayer is the topmost layer that takes focus.
func (a *App) inputLayer() *layer {
	for i := len(a.layers) - 1; i > 0; i-- {
		if a.layers[i].modal {
			return a.layers[i]
		}
	}
	return a.layers[0]
}

// focusPath is the input layer's chain up to the first disabled node.
func (a *App) focusPath() []*node {
	path := a.chain(a.inputLayer())
	for i, n := range path {
		if disabled(n) {
			return path[:i]
		}
	}
	return path
}

func disabled(n *node) bool {
	d, ok := n.comp.(Disabler)
	return ok && d.IsDisabled()
}

// updateFocus tells components that entered or left the focus path.
func (a *App) updateFocus() {
	next := a.focusPath()
	inNext := make(map[*node]bool, len(next))
	for _, n := range next {
		inNext[n] = true
	}
	inPrev := make(map[*node]bool, len(a.focus))
	for _, n := range slices.Backward(a.focus) {

		inPrev[n] = true
		if !inNext[n] && a.mounted(n) {
			if f, ok := n.comp.(Focuser); ok {
				f.Blurred(n.ctx)
			}
		}
	}
	for _, n := range next {
		if !inPrev[n] {
			if f, ok := n.comp.(Focuser); ok {
				f.Focused(n.ctx)
			}
		}
	}
	a.focus = next
}

// walk visits every mounted node, bottom layer first, parents before children.
func (a *App) walk() []*node {
	nodes := make([]*node, 0, len(a.byID))
	var visit func(n *node)
	visit = func(n *node) {
		nodes = append(nodes, n)
		for _, c := range n.children {
			visit(c)
		}
	}
	for _, l := range a.layers {
		if l.node != nil {
			visit(l.node)
		}
	}
	return nodes
}
