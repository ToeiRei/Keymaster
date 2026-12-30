// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package devices is the page for the devices that may use the server from
// elsewhere: pair, unlock and remove them, and undo what one changed.
package devices

import (
	"context"
	"errors"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the page's own controls.
const (
	ID            = "devices"
	NameID        = "device_name"
	KeyID         = "device_key"
	LockID        = "devices_lock"
	UnlockID      = "devices_unlock"
	RollbackID    = "devices_rollback"
	PasswordID    = "devices_password"
	NewID         = "devices_password_new"
	AgainID       = "devices_password_again"
	FingerprintID = "devices_fingerprint"
)

// Page is the device list.
type Page struct {
	cl   client.Client
	list *crud.List[client.Device]
}

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

func column(id, title string, text func(client.Device) string) table.Column[client.Device] {
	return table.Column[client.Device]{ID: id, Title: i18n.T(title), Text: text}
}

// New is the device page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	p.list = crud.New(ID, i18n.T("device.entity_singular"), i18n.T("devices.entity_plural"),
		func(d client.Device) string { return strconv.Itoa(int(d.Id)) }, cl.ListDevices,
		column("name", "devices.name", func(d client.Device) string { return d.Name }),
		column("state", "devices.col_state", auditdisplay.DeviceState),
		column("seen", "devices.col_last_seen", func(d client.Device) string {
			if d.LastSeen.IsZero() {
				return i18n.T("devices.never")
			}
			return d.LastSeen.Local().Format("2006-01-02 15:04")
		}),
		column("address", "devices.col_address", func(d client.Device) string { return d.LastAddress }),
		column("fingerprint", "devices.col_fingerprint", func(d client.Device) string { return d.Fingerprint }),
	).
		Create(p.pair).
		Delete(func(ctx context.Context, ds []client.Device) error {
			for _, d := range ds {
				if d.Removed {
					continue
				}
				if err := cl.RemoveDevice(ctx, d.Id); err != nil {
					return err
				}
			}
			return nil
		}).
		Action(crud.Action[client.Device]{ID: LockID, Label: i18n.T("devices.lock"), Do: func(w *gg.Window, ds []client.Device) {
			p.work(w, "devices.lock", func(ctx context.Context) (string, error) { return "", cl.LockDevice(ctx, ds[0].Id) })
		}}).
		Action(crud.Action[client.Device]{ID: UnlockID, Label: i18n.T("devices.unlock"), Do: func(w *gg.Window, ds []client.Device) {
			p.work(w, "devices.unlock", func(ctx context.Context) (string, error) { return "", cl.UnlockDevice(ctx, ds[0].Id) })
		}}).
		Action(crud.Action[client.Device]{ID: RollbackID, Label: i18n.T("devices.rollback"), Do: p.rollback}).
		Action(crud.Action[client.Device]{ID: PasswordID, Label: i18n.T("devices.password"), Always: true, Editor: p.password}).
		Action(crud.Action[client.Device]{ID: FingerprintID, Label: i18n.T("devices.fingerprint"), Always: true, Do: func(w *gg.Window, _ []client.Device) {
			p.work(w, "devices.fingerprint", func(ctx context.Context) (string, error) {
				f, err := cl.ServerFingerprint(ctx)
				return i18n.T("devices.fingerprint_info", f), err
			})
		}})
	return p
}

// View is the page.
func (p *Page) View(w *gg.Window) gg.View { return p.list.View(w) }

// Refresh loads the list again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

// work runs fn, shows the text it returns, if any, or its error, and loads
// the list again.
func (p *Page) work(w *gg.Window, title string, fn func(context.Context) (string, error)) {
	text := ""
	kit.Busy(w, i18n.T(title), func(ctx context.Context) (err error) { text, err = fn(ctx); return err }, func(w *gg.Window, err error) {
		switch {
		case err != nil:
			kit.Error(w, i18n.T(title), errors.New(i18n.T("devices.failed", err)))
		case text != "":
			kit.Message(w, i18n.T(title), text)
		}
		p.list.Reload(w)
	})
}

func (p *Page) pair() *crud.Editor {
	name, key := "", ""
	return &crud.Editor{
		Title: i18n.T("crud.btn_create") + " · " + i18n.T("device.entity_singular"),
		Form: form.New(
			form.NewText(NameID, i18n.T("devices.name"), &name).Required(),
			form.NewText(KeyID, i18n.T("devices.key"), &key).Required(),
			form.Note(func() string { return i18n.T("devices.key_hint") }),
		),
		Save: func(ctx context.Context) error { _, err := p.cl.AddDevice(ctx, name, key); return err },
	}
}

// spans are the times a rollback offers, in hours.
var spans = []int{1, 2, 8, 24, 7 * 24}

// rollback asks for the time, shows what would be undone and asks again.
func (p *Page) rollback(w *gg.Window, ds []client.Device) {
	d, title := ds[0], i18n.T("devices.rollback")
	labels := make([]string, len(spans))
	for i, h := range spans {
		labels[i] = i18n.T("devices.rollback_span", h)
	}
	kit.Choose(w, title+" · "+d.Name, i18n.T("devices.rollback_hours")+"\n"+i18n.T("devices.rollback_hint"), labels, func(w *gg.Window, i int) {
		since := time.Now().Add(-time.Duration(spans[i]) * time.Hour)
		var r client.Rollback
		kit.Busy(w, title, func(ctx context.Context) (err error) { r, err = p.cl.PreviewRollback(ctx, d.Id, since); return err }, func(w *gg.Window, err error) {
			switch {
			case err != nil:
				kit.Error(w, title, errors.New(i18n.T("devices.failed", err)))
			case len(r.Undone) == 0:
				kit.Message(w, title, auditdisplay.Rollback(r))
			default:
				kit.Choose(w, title+" · "+d.Name, auditdisplay.Rollback(r), []string{title}, func(w *gg.Window, _ int) {
					p.work(w, "devices.rollback", func(ctx context.Context) (string, error) {
						done, err := p.cl.RollbackDevice(ctx, d.Id, since, r.Digest)
						return auditdisplay.RolledBack(done), err
					})
				})
			}
		})
	})
}

func (p *Page) password([]client.Device) *crud.Editor {
	password, again := "", ""
	return &crud.Editor{
		Title: i18n.T("devices.password"),
		Form: form.New(
			form.NewText(NewID, i18n.T("devices.password_new"), &password).Masked(),
			form.Note(func() string { return i18n.T("devices.password_hint") }),
			form.NewText(AgainID, i18n.T("devices.password_again"), &again).Masked(),
		),
		Save: func(ctx context.Context) error {
			if password != again {
				return errors.New(i18n.T("devices.password_differs"))
			}
			return p.cl.SetServerPassword(ctx, password)
		},
	}
}
