// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package help

import (
	"errors"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
)

// opener opens the help popup on "h".
type opener struct{ env Env }

func (o *opener) Render(c *kit.Ctx, w, h int) string { return "page" }
func (o *opener) Bindings(*kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: key.NewBinding(key.WithKeys("h")), Do: func(c *kit.Ctx) tea.Cmd { Open(c, o.env); return nil }}}
}

type recorder struct{ opened, copied []string }

func (r *recorder) env(openErr error) Env {
	return Env{
		Version:  "v9",
		Database: "sqlite",
		OpenURL:  func(url string) error { r.opened = append(r.opened, url); return openErr },
		Copy:     func(text string) error { r.copied = append(r.copied, text); return nil },
	}
}

func reportAt(t *testing.T, w, h int, openErr error) (*kittest.Harness, *recorder) {
	t.Helper()
	i18n.SetLang("en")
	rec := &recorder{}
	hn := kittest.New(t, &opener{rec.env(openErr)})
	hn.Send(tea.WindowSizeMsg{Width: w, Height: h})
	hn.Press("h")
	if hn.App.Title() != i18n.T("menu.help") {
		t.Fatalf("help not open: %q", hn.App.Title())
	}
	hn.Press("down")
	hn.Press("down")
	hn.Press("enter") // report a bug
	hn.Settle()
	return hn, rec
}

// TestHelpLinks opens every other entry of the menu: each opens its link and
// says what it opened.
func TestHelpLinks(t *testing.T) {
	for _, tc := range []struct {
		name         string
		downs        int
		url, title   string
		status, deny string
	}{
		{"documentation", 0, DocumentationURL, "help.docs", "page was opened", "draft"},
		{"faq", 1, FAQURL, "help.faq", "page was opened", "draft"},
		{"feature", 3, "template=feature_request.md", "report.title", "issue draft was opened", "\x00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i18n.SetLang("en")
			rec := &recorder{}
			h := kittest.New(t, &opener{rec.env(nil)})
			h.Send(tea.WindowSizeMsg{Width: 80, Height: 24})
			h.Press("h")
			for range tc.downs {
				h.Press("down")
			}
			h.Press("enter")
			h.Settle()
			if len(rec.opened) != 1 || !strings.Contains(rec.opened[0], tc.url) {
				t.Fatalf("opened: %q, want %q", rec.opened, tc.url)
			}
			s := ansi.Strip(h.View())
			if h.App.Title() != i18n.T(tc.title) || !strings.Contains(s, tc.status) || strings.Contains(s, tc.deny) {
				t.Fatalf("title %q or status wrong:\n%s", h.App.Title(), s)
			}
		})
	}
}

func TestReportOpensBrowserAndCopies(t *testing.T) {
	h, rec := reportAt(t, 80, 24, nil)
	if len(rec.opened) != 1 || !strings.Contains(rec.opened[0], "template=bug_report.md") || !strings.Contains(rec.opened[0], "v9") {
		t.Fatalf("opened: %q", rec.opened)
	}
	s := ansi.Strip(h.View())
	if !strings.Contains(s, "opened in your browser") || !strings.Contains(s, "Enlarge the window") {
		t.Fatalf("status or hint missing:\n%s", s)
	}
	h.Press("c")
	h.Settle()
	if len(rec.copied) != 1 || rec.copied[0] != rec.opened[0] || !strings.Contains(ansi.Strip(h.View()), "copied") {
		t.Fatalf("copied: %q\n%s", rec.copied, ansi.Strip(h.View()))
	}
	h.Press("esc")
	if h.App.Layers() != 0 {
		t.Fatalf("esc did not close")
	}
}

func TestReportShowsBrowserError(t *testing.T) {
	h, _ := reportAt(t, 80, 24, errors.New("no browser"))
	if s := ansi.Strip(h.View()); !strings.Contains(s, "no browser") || !strings.Contains(s, "github.com/ToeiRei") {
		t.Fatalf("error or link missing:\n%s", s)
	}
}

// direct opens a given report on "r".
type direct struct{ r *Report }

func (d *direct) Render(c *kit.Ctx, w, h int) string { return "page" }
func (d *direct) Bindings(*kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: key.NewBinding(key.WithKeys("r")), Do: func(c *kit.Ctx) tea.Cmd { c.Open(d.r); return nil }}}
}

// TestReportQRCodeFollowsResize derives the window sizes from the code size:
// beside the text, fullscreen when only that fits, and none when too small.
func TestReportQRCodeFollowsResize(t *testing.T) {
	i18n.SetLang("en")
	r := NewReport("https://github.com/ToeiRei/Keymaster/issues/new?template=bug_report.md&body="+strings.Repeat("x", 300), Env{})
	qw, qh := r.code.Cells(qrQuiet)
	h := kittest.New(t, &direct{r})
	resize := func(w, ht int) string {
		h.Send(tea.WindowSizeMsg{Width: w, Height: ht})
		s := ansi.Strip(h.View())
		for l := range strings.SplitSeq(s, "\n") {
			if ansi.StringWidth(l) > w {
				t.Fatalf("%dx%d: line too wide: %q", w, ht, l)
			}
		}
		return s
	}
	hasCode := func(s string) bool { return strings.Count(s, "█") > qw }
	fullscreen := func(s string) bool { return strings.HasPrefix(s, "┌") }

	resize(80, 24)
	h.Press("r")
	h.Press("q")
	if s := ansi.Strip(h.View()); hasCode(s) || !strings.Contains(s, "Enlarge the window") || r.showQR {
		t.Fatalf("small window: the QR button must be disabled\n%s", s)
	}

	resize(qw+textWidth+20, qh+20)
	if s := ansi.Strip(h.View()); hasCode(s) || strings.Contains(s, "Enlarge the window") {
		t.Fatalf("wide window: no code before the button, no hint\n%s", s)
	}
	h.Press("q")
	if s := ansi.Strip(h.View()); !hasCode(s) || fullscreen(s) {
		t.Fatalf("wide window: want code in a fitted popup\n%s", s)
	}

	full := 0
	for ht := qh; ht < qh+20 && full == 0; ht++ {
		resize(qw+textWidth+20, ht)
		if !r.fits(h.App.PopupSize(false)) && r.fits(h.App.PopupSize(true)) {
			full = ht
		}
	}
	if full == 0 {
		t.Fatalf("no height needs fullscreen")
	}
	if s := resize(qw+textWidth+20, full); !hasCode(s) || !fullscreen(s) {
		t.Fatalf("height %d: want code fullscreen\n%s", full, s)
	}

	if s := resize(80, 24); hasCode(s) || fullscreen(s) || !strings.Contains(s, "Enlarge the window") {
		t.Fatalf("small window: want hint only\n%s", s)
	}
}
