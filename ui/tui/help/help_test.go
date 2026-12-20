// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package help

import (
	"os"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/util/issuereport"
)

// opener opens the help popup on "h".
type opener struct{ env Env }

func (o *opener) Render(c *kit.Ctx, w, h int) string { return "page" }
func (o *opener) Bindings(*kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: key.NewBinding(key.WithKeys("h")), Do: func(c *kit.Ctx) tea.Cmd { Open(c, o.env); return nil }}}
}

type recorder struct{ opened []string }

func (r *recorder) env(openErr error) Env {
	return Env{"v9", "sqlite", func(url string) error { r.opened = append(r.opened, url); return openErr }}
}

// TestMain keeps the tests off the real clipboard.
func TestMain(m *testing.M) {
	clipboard.Unsupported = true
	os.Exit(m.Run())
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
		{"documentation", 0, issuereport.DocumentationURL, "help.docs", "page was opened", "draft"},
		{"faq", 1, issuereport.FAQURL, "help.faq", "page was opened", "draft"},
		{"feature", 3, "template=feature_request.md", "report.title", "issue draft was opened", ""},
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
			if h.App.Title() != i18n.T(tc.title) || !strings.Contains(s, tc.status) || tc.deny != "" && strings.Contains(s, tc.deny) {
				t.Fatalf("title %q or status wrong:\n%s", h.App.Title(), s)
			}
		})
	}
}
