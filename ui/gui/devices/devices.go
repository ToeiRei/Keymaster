// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package devices is the page for the devices that may use the server from
// elsewhere: pair, lock, unlock and remove them, and undo what one changed.
package devices

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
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
	RemoveID      = "devices_remove"
	ServerID      = "devices_server"
	PasswordID    = "devices_password"
	NewID         = "devices_password_new"
	AgainID       = "devices_password_again"
	FingerprintID = "devices_fingerprint"
	CloseID       = "devices_fingerprint_close"
)

// states of a device, as the filter names them
const (
	active  = "active"
	locked  = "locked"
	removed = "removed"
)

// Page is the device list.
type Page struct {
	cl   client.Client
	list *crud.List[client.Device]
}

var (
	_ kit.Refresher = (*Page)(nil)
	_ kit.Headed    = (*Page)(nil)
	_ kit.Subtitled = (*Page)(nil)
	_ kit.Placed    = (*Page)(nil)
)

func state(d client.Device) string {
	switch {
	case d.Removed:
		return removed
	case d.Locked:
		return locked
	}
	return active
}

// when is t for people, or that it never was.
func when(t time.Time) string {
	if t.IsZero() {
		return i18n.T("devices.never")
	}
	return t.Local().Format("2006-01-02 15:04")
}

func columns() []table.Column[client.Device] {
	muted := func(client.Device) table.Look { return table.Look{Tone: kit.ToneMuted} }
	return []table.Column[client.Device]{
		{ID: "name", Title: i18n.T("devices.name"), Width: 160, Fill: true, Text: func(d client.Device) string { return d.Name },
			Look: func(d client.Device) table.Look {
				if d.Removed {
					return table.Look{Tone: kit.ToneMuted}
				}
				return table.Look{Bold: true}
			}},
		{ID: "state", Title: i18n.T("devices.col_state"), Width: 112, Text: auditdisplay.DeviceState, Look: func(d client.Device) table.Look {
			tone := map[string]kit.Tone{active: kit.ToneGood, locked: kit.ToneBad, removed: kit.ToneMuted}[state(d)]
			return table.Look{Tone: tone, Pill: true}
		}},
		{ID: "seen", Title: i18n.T("devices.col_last_seen"), Width: 152, Rank: 1, Text: func(d client.Device) string { return when(d.LastSeen) }, Look: muted,
			Compare: func(a, b client.Device) int { return a.LastSeen.Compare(b.LastSeen) }},
		{ID: "address", Title: i18n.T("devices.col_address"), Width: 140, Rank: 2, Text: func(d client.Device) string { return d.LastAddress }, Look: muted},
		{ID: "fingerprint", Title: i18n.T("devices.col_fingerprint"), Width: 300, Hidden: true, Text: func(d client.Device) string { return d.Fingerprint }, Look: muted},
	}
}

// New is the device page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	p.list = crud.New(ID, i18n.T("device.entity_singular"), i18n.T("devices.entity_plural"),
		func(d client.Device) string { return strconv.FormatInt(int64(d.Id), 10) }, cl.ListDevices, columns()...).
		Headed().
		Detail(p.detail).
		CreateLabel(i18n.T("gui.devices.add")).
		Create(p.pair).
		FilterBy("state", stage.IconVerify, i18n.T("devices.col_state"), states, func(d client.Device, values []string) bool {
			return slices.Contains(values, state(d))
		}).
		Blank(crud.Blank{Picture: picture, Title: i18n.T("gui.devices.blank_title"), Text: i18n.T("gui.devices.blank_text")}).
		Action(crud.Action[client.Device]{ID: UnlockID, Label: i18n.T("devices.unlock"), Icon: stage.IconVerify, Main: true,
			For: func(d client.Device) bool { return state(d) == locked }, Do: p.unlock}).
		Action(crud.Action[client.Device]{ID: LockID, Label: i18n.T("devices.lock"), Icon: stage.IconLock,
			For: func(d client.Device) bool { return state(d) == active }, Do: p.lock}).
		Action(crud.Action[client.Device]{ID: RollbackID, Label: i18n.T("devices.rollback"), Icon: stage.IconReload,
			Do: func(w *gg.Window, ds []client.Device) { p.rollback(w, ds[0]) }}).
		Action(crud.Action[client.Device]{ID: RemoveID, Label: i18n.T("gui.devices.remove"), Icon: stage.IconTrash, Many: true, Danger: true, Line: true, Key: kit.Delete,
			For: func(d client.Device) bool { return !d.Removed }, Do: p.remove})
	return p
}

func states() []stage.Option {
	return []stage.Option{
		{Value: active, Label: i18n.T("devices.state_active")},
		{Value: locked, Label: i18n.T("devices.state_locked")},
		{Value: removed, Label: i18n.T("devices.state_removed")},
	}
}

// View is the page; in a wide window the details stand beside the list.
func (p *Page) View(w *gg.Window) gg.View {
	return p.list.View(w)
}

// Subtitle says what devices are for.
func (p *Page) Subtitle() string { return i18n.T("gui.devices.subtitle") }

// Actions are the buttons of the header. What concerns the server itself is
// in a menu; it is there without devices too, as a password comes first.
func (p *Page) Actions(w *gg.Window) []gg.View {
	menu := stage.New(w).MoreButton(ServerID, i18n.T("gui.devices.server"), []stage.Item{
		{ID: PasswordID, Icon: stage.IconKey, Label: i18n.T("devices.password"), Do: func(w *gg.Window) { p.list.OpenEditor(w, p.password()) }},
		{ID: FingerprintID, Icon: stage.IconVerify, Label: i18n.T("devices.fingerprint"), Do: p.fingerprint},
	}, nil)
	if p.list.Loaded() && len(p.list.All()) == 0 {
		return []gg.View{menu}
	}
	return append([]gg.View{menu}, p.list.Actions(w)...)
}

// Refresh loads the list again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

// Command does what a shortcut asks of the list.
func (p *Page) Command(w *gg.Window, c kit.Command) bool { return p.list.Command(w, c) }

// Place shows the device or the filters pl names.
func (p *Page) Place(w *gg.Window, pl kit.Place) { p.list.Place(w, pl) }

func fail(w *gg.Window, title string, err error) {
	kit.Error(w, title, errors.New(i18n.T("devices.failed", err)))
}

// change runs fn and loads the list again.
func (p *Page) change(w *gg.Window, title string, fn func(context.Context) error) {
	kit.Go(w, fn, func(w *gg.Window, err error) {
		if err != nil {
			fail(w, title, err)
		}
		p.list.Reload(w)
	})
}

func (p *Page) lock(w *gg.Window, ds []client.Device) {
	p.change(w, i18n.T("devices.lock"), func(ctx context.Context) error { return p.cl.LockDevice(ctx, ds[0].Id) })
}

func (p *Page) unlock(w *gg.Window, ds []client.Device) {
	p.change(w, i18n.T("devices.unlock"), func(ctx context.Context) error { return p.cl.UnlockDevice(ctx, ds[0].Id) })
}

func (p *Page) remove(w *gg.Window, ds []client.Device) {
	title := i18n.T("gui.devices.remove")
	question := i18n.T("gui.devices.remove_one", ds[0].Name)
	if len(ds) > 1 {
		question = i18n.T("gui.devices.remove_many", len(ds))
	}
	kit.ConfirmDanger(w, title, question, title, func(w *gg.Window) {
		p.change(w, title, func(ctx context.Context) error {
			for _, d := range ds {
				if err := p.cl.RemoveDevice(ctx, d.Id); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func (p *Page) pair() *crud.Editor {
	name, key := "", ""
	return &crud.Editor{
		Title:     i18n.T("gui.devices.add"),
		SaveLabel: i18n.T("gui.devices.add"),
		Form: form.New(
			form.NewText(NameID, i18n.T("devices.name"), &name).Placeholder(i18n.T("gui.devices.name_placeholder")).Required(),
			form.NewText(KeyID, i18n.T("devices.key"), &key).Mono().Placeholder(i18n.T("public_key.form.key_placeholder")).
				Hint(i18n.T("devices.key_hint")).Required(),
		),
		Save: func(ctx context.Context) error { _, err := p.cl.AddDevice(ctx, name, key); return err },
	}
}

func (p *Page) password() *crud.Editor {
	password, again := "", ""
	return &crud.Editor{
		Title: i18n.T("devices.password"),
		Form: form.New(
			form.NewText(NewID, i18n.T("devices.password_new"), &password).Masked().Hint(i18n.T("devices.password_hint")),
			form.NewText(AgainID, i18n.T("devices.password_again"), &again).Masked(),
		),
		Warn: func() string {
			if password == "" && again == "" {
				return i18n.T("gui.devices.password_none")
			}
			return ""
		},
		Save: func(ctx context.Context) error {
			if password != again {
				return errors.New(i18n.T("devices.password_differs"))
			}
			return p.cl.SetServerPassword(ctx, password)
		},
	}
}

// fingerprint shows the server's fingerprint, to compare it on a device.
func (p *Page) fingerprint(w *gg.Window) {
	title := i18n.T("devices.fingerprint")
	kit.Load(w, p.cl.ServerFingerprint, func(w *gg.Window, f string, err error) {
		if err != nil {
			fail(w, title, err)
			return
		}
		kit.Dialog(w, gg.DialogCfg{Title: title, Width: 560, FocusID: CloseID, CustomView: func(w *gg.Window) gg.View {
			s, room := stage.New(w), kit.Room(w)
			return kit.DialogBody(w,
				s.Paragraph(i18n.T("gui.devices.fingerprint_text"), s.Muted, stage.SizeText, false, room),
				s.Fingerprint(stage.Fingerprint{ID: FingerprintID + "_value", Value: f, Label: i18n.T("devices.col_fingerprint"), Copy: i18n.T("gui.copy_fingerprint"), Copied: i18n.T("gui.flow.copied")}, room),
				kit.Buttons(kit.PrimaryButton(CloseID, i18n.T("crud.close"), func(w *gg.Window) { w.DialogDismiss() })))
		}}, kit.ClickAway)
	})
}
