// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// box is a configurable test component.
type box struct {
	text     string
	title    string
	bindings func(c *kit.Ctx) []kit.Binding
	mount    func(c *kit.Ctx) tea.Cmd
	got      []tea.Msg
	clicks   []kit.MouseEvent
	ctx      *kit.Ctx

	focused, blurred int
	kit.Disableable
}

func (b *box) Focused(*kit.Ctx) { b.focused++ }
func (b *box) Blurred(*kit.Ctx) { b.blurred++ }

func (b *box) Render(c *kit.Ctx, w, h int) string { return b.text }
func (b *box) Title() string                      { return b.title }
func (b *box) Mount(c *kit.Ctx) tea.Cmd {
	b.ctx = c
	if b.mount != nil {
		return b.mount(c)
	}
	return nil
}
func (b *box) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	if _, ok := msg.(tea.BackgroundColorMsg); !ok {
		b.got = append(b.got, msg)
	}
	return nil
}
func (b *box) Bindings(c *kit.Ctx) []kit.Binding {
	if b.bindings == nil {
		return nil
	}
	return b.bindings(c)
}
func (b *box) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	b.clicks = append(b.clicks, ev)
	return true, nil
}

func (b *box) has(msg tea.Msg) bool {
	return slices.Contains(b.got, msg)
}

// split places two children side by side and tracks focus.
type split struct {
	left, right kit.Component
	focus       int
}

func (s *split) Children() []kit.Component {
	var cs []kit.Component
	for _, c := range []kit.Component{s.left, s.right} {
		if c != nil {
			cs = append(cs, c)
		}
	}
	return cs
}
func (s *split) FocusedChild() kit.Component {
	if s.focus == 0 {
		return s.left
	}
	return s.right
}
func (s *split) FocusChild(child kit.Component) bool {
	switch child {
	case s.left:
		s.focus = 0
	case s.right:
		s.focus = 1
	default:
		return false
	}
	return true
}
func (s *split) Render(c *kit.Ctx, w, h int) string {
	return lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(w/2).Render(c.RenderAt(s.left, 0, 0, w/2, h)),
		c.RenderAt(s.right, w/2, 0, w-w/2, h),
	)
}

// eater is a text input that consumes printable keys.
type eater struct{ value string }

func (e *eater) Render(c *kit.Ctx, w, h int) string { return "[" + e.value + "]" }
func (e *eater) HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if k.Text == "" {
		return false, nil
	}
	e.value += k.Text
	return true, nil
}

func bind(keyName, help string, do func(c *kit.Ctx) tea.Cmd) kit.Binding {
	return kit.Binding{Key: key.NewBinding(key.WithKeys(keyName), key.WithHelp(keyName, help)), Do: do}
}

type loaded struct{}
type progressed struct{ n int }
type poke struct{}

func TestAsyncResultReachesViewUnderPopup(t *testing.T) {
	release := make(chan struct{})
	popup := &box{text: "popup"}
	root := &box{text: "root"}
	root.mount = func(c *kit.Ctx) tea.Cmd {
		return c.Go(func(ctx context.Context) tea.Msg { <-release; return loaded{} })
	}
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("o", "open", func(c *kit.Ctx) tea.Cmd { c.Open(popup); return nil })}
	}

	h := kittest.New(t, root)
	h.Press("o")
	if h.App.Layers() != 1 {
		t.Fatalf("popup not open")
	}
	close(release)
	h.Settle()

	if !root.has(loaded{}) {
		t.Fatalf("result was not delivered to the view under the popup")
	}
	if popup.has(loaded{}) {
		t.Fatalf("addressed result leaked to the popup")
	}
}

// worker resolves its own layer after reporting progress; the listener is an
// addressed command, so a popup on top cannot starve it.
type worker struct {
	name   string
	steps  int
	gate   chan struct{}
	seen   int
	report chan int
}

func (w *worker) Render(c *kit.Ctx, _, _ int) string { return w.name }
func (w *worker) Mount(c *kit.Ctx) tea.Cmd {
	w.report = make(chan int)
	work := c.Go(func(ctx context.Context) tea.Msg {
		for i := range w.steps {
			<-w.gate
			select {
			case w.report <- i:
			case <-ctx.Done():
				return nil
			}
		}
		return nil
	})
	return tea.Batch(work, w.listen(c))
}
func (w *worker) listen(c *kit.Ctx) tea.Cmd {
	return c.Go(func(ctx context.Context) tea.Msg {
		select {
		case i := <-w.report:
			return progressed{i}
		case <-ctx.Done():
			return nil
		}
	})
}
func (w *worker) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case progressed:
		w.seen++
		// resolve after the last report, so no report can trail the result
		if msg.n == w.steps-1 {
			c.Resolve(w.name)
			return nil
		}
		return w.listen(c)
	}
	return nil
}

func TestStackedProgressPopupsCloseThemselves(t *testing.T) {
	a := &worker{name: "a", steps: 3, gate: make(chan struct{}, 3)}
	b := &worker{name: "b", steps: 2, gate: make(chan struct{}, 2)}
	var results []string
	collect := func(s string) tea.Cmd { results = append(results, s); return nil }

	root := &box{text: "root"}
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("o", "open", func(c *kit.Ctx) tea.Cmd {
			kit.OpenFor(c, a, collect)
			kit.OpenFor(c, b, collect)
			return nil
		})}
	}
	h := kittest.New(t, root)
	h.Press("o")
	if h.App.Layers() != 2 {
		t.Fatalf("want 2 popups, got %d", h.App.Layers())
	}

	// the lower popup progresses while covered
	a.gate <- struct{}{}
	h.Settle()
	if a.seen != 1 {
		t.Fatalf("covered popup starved: seen=%d", a.seen)
	}

	b.gate <- struct{}{}
	b.gate <- struct{}{}
	h.Settle()
	if h.App.Layers() != 1 || strings.Join(results, ",") != "b" {
		t.Fatalf("top popup should close itself: layers=%d results=%v", h.App.Layers(), results)
	}

	a.gate <- struct{}{}
	a.gate <- struct{}{}
	h.Settle()
	if h.App.Layers() != 0 || strings.Join(results, ",") != "b,a" || a.seen != 3 {
		t.Fatalf("lower popup did not finish: layers=%d results=%v seen=%d", h.App.Layers(), results, a.seen)
	}
}

func TestKeyEaterConsumesKeysBeforeFallback(t *testing.T) {
	input := &eater{}
	other := &box{text: "other"}
	root := &split{left: input, right: other}
	helpShown := false
	h := kittest.New(t, root, kit.WithFallback(func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("?", "help", func(c *kit.Ctx) tea.Cmd { helpShown = !helpShown; return nil })}
	}))

	h.Press("?")
	if helpShown || input.value != "?" {
		t.Fatalf("text input must eat '?': help=%v value=%q", helpShown, input.value)
	}

	root.focus = 1
	h.Press("?")
	if !helpShown {
		t.Fatalf("fallback should handle '?' when no input is focused")
	}
}

func helpTexts(a *kit.App) []string {
	var out []string
	for _, g := range a.Help() {
		for _, b := range g.Bindings {
			out = append(out, b.Key.Help().Key+":"+b.Key.Help().Desc)
		}
	}
	return out
}

func TestHelpMatchesDispatchAcrossPopups(t *testing.T) {
	popped := false
	closed := false
	popup := &box{text: "popup"}
	popup.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("esc", "close", func(c *kit.Ctx) tea.Cmd { closed = true; c.Close(); return nil })}
	}
	root := &box{text: "root"}
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{
			bind("esc", "back", func(c *kit.Ctx) tea.Cmd { popped = true; return nil }),
			bind("o", "open", func(c *kit.Ctx) tea.Cmd { c.Open(popup); return nil }),
		}
	}
	h := kittest.New(t, root, kit.WithCapture(func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("ctrl+c", "quit", func(c *kit.Ctx) tea.Cmd { return tea.Quit })}
	}))

	if got := strings.Join(helpTexts(h.App), ","); got != "esc:back,o:open,ctrl+c:quit" {
		t.Fatalf("base help: %s", got)
	}
	h.Press("o")
	if got := strings.Join(helpTexts(h.App), ","); got != "esc:close,ctrl+c:quit" {
		t.Fatalf("popup help must only list what acts: %s", got)
	}
	h.Press("esc")
	if !closed || popped {
		t.Fatalf("esc must reach the popup only: closed=%v popped=%v", closed, popped)
	}
	if got := strings.Join(helpTexts(h.App), ","); got != "esc:back,o:open,ctrl+c:quit" {
		t.Fatalf("help after close: %s", got)
	}
	h.Press("ctrl+c")
	if !h.Quit {
		t.Fatalf("capture binding should quit")
	}
}

func TestShadowedBindingIsHidden(t *testing.T) {
	inner := &box{text: "inner"}
	inner.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("enter", "select", func(c *kit.Ctx) tea.Cmd { return nil })}
	}
	root := &split{left: inner, right: &box{}}
	outer := &wrapper{child: root}
	outer.bindings = []kit.Binding{bind("enter", "open", func(c *kit.Ctx) tea.Cmd { return nil })}
	h := kittest.New(t, outer)
	if got := strings.Join(helpTexts(h.App), ","); got != "enter:select" {
		t.Fatalf("shadowed binding shown: %s", got)
	}
}

type wrapper struct {
	child    kit.Component
	bindings []kit.Binding
	title    string
}

func (w *wrapper) Children() []kit.Component           { return []kit.Component{w.child} }
func (w *wrapper) FocusedChild() kit.Component         { return w.child }
func (w *wrapper) Bindings(*kit.Ctx) []kit.Binding     { return w.bindings }
func (w *wrapper) Title() string                       { return w.title }
func (w *wrapper) Render(c *kit.Ctx, wd, h int) string { return c.RenderAt(w.child, 0, 0, wd, h) }

func TestTitleRestoredAfterPopupCloses(t *testing.T) {
	popup := &box{text: "p", title: "Popup"}
	root := &box{text: "root", title: "Accounts"}
	h := kittest.New(t, root, kit.WithTitle("Keymaster", " | "))
	if h.App.Title() != "Accounts" {
		t.Fatalf("title: %q", h.App.Title())
	}
	var id kit.LayerID
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("o", "open", func(c *kit.Ctx) tea.Cmd { id = c.Open(popup); return nil })}
	}
	h.Press("o")
	if h.App.Title() != "Popup" {
		t.Fatalf("popup title: %q", h.App.Title())
	}
	root.ctx.CloseLayer(id)
	h.Send(poke{})
	if h.App.Title() != "Accounts" {
		t.Fatalf("title not restored: %q", h.App.Title())
	}
}

func TestUnmountCancelsContextAndDropsLateResults(t *testing.T) {
	var ctxErr error
	done := make(chan struct{})
	child := &box{text: "child"}
	child.mount = func(c *kit.Ctx) tea.Cmd {
		return c.Go(func(ctx context.Context) tea.Msg {
			<-ctx.Done()
			ctxErr = ctx.Err()
			close(done)
			return loaded{}
		})
	}
	root := &split{left: child, right: &box{}}
	removeChild := func(c *kit.Ctx) tea.Cmd { root.left = nil; root.focus = 1; return nil }
	outer := &wrapper{child: root, bindings: []kit.Binding{bind("x", "remove", removeChild)}}
	h := kittest.New(t, outer)

	h.Press("x")
	<-done
	h.Settle()
	if ctxErr == nil {
		t.Fatalf("context not cancelled on unmount")
	}
	if child.has(loaded{}) {
		t.Fatalf("late result delivered to unmounted component")
	}
}

func TestLanguageSwitchUpdatesHelpWithoutRefocus(t *testing.T) {
	defer i18n.SetLang("en")
	i18n.SetLang("en")
	root := &box{text: "root"}
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{{Key: keys.Quit(), Do: func(c *kit.Ctx) tea.Cmd { return tea.Quit }}}
	}
	h := kittest.New(t, root)
	if got := strings.Join(helpTexts(h.App), ","); got != "q:"+i18n.T("keys.quit") {
		t.Fatalf("en help: %s", got)
	}
	en := i18n.T("keys.quit")
	i18n.SetLang("de")
	got := strings.Join(helpTexts(h.App), ",")
	if got != "q:"+i18n.T("keys.quit") || i18n.T("keys.quit") == en {
		t.Fatalf("de help not updated: %s", got)
	}
}

type themed struct{}

func (themed) Render(c *kit.Ctx, w, h int) string {
	return c.Theme().Error.Render("x")
}

func TestThemeSwitchAppliesOnNextRender(t *testing.T) {
	h := kittest.New(t, &themed{})
	before := h.View()
	h.App.SetTheme(theme.Mono)
	after := h.View()
	if before == after {
		t.Fatalf("theme switch did not change rendering")
	}
	if h.App.Theme().Name != "mono" {
		t.Fatalf("theme not set")
	}
}

func TestClickFocusesAndDeliversLocalCoordinates(t *testing.T) {
	left, right := &box{text: "L"}, &box{text: "R"}
	root := &split{left: left, right: right}
	h := kittest.New(t, root)
	h.View()

	h.Click(45, 3)
	if root.focus != 1 {
		t.Fatalf("click should focus the right pane")
	}
	if len(right.clicks) != 1 || right.clicks[0].X != 5 || right.clicks[0].Y != 3 {
		t.Fatalf("local coordinates: %+v", right.clicks)
	}
	if len(left.clicks) != 0 {
		t.Fatalf("left pane got a click")
	}
}

func TestModalPopupBlocksMouseBelow(t *testing.T) {
	popup := &box{text: "popup"}
	root := &box{text: "root"}
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("o", "open", func(c *kit.Ctx) tea.Cmd { c.Open(popup); return nil })}
	}
	h := kittest.New(t, root)
	h.Press("o")
	h.View()

	h.Click(0, 0)
	if len(root.clicks) != 0 {
		t.Fatalf("click went through the modal popup")
	}
	h.Click(38, 11)
	if len(popup.clicks) != 1 {
		t.Fatalf("popup did not get its click: %+v", popup.clicks)
	}
}

func TestFullscreenPopupFillsWindow(t *testing.T) {
	popup := &box{text: "full"}
	root := &box{text: "root"}
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("o", "open", func(c *kit.Ctx) tea.Cmd { c.Open(popup, kit.Fullscreen()); return nil })}
	}
	h := kittest.New(t, root)
	h.Press("o")
	h.View()
	if w, ht := popup.ctx.Size(); w != 76 || ht != 22 {
		t.Fatalf("fullscreen size: %dx%d", w, ht)
	}
	// frame at 0,0: border and padding put the content at 2,1
	h.Click(2, 1)
	if len(popup.clicks) != 1 || popup.clicks[0].X != 0 || popup.clicks[0].Y != 0 {
		t.Fatalf("content origin: %+v", popup.clicks)
	}
	if w, ht := h.App.Size(); w != 80 || ht != 24 {
		t.Fatalf("app size: %dx%d", w, ht)
	}
	if w, ht := h.App.PopupSize(true); w != 76 || ht != 22 {
		t.Fatalf("fullscreen popup size: %dx%d", w, ht)
	}
	if w, ht := h.App.PopupSize(false); w != 72 || ht != 20 {
		t.Fatalf("popup size: %dx%d", w, ht)
	}
}

// growing fills the window while full is set.
type growing struct {
	box
	full bool
}

func (g *growing) Fullscreen(*kit.Ctx) bool { return g.full }

func TestFullscreenerDecidesPerFrame(t *testing.T) {
	popup := &growing{text: "grow"}
	root := &box{text: "root"}
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("o", "open", func(c *kit.Ctx) tea.Cmd { c.Open(popup); return nil })}
	}
	h := kittest.New(t, root)
	h.Press("o")
	h.View()
	if w, _ := popup.ctx.Size(); w != 4 {
		t.Fatalf("fitted size: %d", w)
	}
	popup.full = true
	h.View()
	if w, ht := popup.ctx.Size(); w != 76 || ht != 22 {
		t.Fatalf("fullscreen size: %dx%d", w, ht)
	}
}

func closesOnClickOutside(name string) *box {
	p := &box{text: name}
	p.bindings = func(c *kit.Ctx) []kit.Binding {
		b := bind("esc", "close", func(c *kit.Ctx) tea.Cmd { c.Close(); return nil })
		b.ClickOutside = true
		return []kit.Binding{b}
	}
	return p
}

func TestClickOutsideRunsBinding(t *testing.T) {
	var open func(c *kit.Ctx)
	root := &box{text: "root"}
	root.bindings = func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{bind("o", "open", func(c *kit.Ctx) tea.Cmd { open(c); return nil })}
	}
	fallbackRan := false
	h := kittest.New(t, root, kit.WithFallback(func(c *kit.Ctx) []kit.Binding {
		b := bind("esc", "never", func(c *kit.Ctx) tea.Cmd { fallbackRan = true; return nil })
		b.ClickOutside = true
		return []kit.Binding{b}
	}))

	// popup "popup": frame at x 35..43, y 10..12, content at 37..41, y 11
	open = func(c *kit.Ctx) { c.Open(closesOnClickOutside("popup")) }
	h.Press("o")
	h.View()
	h.Click(39, 11)
	if h.App.Layers() != 1 {
		t.Fatalf("click into the content must not run the click-outside binding")
	}
	h.View()
	h.Click(35, 11)
	if h.App.Layers() != 0 {
		t.Fatalf("click on the frame should run the click-outside binding")
	}

	open = func(c *kit.Ctx) { c.Open(closesOnClickOutside("lower")); c.Open(closesOnClickOutside("upper")) }
	h.Press("o")
	h.View()
	h.Click(0, 0)
	if h.App.Layers() != 1 {
		t.Fatalf("only the top popup should close: layers=%d", h.App.Layers())
	}
	h.View()
	h.Click(0, 0)
	if h.App.Layers() != 0 {
		t.Fatalf("second click should close the lower popup")
	}

	open = func(c *kit.Ctx) { c.Open(&box{text: "sticky"}) }
	h.Press("o")
	h.View()
	h.Click(0, 0)
	if h.App.Layers() != 1 || fallbackRan {
		t.Fatalf("popup without click-outside binding must stay; fallback must not run: layers=%d fallback=%v", h.App.Layers(), fallbackRan)
	}
}

func TestOpenForDeliversNilAsZeroValue(t *testing.T) {
	got, called := errors.New("unset"), false
	popup := &box{text: "popup", bindings: func(*kit.Ctx) []kit.Binding {
		return []kit.Binding{{Key: key.NewBinding(key.WithKeys("enter")), Do: func(c *kit.Ctx) tea.Cmd { c.Resolve(nil); return nil }}}
	}}
	opener := &box{text: "page", mount: func(c *kit.Ctx) tea.Cmd {
		kit.OpenFor(c, popup, func(err error) tea.Cmd { got, called = err, true; return nil })
		return nil
	}}
	h := kittest.New(t, opener)
	h.Press("enter")
	if !called || got != nil || h.App.Layers() != 0 {
		t.Fatalf("nil error not delivered: called=%v err=%v layers=%d", called, got, h.App.Layers())
	}
}

func TestDisabledSubtreeGetsNoKeys(t *testing.T) {
	var fired []string
	record := func(s string) func(*kit.Ctx) tea.Cmd {
		return func(*kit.Ctx) tea.Cmd { fired = append(fired, s); return nil }
	}
	leaf := &box{text: "leaf"}
	leaf.bindings = func(*kit.Ctx) []kit.Binding { return []kit.Binding{bind("x", "leaf", record("leaf"))} }
	mid := &wrapper{child: leaf}
	outer := &disabledWrapper{child: mid}
	outer.bindings = []kit.Binding{bind("x", "outer", record("outer")), bind("y", "outer", record("outer"))}
	h := kittest.New(t, outer)

	leaf.Disabled = true
	h.Press("x")
	if got := strings.Join(helpTexts(h.App), ","); got != "x:outer,y:outer" {
		t.Fatalf("help shows disabled bindings: %s", got)
	}
	if leaf.blurred != 1 {
		t.Fatalf("disabling did not blur: %d", leaf.blurred)
	}

	leaf.Disabled = false
	h.Press("x")
	if leaf.focused != 2 {
		t.Fatalf("enabling did not refocus: %d", leaf.focused)
	}

	outer.Disabled = true
	h.Press("y")
	if !slices.Equal(fired, []string{"outer", "leaf"}) {
		t.Fatalf("fired %v", fired)
	}
	if len(h.App.Help()) != 0 {
		t.Fatalf("disabled root still has help")
	}
}

func TestDisabledSubtreeIgnoresMouse(t *testing.T) {
	left, right := &box{text: "L"}, &box{text: "R"}
	left.Disabled = true
	root := &split{left: left, right: right, focus: 1}
	h := kittest.New(t, root)
	h.View()

	h.Click(5, 3)
	if root.focus != 1 || len(left.clicks) != 0 {
		t.Fatalf("disabled pane took the click: focus=%d clicks=%v", root.focus, left.clicks)
	}
}

func TestCtxDisabledInheritsFromAncestors(t *testing.T) {
	leaf := &box{text: "leaf"}
	outer := &disabledWrapper{child: &wrapper{child: leaf}}
	kittest.New(t, outer)
	if leaf.ctx.Disabled() {
		t.Fatalf("enabled tree reports disabled")
	}
	outer.Disabled = true
	if !leaf.ctx.Disabled() {
		t.Fatalf("leaf does not inherit disabled")
	}
}

type disabledWrapper struct {
	wrapper
	kit.Disableable
}
