// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package kittest drives a kit.App in tests the way a tea.Program would:
// commands run concurrently and their messages are fed back into Update.
package kittest

import (
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

type Harness struct {
	T       testing.TB
	App     *kit.App
	Quit    bool
	msgs    chan tea.Msg
	pending atomic.Int64
}

func New(t testing.TB, root kit.Component, opts ...kit.Option) *Harness {
	t.Helper()
	h := &Harness{T: t, App: kit.New(root, opts...), msgs: make(chan tea.Msg, 1024)}
	h.Send(tea.WindowSizeMsg{Width: 80, Height: 24})
	h.run(h.App.Init())
	h.Settle()
	return h
}

func (h *Harness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	h.pending.Add(1)
	go func() {
		h.msgs <- cmd()
		h.pending.Add(-1)
	}()
}

func (h *Harness) handle(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
		return
	case tea.QuitMsg:
		h.Quit = true
		return
	case tea.BatchMsg:
		for _, cmd := range msg {
			h.run(cmd)
		}
		return
	}
	// tea.Sequence yields an unexported []tea.Cmd
	if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
		for i := range v.Len() {
			h.run(v.Index(i).Interface().(tea.Cmd))
		}
		return
	}
	_, cmd := h.App.Update(msg)
	h.run(cmd)
}

// Send feeds msg into Update and settles.
func (h *Harness) Send(msg tea.Msg) {
	h.T.Helper()
	h.handle(msg)
	h.Settle()
}

// Quiet is how long Settle waits for blocked commands before giving up on them.
var Quiet = 30 * time.Millisecond

// Settle processes messages until no command is pending or the remaining ones
// stay blocked for [Quiet] (e.g. waiting on a test gate).
func (h *Harness) Settle() {
	h.T.Helper()
	deadline := time.After(5 * time.Second)
	idle := time.NewTimer(Quiet)
	defer idle.Stop()
	for {
		if h.pending.Load() == 0 && len(h.msgs) == 0 {
			return
		}
		select {
		case msg := <-h.msgs:
			h.handle(msg)
			idle.Reset(Quiet)
		case <-idle.C:
			return
		case <-deadline:
			h.T.Fatalf("kittest: commands did not settle")
		}
	}
}

// Await settles until cond holds, for commands that block on slow work (a
// file sync, a connector) longer than [Quiet].
func (h *Harness) Await(cond func() bool) {
	h.T.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.Settle(); !cond(); h.Settle() {
		if time.Now().After(deadline) {
			h.T.Fatalf("kittest: condition not met:\n%s", h.View())
		}
	}
}

// Press sends a key, e.g. "q", "?", "esc", "enter", "ctrl+c".
func (h *Harness) Press(k string) {
	h.T.Helper()
	h.Send(Key(k))
}

// Type presses one key per rune of s.
func (h *Harness) Type(s string) {
	h.T.Helper()
	for _, r := range s {
		h.Send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (h *Harness) Click(x, y int) {
	h.T.Helper()
	h.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *Harness) Wheel(x, y int, down bool) {
	h.T.Helper()
	b := tea.MouseWheelUp
	if down {
		b = tea.MouseWheelDown
	}
	h.Send(tea.MouseWheelMsg{X: x, Y: y, Button: b})
}

// View renders a frame, which also refreshes mouse hit areas.
func (h *Harness) View() string { return h.App.Content() }

var specialKeys = map[string]rune{
	"esc": tea.KeyEscape, "enter": tea.KeyEnter, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"space": tea.KeySpace, "delete": tea.KeyDelete, "home": tea.KeyHome, "end": tea.KeyEnd,
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
}

var modifiers = []struct {
	prefix string
	mod    tea.KeyMod
}{{"ctrl+", tea.ModCtrl}, {"alt+", tea.ModAlt}, {"shift+", tea.ModShift}}

// cutModifiers splits leading modifiers like "ctrl+" off k.
func cutModifiers(k string) (tea.KeyMod, string) {
	for _, m := range modifiers {
		if rest, ok := strings.CutPrefix(k, m.prefix); ok && rest != "" {
			mod, rest := cutModifiers(rest)
			return m.mod | mod, rest
		}
	}
	return 0, k
}

func Key(k string) tea.KeyPressMsg {
	mod, k := cutModifiers(k)
	if code, ok := specialKeys[k]; ok {
		if code == tea.KeySpace && mod == 0 {
			return tea.KeyPressMsg{Code: code, Text: " "}
		}
		return tea.KeyPressMsg{Code: code, Mod: mod}
	}
	r := []rune(k)[0]
	if mod != 0 {
		return tea.KeyPressMsg{Code: r, Mod: mod}
	}
	return tea.KeyPressMsg{Code: r, Text: k}
}
