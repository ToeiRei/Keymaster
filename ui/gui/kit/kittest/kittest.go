// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package kittest drives a go-gui window in tests: no backend, frames run
// on the test goroutine, background work is awaited at the end.
package kittest

import (
	"strings"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/svg"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Window is a test window of the app's default size showing view, in English, with state as its
// window state (may be nil).
func Window(t *testing.T, state any, view func(*gg.Window) gg.View) *gg.Window {
	t.Helper()
	i18n.SetLang("en")
	// cleanups run last first: the window's cleanup cancels the work
	t.Cleanup(kit.Wait)
	return gg.NewTestWindow(t, gg.WindowCfg{State: state, Width: 1100, Height: 720, OnInit: func(w *gg.Window) {
		// without one, pictures are replaced by their long source
		w.SetSvgParser(svg.New())
		w.SetView(func(w *gg.Window) gg.View { return stage.WithMenu(w, view(w)) })
		// tests look at how things end, not at what moves
		stage.Still(w, true)
		stage.WatchKeys(w)
	}})
}

// Pump runs frames until cond holds, and fails after five seconds.
func Pump(t *testing.T, w *gg.Window, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out; showing %v", w.EffectiveIDs())
		}
		w.FrameFn()
		time.Sleep(time.Millisecond)
	}
}

// Shown reports whether a control called leaf is in the last frame.
func Shown(w *gg.Window, leaf string) bool { return len(w.ResolveID(leaf)) > 0 }

// ID is the effective ID of the one control called leaf.
func ID(t *testing.T, w *gg.Window, leaf string) string {
	t.Helper()
	ids := w.ResolveID(leaf)
	if len(ids) != 1 {
		t.Fatalf("%s: found %v", leaf, ids)
	}
	return ids[0]
}

// Click clicks the control called leaf.
func Click(t *testing.T, w *gg.Window, leaf string) {
	t.Helper()
	id := ID(t, w, leaf)
	err := w.TestClick(id)
	if err != nil {
		// it may be scrolled out of sight
		w.ScrollToView(id)
		w.TestRender(nil)
		err = w.TestClick(id)
	}
	if err != nil {
		t.Fatalf("click %s: %v", leaf, err)
	}
}

// Pick opens the picker called leaf and picks its option i.
func Pick(t *testing.T, w *gg.Window, leaf string, i int) {
	t.Helper()
	Click(t, w, leaf)
	w.TestRender(nil)
	Click(t, w, stage.OptionID(i))
	stage.ClosePopups(w)
	w.TestRender(nil)
}

// Choose opens the menu of the button called leaf, clicks entries in it one
// after the other and closes it.
func Choose(t *testing.T, w *gg.Window, leaf string, entries ...string) {
	t.Helper()
	Click(t, w, leaf)
	for _, e := range entries {
		w.TestRender(nil)
		Click(t, w, e)
	}
	stage.ClosePopups(w)
	w.TestRender(nil)
}

// Menu opens the menu of the button called leaf and runs its entry item.
func Menu(t *testing.T, w *gg.Window, leaf, item string) {
	t.Helper()
	Click(t, w, leaf)
	w.TestRender(nil)
	Click(t, w, item)
	w.TestRender(nil)
}

// Type types text into the control called leaf.
func Type(t *testing.T, w *gg.Window, leaf, text string) {
	t.Helper()
	if err := w.TestType(ID(t, w, leaf), text); err != nil {
		t.Fatalf("type into %s: %v", leaf, err)
	}
}

// Key presses key on the control called leaf.
func Key(t *testing.T, w *gg.Window, leaf string, key gg.KeyCode) {
	t.Helper()
	if err := w.TestKey(ID(t, w, leaf), key, 0); err != nil {
		t.Fatalf("key on %s: %v", leaf, err)
	}
}

// Texts are the texts of a fresh frame, one per line.
func Texts(w *gg.Window) string {
	var b strings.Builder
	var walk func(l *gg.Layout)
	walk = func(l *gg.Layout) {
		if l.Shape != nil && l.Shape.TC != nil && l.Shape.TC.Text != "" {
			b.WriteString(l.Shape.TC.Text)
			b.WriteByte('\n')
		}
		for i := range l.Children {
			walk(&l.Children[i])
		}
	}
	walk(w.TestRender(nil))
	return b.String()
}

// Page is the view of p as the window shows it: its actions in a header
// above it, if it has any.
func Page(p kit.Page) func(*gg.Window) gg.View {
	return func(w *gg.Window) gg.View {
		ww, _ := w.WindowSize()
		body := kit.Within(w, float32(ww)-2*kit.Margin, func() gg.View { return p.View(w) })
		var actions []gg.View
		if h, ok := p.(kit.Headed); ok {
			actions = h.Actions(w)
		}
		return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, SizeBorder: gg.NoBorder, Padding: gg.PadAll(kit.Margin), Content: []gg.View{kit.Header("", actions...), body}})
	}
}
