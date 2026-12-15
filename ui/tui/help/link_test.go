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
	"github.com/toeirei/keymaster/v2/util/issuereport"
)

// bugReportAt opens the bug report link of the help menu in a w×h window.
func bugReportAt(t *testing.T, w, h int, openErr error) (*kittest.Harness, *recorder) {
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

func TestLinkOpensBrowserAndCopies(t *testing.T) {
	h, rec := bugReportAt(t, 80, 24, nil)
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

func TestLinkShowsBrowserError(t *testing.T) {
	h, _ := bugReportAt(t, 80, 24, errors.New("no browser"))
	if s := ansi.Strip(h.View()); !strings.Contains(s, "no browser") || !strings.Contains(s, "github.com/ToeiRei") {
		t.Fatalf("error or link missing:\n%s", s)
	}
}

// direct opens a given link on "r".
type direct struct{ r *Link }

func (d *direct) Render(c *kit.Ctx, w, h int) string { return "page" }
func (d *direct) Bindings(*kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: key.NewBinding(key.WithKeys("r")), Do: func(c *kit.Ctx) tea.Cmd { c.Open(d.r); return nil }}}
}

// TestLinkQRCodeFollowsResize derives the window sizes from the code size:
// beside the text, fullscreen when only that fits, and none when too small.
func TestLinkQRCodeFollowsResize(t *testing.T) {
	i18n.SetLang("en")
	r := newLink(issuereport.RepoURL+"/issues/new?template=bug_report.md&body="+strings.Repeat("x", 300), issueTexts, Env{})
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
