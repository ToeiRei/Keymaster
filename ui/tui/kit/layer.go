// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// LayerID identifies an open layer (popup).
type LayerID uint64

type layer struct {
	id         LayerID
	root       Component
	node       *node
	owner      ID
	modal      bool
	framed     bool
	fullscreen bool
	onClose    func(result any, resolved bool) tea.Cmd
}

type LayerOpt func(l *layer)

// NonModal layers are drawn on top but never take focus or keys.
func NonModal() LayerOpt { return func(l *layer) { l.modal = false } }

// Unframed layers are drawn without the themed popup frame.
func Unframed() LayerOpt { return func(l *layer) { l.framed = false } }

// Fullscreen layers fill the whole window instead of fitting their content.
func Fullscreen() LayerOpt { return func(l *layer) { l.fullscreen = true } }

// OnClose runs when the layer closes, resolved or not.
func OnClose(fn func() tea.Cmd) LayerOpt {
	return func(l *layer) {
		prev := l.onClose
		l.onClose = func(result any, resolved bool) tea.Cmd {
			var cmd tea.Cmd
			if prev != nil {
				cmd = prev(result, resolved)
			}
			return tea.Batch(cmd, fn())
		}
	}
}

func (a *App) openLayer(owner ID, root Component, opts []LayerOpt) LayerID {
	a.lastLayer++
	l := &layer{id: a.lastLayer, root: root, owner: owner, modal: true, framed: true}
	for _, opt := range opts {
		opt(l)
	}
	a.enqueue(func() tea.Cmd {
		a.layers = append(a.layers, l)
		return nil
	})
	return l.id
}

func (a *App) closeLayer(id LayerID, result any, resolved bool) {
	a.enqueue(func() tea.Cmd {
		i := slices.IndexFunc(a.layers, func(l *layer) bool { return l.id == id })
		if i <= 0 {
			return nil
		}
		l := a.layers[i]
		a.layers = slices.Delete(a.layers, i, i+1)
		if l.onClose == nil {
			return nil
		}
		return l.onClose(result, resolved)
	})
}

// LayerOpen reports whether the layer is still open.
func (a *App) LayerOpen(id LayerID) bool {
	return slices.ContainsFunc(a.layers, func(l *layer) bool { return l.id == id })
}

// Layers returns the number of open popups.
func (a *App) Layers() int { return len(a.layers) - 1 }
