// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// passwords asks for the server's password above whatever is open, while
// the call that needs it waits.
type passwords struct{ asks chan passwordAsk }

type passwordAsk struct {
	// ctx is of the call.
	ctx   context.Context
	wrong error
	// reply has room for the answer.
	reply chan passwordAnswer
}

type passwordAnswer struct {
	password string
	err      error
}

func newPasswords(cl client.Client) *passwords {
	p := &passwords{make(chan passwordAsk)}
	client.OnPassword(cl, p.ask)
	return p
}

func (p *passwords) ask(ctx context.Context, wrong error) (string, error) {
	a := passwordAsk{ctx, wrong, make(chan passwordAnswer, 1)}
	select {
	case p.asks <- a:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case r := <-a.reply:
		return r.password, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// listen waits for the next question.
func (p *passwords) listen(c *kit.Ctx) tea.Cmd {
	return c.Go(func(ctx context.Context) tea.Msg {
		select {
		case a := <-p.asks:
			return a
		case <-ctx.Done():
			return nil
		}
	})
}

// open shows the popup for a.
func (a passwordAsk) open(c *kit.Ctx) {
	if a.ctx.Err() != nil {
		return
	}
	type answer struct {
		Password string `form:"password"`
	}
	var parts []form.Part
	if a.wrong != nil {
		parts = append(parts, form.NewLabel(i18n.RawText(a.wrong.Error())))
	}
	parts = append(parts,
		form.NewText("password", i18n.Text("password.prompt")).Password(),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("password.submit"), form.Do(form.Submit), keys.Save()),
		).Right(),
	)
	reply := func(r passwordAnswer) {
		select {
		case a.reply <- r:
		default:
		}
	}
	f := form.New[answer](parts...).Compact().WindowTitle(i18n.Text("password.title")).
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, d answer, _ error) tea.Cmd {
			reply(passwordAnswer{d.Password, nil})
			c.Close()
			return nil
		})
	c.Open(f, kit.OnClose(func() tea.Cmd { reply(passwordAnswer{"", client.ErrPasswordNeeded}); return nil }))
}
