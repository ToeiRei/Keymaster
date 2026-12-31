// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
)

// farClient is a client whose server wants a password.
type farClient struct {
	client.Client
	ask client.AskPassword
}

func (f *farClient) SetAskPassword(ask client.AskPassword) { f.ask = ask }

func TestCallsWaitForThePassword(t *testing.T) {
	i18n.SetLang("en")
	cl := &farClient{Client: testui.NewClient()}
	h := kittest.New(t, New(Options{Client: cl}))
	h.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	type answer struct {
		password string
		err      error
	}
	ask := func(wrong error) chan answer {
		got := make(chan answer, 1)
		go func() {
			p, err := cl.ask(t.Context(), wrong)
			got <- answer{p, err}
		}()
		h.Await(func() bool { return strings.Contains(ansi.Strip(h.View()), i18n.T("password.prompt")) })
		return got
	}
	result := func(got chan answer) answer {
		t.Helper()
		select {
		case a := <-got:
			return a
		case <-time.After(5 * time.Second):
			t.Fatal("no answer")
			return answer{}
		}
	}

	got := ask(nil)
	h.Type("s3cret")
	if strings.Contains(ansi.Strip(h.View()), "s3cret") {
		t.Error("the password shows")
	}
	h.Press("ctrl+s")
	if a := result(got); a.password != "s3cret" || a.err != nil {
		t.Errorf("answer %+v", a)
	}

	got = ask(errors.New("wrong one"))
	if !strings.Contains(ansi.Strip(h.View()), "wrong one") {
		t.Error("does not say why it asks again")
	}
	h.Press("esc")
	if a := result(got); !errors.Is(a.err, client.ErrPasswordNeeded) {
		t.Errorf("cancelled: %+v", a)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := cl.ask(ctx, nil); err == nil {
		t.Error("asked for a call that is gone")
	}
}
