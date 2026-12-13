// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form_test

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type login struct {
	User string `form:"user"`
	Port string `form:"port"`
}

func newLogin(submits *int) (*form.Form[login], *form.Text, *form.Text) {
	user := form.NewText("user", i18n.RawText("User")).Required()
	port := form.NewText("port", i18n.RawText("Port")).Hint(i18n.RawText("1-65535")).Validate(func(s string) error {
		if strings.Trim(s, "0123456789") != "" {
			return errors.New("digits only")
		}
		return nil
	})
	f := form.New[login](
		user,
		port,
		form.NewButton(i18n.RawText("Save"), form.Do(form.Submit), keys.Save()),
	).OnSubmit(func(*kit.Ctx, login, error) tea.Cmd { *submits++; return nil })
	return f, user, port
}

func TestSubmitBlockedUntilValid(t *testing.T) {
	var submits int
	f, user, _ := newLogin(&submits)
	h := kittest.New(t, f)
	h.Press("tab")
	h.Press("ctrl+s")
	if submits != 0 || !errors.Is(user.Err(), form.ErrRequired) {
		t.Fatalf("submits=%d err=%v", submits, user.Err())
	}
	if s := ansi.Strip(h.View()); !strings.Contains(s, "User *") || !strings.Contains(s, form.ErrRequired.Error()) {
		t.Fatalf("label marker or error missing:\n%s", s)
	}
	h.Type("x")
	if user.Err() != nil {
		t.Fatalf("typing should clear the error: %v", user.Err())
	}
	h.Press("ctrl+s")
	if submits != 1 {
		t.Fatalf("valid form did not submit")
	}
}

func TestSubmitFocusesFirstInvalid(t *testing.T) {
	var submits int
	f, _, port := newLogin(&submits)
	h := kittest.New(t, f)
	h.Type("root")
	h.Press("tab")
	h.Type("2x")
	h.Press("tab")
	h.Press("enter")
	if submits != 0 || port.Err() == nil {
		t.Fatalf("submits=%d err=%v", submits, port.Err())
	}
	h.Press("backspace")
	if port.Err() != nil || f.FocusedChild() != port {
		t.Fatalf("port should be focused and valid now: %v", port.Err())
	}
}

func TestLeavingAChangedFieldValidates(t *testing.T) {
	var submits int
	f, user, port := newLogin(&submits)
	h := kittest.New(t, f)
	h.Press("tab")
	if user.Err() != nil {
		t.Fatalf("untouched field must not be checked on leave")
	}
	h.Type("a")
	h.Press("tab")
	if port.Err() == nil {
		t.Fatalf("changed field should be checked on leave")
	}
	if s := ansi.Strip(h.View()); strings.Contains(s, "1-65535") {
		t.Fatalf("the error replaces the hint:\n%s", s)
	}
}

func TestDisabledAndResetClearErrors(t *testing.T) {
	var submits int
	f, user, _ := newLogin(&submits)
	h := kittest.New(t, f)
	user.Disabled = true
	h.Press("ctrl+s")
	if submits != 1 {
		t.Fatalf("a disabled required field must not block submit")
	}
	user.Disabled = false
	f.SetError("user", errors.New("taken"))
	h.Send(nil)
	if s := ansi.Strip(h.View()); !strings.Contains(s, "taken") {
		t.Fatalf("SetError not shown:\n%s", s)
	}
	if f.Validate() {
		t.Fatalf("required field is empty, Validate should fail")
	}
	f.Reset(nil)
	if user.Err() != nil {
		t.Fatalf("reset should clear errors: %v", user.Err())
	}
}
