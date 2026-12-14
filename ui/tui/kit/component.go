// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package kit is the component runtime of the TUI. A single [App] is the only
// tea.Model; components are pointer types implementing [Component] plus any of
// the optional interfaces below. Focus, key help and the window title are
// derived from the component tree on demand instead of being announced.
package kit

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// Component is the only mandatory interface. Render must not mutate state;
// w and h are the space the parent grants.
type Component interface {
	Render(c *Ctx, w, h int) string
}

// Mounter is called once when the component enters the tree.
type Mounter interface {
	Mount(c *Ctx) tea.Cmd
}

// Unmounter is called once when the component leaves the tree. Its
// [Ctx.Context] is cancelled right after.
type Unmounter interface {
	Unmount(c *Ctx)
}

// Handler receives messages addressed to the component ([Ctx.Go], [Ctx.Send])
// and every broadcast message, regardless of focus or layer.
type Handler interface {
	Handle(c *Ctx, msg tea.Msg) tea.Cmd
}

// Keyed declares key bindings. The same list drives dispatch and key help.
type Keyed interface {
	Bindings(c *Ctx) []Binding
}

// KeyEater gets keys on the focus path its bindings did not match. Returning
// true consumes the key, so ancestors and fallbacks never see it.
type KeyEater interface {
	HandleKey(c *Ctx, k tea.KeyPressMsg) (bool, tea.Cmd)
}

// MouseHandler gets mouse events over its placed area (see [Ctx.RenderAt]),
// deepest component first. Returning true stops the bubbling.
type MouseHandler interface {
	HandleMouse(c *Ctx, ev MouseEvent) (bool, tea.Cmd)
}

type MouseKind int

const (
	MouseClick MouseKind = iota
	MouseRelease
	MouseWheel
	MouseMotion
)

// MouseEvent carries coordinates local to the receiving component.
type MouseEvent struct {
	Kind   MouseKind
	X, Y   int
	Button tea.MouseButton
	Mod    tea.KeyMod
}

// Titled contributes the window title while on the focus path.
type Titled interface {
	Title() string
}

// Focuser is told when it enters or leaves the focus path. It must only update
// state; side effects belong in Mount or bindings.
type Focuser interface {
	Focused(c *Ctx)
	Blurred(c *Ctx)
}

// Container exposes children to the runtime. Children are mounted while
// listed; FocusedChild (nil for none) continues the focus path.
type Container interface {
	Children() []Component
	FocusedChild() Component
}

// FocusSetter lets [Ctx.Focus] move focus to a child.
type FocusSetter interface {
	FocusChild(child Component) bool
}

// Fullscreener is a popup root that decides on every frame whether it fills
// the window, e.g. when only then its content fits. [Fullscreen] still forces it.
type Fullscreener interface {
	Fullscreen(c *Ctx) bool
}

// Guarded reports unsaved changes in its subtree, e.g. a form with edits.
// Like Title it must be a pure function of state.
type Guarded interface {
	Unsaved() bool
}

// Unsaved reports whether any of comps or their descendants has unsaved
// changes. A [Guarded] component answers for its whole subtree.
func Unsaved(comps ...Component) bool {
	for _, comp := range comps {
		if g, ok := comp.(Guarded); ok {
			if g.Unsaved() {
				return true
			}
			continue
		}
		if ct, ok := comp.(Container); ok && Unsaved(ct.Children()...) {
			return true
		}
	}
	return false
}

// Disabler is a component that can be disabled. A disabled component and its
// subtree are left off the focus path and ignore the mouse; they still get
// addressed and broadcast messages. Render asks [Ctx.Disabled].
type Disabler interface {
	IsDisabled() bool
}

// Disableable makes a component a [Disabler] when embedded.
type Disableable struct{ Disabled bool }

// [Disableable] implements [Disabler]
var _ Disabler = (*Disableable)(nil)

func (d *Disableable) IsDisabled() bool { return d.Disabled }

// Binding is a key binding with its action. A nil Do only documents a key
// handled elsewhere (e.g. by a [KeyEater]) and still shadows outer bindings.
// ClickOutside marks the action a left click outside the top layer (or on its
// frame) runs. Hidden leaves the binding out of the help; Minor shows it only
// in the expanded help, not in the short line.
type Binding struct {
	Key          key.Binding
	Do           func(c *Ctx) tea.Cmd
	Hidden       bool
	Minor        bool
	ClickOutside bool
}
