// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package devices is the page for the devices that may use the server from
// elsewhere: pair, unlock and remove them, and undo what one changed.
package devices

import (
	"context"
	"errors"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

type pairing struct {
	Name string `form:"name"`
	Key  string `form:"key"`
}

// New is the device list.
func New(cl client.Client) *crud.List[client.Device, client.DeviceId] {
	rows := func() []form.Part {
		return []form.Part{
			form.NewText("name", i18n.Text("devices.name")).Required(),
			form.NewText("key", i18n.Text("devices.key")).Hint(i18n.Text("devices.key_hint")).Required(),
		}
	}
	return crud.New(i18n.Text("device.entity_singular"), i18n.Text("devices.entity_plural"),
		func(d client.Device) client.DeviceId { return d.Id }, cl.ListDevices).
		Columns(
			widget.TextColumn(i18n.Text("devices.name"), widget.AutoWidth(), func(d client.Device) string { return d.Name }),
			widget.TextColumn(i18n.Text("devices.col_state"), layout.Fit(), auditdisplay.DeviceState),
			widget.TextColumn(i18n.Text("devices.col_last_seen"), layout.Fit(), lastSeen),
			widget.TextColumn(i18n.Text("devices.col_address"), widget.AutoWidth(), func(d client.Device) string { return d.LastAddress }),
			widget.TextColumn(i18n.Text("devices.col_fingerprint"), widget.AutoWidth(), func(d client.Device) string { return d.Fingerprint }),
		).
		Create(crud.CreateForm(rows, func(ctx context.Context, p pairing) (client.Device, error) { return cl.AddDevice(ctx, p.Name, p.Key) })).
		Delete(cl.RemoveDevice).
		Actions(
			crud.One(i18n.Text("devices.lock"), key.Binding{}, func(c *kit.Ctx, d client.Device) tea.Cmd {
				return work(c, "devices.lock", func(ctx context.Context) (string, error) { return "", cl.LockDevice(ctx, d.Id) })
			}),
			crud.One(i18n.Text("devices.unlock"), key.Binding{}, func(c *kit.Ctx, d client.Device) tea.Cmd {
				return work(c, "devices.unlock", func(ctx context.Context) (string, error) { return "", cl.UnlockDevice(ctx, d.Id) })
			}),
			crud.One(i18n.Text("devices.rollback"), key.Binding{}, func(c *kit.Ctx, d client.Device) tea.Cmd { return askHours(c, cl, d) }),
			crud.Always[client.Device](i18n.Text("devices.password"), key.Binding{}, func(c *kit.Ctx) tea.Cmd { return askPassword(c, cl) }),
			crud.Always[client.Device](i18n.Text("devices.fingerprint"), key.Binding{}, func(c *kit.Ctx) tea.Cmd {
				return work(c, "devices.fingerprint", func(ctx context.Context) (string, error) {
					f, err := cl.ServerFingerprint(ctx)
					return i18n.T("devices.fingerprint_info", f), err
				})
			}),
		).
		ReloadAfterChange()
}

func lastSeen(d client.Device) string {
	if d.LastSeen.IsZero() {
		return i18n.T("devices.never")
	}
	return d.LastSeen.Local().Format("2006-01-02 15:04")
}

type outcome struct {
	text string
	err  error
}

// work runs fn behind a popup, shows the text it returns, if any, or its
// error, and loads the list again.
func work(c *kit.Ctx, title string, fn func(context.Context) (string, error)) tea.Cmd {
	run := func(ctx context.Context, _ progress.Report) outcome {
		text, err := fn(ctx)
		return outcome{text, err}
	}
	progress.New(progress.Spinner, i18n.Text(title), run).Cancellable().Open(c, func(o outcome) tea.Cmd {
		switch {
		case o.err != nil:
			message.Open(c, message.Error, i18n.Text("devices.failed", o.err), nil)
		case o.text != "":
			message.Open(c, message.Info, i18n.RawText(o.text), nil)
		}
		return crud.Reload(c)
	})
	return nil
}

// ask is a popup form; submit runs after it closed.
func ask[D any](c *kit.Ctx, title string, initial D, submit func(D) tea.Cmd, parts ...form.Part) {
	f := form.New[D](append(parts, form.Row(
		form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
		form.NewButton(i18n.Text(title), form.Do(form.Submit), keys.Save()),
	).Right())...).SetInitial(initial).Compact().WindowTitle(i18n.Text(title)).
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, d D, err error) tea.Cmd {
			if err != nil {
				return nil
			}
			c.Close()
			return submit(d)
		})
	c.Open(f)
}

type hours struct {
	Hours int `form:"hours"`
}

func askHours(c *kit.Ctx, cl client.Client, d client.Device) tea.Cmd {
	ask(c, "devices.rollback", hours{2}, func(h hours) tea.Cmd { return preview(c, cl, d, time.Now().Add(-time.Duration(h.Hours)*time.Hour)) },
		form.NewNumber("hours", i18n.Text("devices.rollback_hours")).Range(1, 24*30).Hint(i18n.Text("devices.rollback_hint")))
	return nil
}

type previewed struct {
	r   client.Rollback
	err error
}

// preview shows what a rollback does and asks before it does it.
func preview(c *kit.Ctx, cl client.Client, d client.Device, since time.Time) tea.Cmd {
	run := func(ctx context.Context, _ progress.Report) previewed {
		r, err := cl.PreviewRollback(ctx, d.Id, since)
		return previewed{r, err}
	}
	progress.New(progress.Spinner, i18n.Text("devices.rollback"), run).Cancellable().Open(c, func(p previewed) tea.Cmd {
		switch {
		case p.err != nil:
			message.Open(c, message.Error, i18n.Text("devices.failed", p.err), nil)
		case len(p.r.Undone) == 0:
			message.Open(c, message.Info, i18n.RawText(auditdisplay.Rollback(p.r)), nil)
		default:
			choice.Open(c, i18n.RawText(auditdisplay.Rollback(p.r)),
				choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, ClickOutside: true},
				choice.Choice{Label: i18n.Text("devices.rollback"), Do: func() tea.Cmd {
					return work(c, "devices.rollback", func(ctx context.Context) (string, error) {
						r, err := cl.RollbackDevice(ctx, d.Id, since, p.r.Digest)
						return auditdisplay.RolledBack(r), err
					})
				}})
		}
		return nil
	})
	return nil
}

type passwords struct {
	Password string `form:"password"`
	Again    string `form:"again"`
}

func askPassword(c *kit.Ctx, cl client.Client) tea.Cmd {
	ask(c, "devices.password", passwords{}, func(p passwords) tea.Cmd {
		return work(c, "devices.password", func(ctx context.Context) (string, error) {
			if p.Password != p.Again {
				return "", errors.New(i18n.T("devices.password_differs"))
			}
			done := "devices.password_set"
			if p.Password == "" {
				done = "devices.password_removed"
			}
			return i18n.T(done), cl.SetServerPassword(ctx, p.Password)
		})
	},
		form.NewText("password", i18n.Text("devices.password_new")).Password().Hint(i18n.Text("devices.password_hint")),
		form.NewText("again", i18n.Text("devices.password_again")).Password())
	return nil
}
