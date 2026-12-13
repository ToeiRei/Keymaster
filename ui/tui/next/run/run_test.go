// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package run

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

func TestSingleClosesWithResult(t *testing.T) {
	var result Result
	done := false
	i18n.SetLang("en")
	btn := widget.NewButtons(widget.Button{Label: i18n.RawText("go"), Press: func(c *kit.Ctx) tea.Cmd {
		op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
			pc <- client.ProgressAccount{0.5, i18n.RawText("halfway")}
			if ur.RequestText(i18n.RawText("Password?")) != "secret" {
				return errors.New("wrong password")
			}
			return nil
		}
		OpenSingle(c, i18n.RawText("Working"), "root@alpha", op, func(r Result) tea.Cmd { result, done = r, true; return nil })
		return nil
	}})
	h := kittest.New(t, btn)
	h.Send(tea.WindowSizeMsg{Width: 100, Height: 30})
	h.Press("enter")
	h.Settle()
	if s := ansi.Strip(h.View()); !strings.Contains(s, "Password?") || !strings.Contains(s, "root@alpha") {
		t.Fatalf("question or target missing:\n%s", s)
	}
	h.Type("secret")
	h.Press("ctrl+s")
	h.Settle()
	if !done || result.Err != nil || result.Cancelled {
		t.Fatalf("done %v, result %+v", done, result)
	}
	if s := ansi.Strip(h.View()); strings.Contains(s, "Working") {
		t.Fatalf("popup still open:\n%s", s)
	}
}
