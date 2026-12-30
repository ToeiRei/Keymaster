// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows the dialog that previews and undoes the changes a device
// made in a chosen time.

package devices

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the dialog that undoes changes.
const (
	SpanID   = "rollback_span"
	UndoID   = "rollback_undo"
	CancelID = "rollback_cancel"
	DeployID = "rollback_deploy"
)

const (
	previewHeight = 300
	// maxRows is how many values of each kind the preview lists
	maxRows = 100
)

// spans are the times a rollback offers, in hours.
var spans = []int{1, 2, 8, 24, 7 * 24}

// undo is the dialog that undoes what a device changed: one picks the time
// and sees at once what that means.
type undo struct {
	p     *Page
	d     client.Device
	hours int
	// since is when those hours began, the same for the preview and the run
	since time.Time
	// preview is that of the hours in shown, 0 before the first
	preview client.Rollback
	shown   int
	// gen drops the previews of times picked before
	gen int
	err string
	// changed is set if the last run did nothing, as its preview was outdated
	changed bool
	running bool
	// closed is set once the dialog is gone; what a run came to is then said
	// on its own
	closed bool
	// database is the one this undoes changes in
	database string
	// done is what was undone, nil before
	done *client.Rollback
}

// rollback opens the dialog for d.
func (p *Page) rollback(w *gg.Window, d client.Device) {
	u := &undo{p: p, d: d, database: kit.Database(w)}
	u.open(w)
	u.pick(w, 24)
}

func (u *undo) open(w *gg.Window) {
	u.closed = false
	kit.Dialog(w, gg.DialogCfg{Title: i18n.T("devices.rollback") + " · " + u.d.Name, Width: 640, FocusID: CancelID, CustomView: u.view,
		OnCancelNo: func(*gg.Window) { u.closed = true }}, nil)
}

func (u *undo) close(w *gg.Window) {
	u.closed = true
	w.DialogDismiss()
}

func span(hours int) string {
	if hours > 24 {
		return i18n.T("gui.devices.days", hours/24)
	}
	return i18n.T("devices.rollback_span", hours)
}

// pick loads what undoing the last hours would do.
func (u *undo) pick(w *gg.Window, hours int) {
	if u.running || u.hours == hours {
		return
	}
	u.hours, u.since, u.changed = hours, time.Now().Add(-time.Duration(hours)*time.Hour), false
	u.load(w)
}

// load gets the preview of the time picked, also again.
func (u *undo) load(w *gg.Window) {
	u.err, u.shown = "", 0
	u.gen++
	gen, hours, since := u.gen, u.hours, u.since
	kit.Load(w, func(ctx context.Context) (client.Rollback, error) {
		return u.p.cl.PreviewRollback(ctx, u.d.Id, since)
	}, func(_ *gg.Window, r client.Rollback, err error) {
		if gen != u.gen {
			return
		}
		u.preview, u.shown = r, hours
		if err != nil {
			u.err = i18n.T("devices.failed", err)
		}
	})
}

func (u *undo) run(w *gg.Window) {
	if u.running || u.shown != u.hours {
		return
	}
	u.running, u.err, u.changed = true, "", false
	since, digest := u.since, u.preview.Digest
	kit.Load(w, func(ctx context.Context) (client.Rollback, error) {
		return u.p.cl.RollbackDevice(ctx, u.d.Id, since, digest)
	}, func(w *gg.Window, r client.Rollback, err error) {
		u.running = false
		switch {
		case errors.Is(err, client.ErrRollbackChanged) && !u.closed:
			u.changed = true
			u.load(w)
		case err != nil:
			u.err = i18n.T("devices.failed", err)
		default:
			u.done = &r
		}
		u.p.list.Reload(w)
		if u.closed {
			kit.WhenFree(w, func(w *gg.Window) { u.tell(w, err) })
		}
	})
}

// tell says what the run came to after its dialog was closed.
func (u *undo) tell(w *gg.Window, err error) {
	title := i18n.T("devices.rollback") + " · " + u.d.Name
	elsewhere := kit.Database(w) != u.database
	if elsewhere {
		title += " · " + u.database
	}
	switch {
	case err != nil:
		kit.Error(w, title, err)
	case elsewhere:
		// a deploy from here would go on in a database no longer in sight
		text := i18n.T("devices.rollback_done", len(u.done.Undone))
		if n := len(u.done.Accounts); n > 0 {
			text += " " + u.left(n)
		}
		kit.Message(w, title, text)
	default:
		// the hosts may still have to be told
		u.open(w)
	}
}

// left says that the hosts of n accounts do not know yet.
func (u *undo) left(n int) string {
	if n == 1 {
		return i18n.T("gui.devices.deploy_one")
	}
	return i18n.T("devices.rollback_deploy", n)
}

// deploy goes on to the accounts whose hosts do not know yet.
func (u *undo) deploy(w *gg.Window) {
	ids := u.done.Accounts
	kit.Load(w, func(ctx context.Context) ([]client.Account, error) { return u.p.cl.GetAccounts(ctx, ids...) },
		func(w *gg.Window, as []client.Account, err error) {
			if err != nil {
				u.err = err.Error()
				return
			}
			w.DialogDismiss()
			deploy.Run(w, deploy.Deploy, u.p.cl, as, u.p.list.Reload)
		})
}

func (u *undo) view(w *gg.Window) gg.View {
	s, room := stage.New(w), kit.Room(w)
	if u.done != nil {
		return u.outcome(w, s, room)
	}
	options := make([]stage.Option, len(spans))
	for i, h := range spans {
		options[i] = stage.Option{Value: strconv.Itoa(h), Label: span(h)}
	}
	views := []gg.View{
		s.Labelled(i18n.T("devices.rollback_hours"), s.Segment(SpanID, options, strconv.Itoa(u.hours), room, func(w *gg.Window, v string) {
			if h, err := strconv.Atoi(v); err == nil {
				u.pick(w, h)
			}
		}), i18n.T("devices.rollback_hint"), "", room),
		u.previewed(s, room),
	}
	switch {
	case u.err != "":
		views = append(views, s.Banner(room, stage.ToneBad, stage.IconWarn, u.err, ""))
	case u.changed:
		views = append(views, s.Banner(room, stage.ToneWarn, stage.IconWarn, i18n.T("gui.devices.rollback_changed"), ""))
	}
	ok := stage.Button{ID: UndoID, Label: i18n.T("devices.rollback"), Kind: stage.Primary, Danger: true, Busy: u.running}
	if u.shown == u.hours && len(u.preview.Undone) > 0 {
		ok.Do = u.run
	}
	return kit.DialogBody(w, append(views, kit.Buttons(kit.Button(CancelID, i18n.T("crud.btn_cancel"), u.close), s.Button(ok)))...)
}

// previewed keeps its height, so nothing moves when one picks another time.
func (u *undo) previewed(s *stage.Stage, width float32) gg.View {
	inner := width - 2*stage.Pad
	var views []gg.View
	part := func(title string, t stage.Tone, n int, row func(int) gg.View) {
		if n == 0 {
			return
		}
		rows := []gg.View{s.SheetHead(width, title, s.Badge(strconv.Itoa(n), t))}
		for i := range min(n, maxRows) {
			rows = append(rows, stage.ListLine(width, 44, row(i)))
		}
		if n > maxRows {
			rows = append(rows, stage.ListLine(width, 44, s.Text(i18n.T("devices.rollback_more", n-maxRows), s.Muted, stage.SizeSmall, false)))
		}
		views = append(views, stage.Column(width, 0, s.Divided(rows...)...))
	}
	r := u.preview
	part(i18n.T("gui.devices.undone"), stage.ToneGood, len(r.Undone), func(i int) gg.View { return change(s, r.Undone[i], inner, true) })
	part(i18n.T("gui.devices.kept"), stage.ToneMuted, len(r.Kept), func(i int) gg.View { return change(s, r.Kept[i], inner, false) })
	part(i18n.T("gui.devices.hosts"), stage.ToneWarn, len(r.OnHosts), func(i int) gg.View {
		l := r.OnHosts[i]
		return stage.Row(inner, 8, s.Text(i18n.T("audit.action."+l.Action), s.Colors.Text, stage.SizeText, false), stage.Gap(), s.Text(when(l.Timestamp), s.Muted, stage.SizeSmall, false))
	})
	box := stage.Bare(gg.ContainerCfg{Width: width, Color: s.Soft, Radius: gg.RadiusPx(8), Padding: gg.NoPadding, Spacing: gg.NoSpacing, Content: s.Divided(views...)})
	if len(views) == 0 {
		box.HAlign, box.VAlign = gg.HAlignCenter, gg.VAlignMiddle
		if u.shown == u.hours && u.err == "" {
			box.Content = []gg.View{s.Icon(stage.IconCheck, 24, s.Good), s.Centered(i18n.T("devices.rollback_nothing"), s.Muted, stage.SizeText, false, inner)}
			box.Spacing = gg.SpacingPx(8)
		}
	}
	return gg.Column(s.ScrollList(box, "rollback_preview", previewHeight))
}

// change is what one value is now and, if undone, what it is again.
func change(s *stage.Stage, c client.AuditChange, width float32, undone bool) gg.View {
	row := auditdisplay.ChangeRow(c)
	views := []gg.View{s.Paragraph(row.Key, s.Muted, stage.SizeSmall, false, width)}
	before, after := cmp.Or(c.Before, "–"), cmp.Or(c.After, "–")
	both := s.TextWidth(before, stage.SizeText, false) + s.TextWidth(after, stage.SizeText, true) + 40
	switch {
	case row.Value == "":
	case undone && !c.Secret && both <= width:
		views = append(views, stage.Row(width, 8, s.Text(before, s.Bad, stage.SizeText, false), s.Icon(stage.IconArrow, 16, s.Muted), s.Text(after, s.Good, stage.SizeText, true)))
	default:
		views = append(views, s.Paragraph(row.Value, s.Colors.Text, stage.SizeText, false, width))
	}
	return stage.Column(width, 2, views...)
}

// outcome tells what was undone and what is left to do.
func (u *undo) outcome(w *gg.Window, s *stage.Stage, room float32) gg.View {
	views := []gg.View{s.Banner(room, stage.ToneGood, stage.IconCheck, i18n.T("devices.rollback_done", len(u.done.Undone)), "")}
	if u.err != "" {
		views = append(views, s.Banner(room, stage.ToneBad, stage.IconWarn, u.err, ""))
	}
	end := kit.Button(CancelID, i18n.T("crud.close"), u.close)
	if n := len(u.done.Accounts); n > 0 {
		views = append(views, s.Paragraph(u.left(n), s.Muted, stage.SizeText, false, room))
		return kit.DialogBody(w, append(views, kit.Buttons(end, kit.PrimaryButton(DeployID, i18n.T("menu.deploy"), u.deploy, kit.Icon(stage.IconUpload))))...)
	}
	return kit.DialogBody(w, append(views, kit.Buttons(end))...)
}
