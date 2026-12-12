// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package nextold_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
	"github.com/toeirei/keymaster/v2/ui/tui/nextold"
)

func mockClient() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Username: "root", Host: "a", IsActive: true}, {Username: "deploy", Host: "b"}}, nil
		},
		ListAccountsDirty: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Username: "deploy", Host: "b"}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			return []client.PublicKey{{Algorithm: "ssh-ed25519", IsGlobal: true}}, nil
		},
		ListAuditLogs: func(context.Context, int, int) ([]client.AuditLog, error) {
			return []client.AuditLog{{Timestamp: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Action: "ACCOUNT_CREATE"}}, nil
		},
	}))
}

func start(t *testing.T, w, h int) (*kittest.Harness, *nextold.Root) {
	t.Helper()
	i18n.SetLang("en")
	r := nextold.New(mockClient(), true, nil)
	hn := kittest.New(t, r, r.Options()...)
	hn.Send(tea.WindowSizeMsg{Width: w, Height: h})
	return hn, r
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func TestRootRendersDashboardAndHelp(t *testing.T) {
	h, _ := start(t, 100, 30)
	s := screen(h)
	t.Log("\n" + s)
	for _, want := range []string{"Keymaster", "Managed Accounts", "Account Create", "quit"} {
		if !strings.Contains(s, want) {
			t.Errorf("screen misses %q", want)
		}
	}
	if h.App.Title() != i18n.T("menu.window_title") {
		t.Errorf("title: %q", h.App.Title())
	}
}

func TestSmallTerminals(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {30, 12}, {16, 5}} {
		h, _ := start(t, size[0], size[1])
		s := screen(h)
		lines := strings.Split(s, "\n")
		if len(lines) != size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > size[0] {
				t.Errorf("%v: line too wide (%d): %q", size, w, l)
			}
		}
	}
}

func TestHelpToggleIsGlobal(t *testing.T) {
	h, _ := start(t, 100, 30)
	short := screen(h)
	h.Press("?")
	full := screen(h)
	if short == full {
		t.Fatalf("help did not expand")
	}
}

func TestThemeSwitchViaMenu(t *testing.T) {
	h, _ := start(t, 100, 30)
	for range 5 {
		h.Press("down")
	}
	h.Press("enter") // settings
	h.Press("down")  // theme
	h.Press("enter")
	if h.App.Layers() != 1 || h.App.Title() != i18n.T("settings.theme.select") {
		t.Fatalf("theme popup not open: layers=%d title=%q", h.App.Layers(), h.App.Title())
	}
	t.Log("\n" + screen(h))
	if !strings.Contains(screen(h), "mono") {
		t.Fatalf("theme list missing:\n%s", screen(h))
	}
	h.Press("end")
	h.Press("enter")
	if h.App.Layers() != 0 || h.App.Theme().Name != "mono" {
		t.Fatalf("theme not applied: layers=%d theme=%s", h.App.Layers(), h.App.Theme().Name)
	}
	if h.App.Title() != i18n.T("menu.window_title") {
		t.Fatalf("title not restored: %q", h.App.Title())
	}
}

func TestMouseOpensPlaceholderAndEscReturns(t *testing.T) {
	h, _ := start(t, 100, 30)
	lines := strings.Split(screen(h), "\n")
	y := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "Accounts") {
			y = i
		}
	}
	if y < 0 {
		t.Fatalf("menu entry not found")
	}
	h.Click(strings.Index(lines[y], "Accounts"), y)
	s := screen(h)
	if !strings.Contains(s, "not been migrated") || h.App.Title() != i18n.T("menu.accounts") {
		t.Fatalf("placeholder not shown:\n%s", s)
	}
	h.Press("esc")
	if !strings.Contains(screen(h), "Managed Accounts") {
		t.Fatalf("esc did not return to the dashboard")
	}
}

// opener is a page that starts progress popups on demand.
type opener struct{ open func(c *kit.Ctx) }

func (o *opener) Render(c *kit.Ctx, w, h int) string { return "page" }
func (o *opener) Mount(c *kit.Ctx) tea.Cmd           { o.open(c); return nil }

func TestStackedProgressPopups(t *testing.T) {
	gateA, gateB := make(chan struct{}), make(chan struct{})
	var results []string
	gated := func(name string, gate chan struct{}, steps int) func(context.Context, progress.Report) string {
		return func(ctx context.Context, report progress.Report) string {
			for i := range steps {
				<-gate
				report(progress.Progress{Percent: float64(i+1) / float64(steps)})
			}
			return name
		}
	}
	collect := func(s string) tea.Cmd { results = append(results, s); return nil }
	page := &opener{open: func(c *kit.Ctx) {
		progress.New(progress.Bar, i18n.RawText("A"), gated("a", gateA, 3)).Cancellable().Open(c, collect)
		progress.New(progress.Bar, i18n.RawText("B"), gated("b", gateB, 1)).Open(c, collect)
	}}
	h := kittest.New(t, page)
	if h.App.Layers() != 2 {
		t.Fatalf("layers: %d", h.App.Layers())
	}

	gateA <- struct{}{}
	h.Settle()
	gateB <- struct{}{}
	h.Settle()
	if h.App.Layers() != 1 || h.App.Title() != "A" {
		t.Fatalf("B should have closed itself: layers=%d title=%q", h.App.Layers(), h.App.Title())
	}
	if !slices.Contains(helpKeys(h), "esc") {
		t.Fatalf("cancel key missing from help of A")
	}
	gateA <- struct{}{}
	gateA <- struct{}{}
	h.Settle()
	if h.App.Layers() != 0 || strings.Join(results, ",") != "b,a" {
		t.Fatalf("layers=%d results=%v", h.App.Layers(), results)
	}
}

func helpKeys(h *kittest.Harness) []string {
	var out []string
	for _, g := range h.App.Help() {
		for _, b := range g.Bindings {
			out = append(out, b.Key.Help().Key)
		}
	}
	return out
}

func TestProgressCancel(t *testing.T) {
	var result error
	page := &opener{open: func(c *kit.Ctx) {
		progress.New(progress.Spinner, i18n.RawText("wait"), waitCancel).
			Cancellable().
			Open(c, func(err error) tea.Cmd { result = err; return nil })
	}}
	h := kittest.New(t, page)
	h.Press("esc")
	if h.App.Layers() != 0 || result == nil {
		t.Fatalf("cancel: layers=%d result=%v", h.App.Layers(), result)
	}
}

func TestClickBesideClosesMessageButNeverCancelsProgress(t *testing.T) {
	var result error
	done := false
	page := &opener{open: func(c *kit.Ctx) {
		progress.New(progress.Spinner, i18n.RawText("running"), waitCancel).
			Cancellable().
			Open(c, func(err error) tea.Cmd { result, done = err, true; return nil })
		message.Open(c, message.Info, i18n.RawText("hello"), nil)
	}}
	h := kittest.New(t, page)
	if h.App.Layers() != 2 {
		t.Fatalf("layers: %d", h.App.Layers())
	}
	h.View()
	h.Click(0, 0)
	if h.App.Layers() != 1 {
		t.Fatalf("message popup should close: layers=%d", h.App.Layers())
	}
	h.View()
	h.Click(0, 0)
	if h.App.Layers() != 1 || done {
		t.Fatalf("a click beside must not cancel running work: layers=%d done=%v", h.App.Layers(), done)
	}
	h.Press("esc")
	if h.App.Layers() != 0 || result == nil {
		t.Fatalf("esc should still cancel: layers=%d err=%v", h.App.Layers(), result)
	}
}

func TestMultiselectDemoViaMenu(t *testing.T) {
	h, _ := start(t, 100, 30)
	for range 6 {
		h.Press("down")
	}
	h.Press("enter") // test
	for range 8 {
		h.Press("down")
	}
	h.Press("enter") // multiselect
	if h.App.Title() != "Multiselect" {
		t.Fatalf("demo not open: %q\n%s", h.App.Title(), screen(h))
	}
	h.Press("space")
	h.Press("down")
	h.Press("space")
	if !strings.Contains(screen(h), "2 selected") {
		t.Fatalf("selection not shown:\n%s", screen(h))
	}
	h.Press("enter")
	if h.App.Layers() != 1 || !strings.Contains(screen(h), "Item 01, Item 02") {
		t.Fatalf("select popup missing:\n%s", screen(h))
	}
	h.Press("esc")
	h.Press("esc")
	if !strings.Contains(screen(h), "Managed Accounts") {
		t.Fatalf("esc did not return to the dashboard:\n%s", screen(h))
	}
}

// waitCancel is progress work that runs until it is cancelled.
func waitCancel(ctx context.Context, _ progress.Report) error {
	<-ctx.Done()
	return ctx.Err()
}
