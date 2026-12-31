// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package run is the dialog that runs a connector operation: progress per
// target, connector questions inside the dialog, cancel with Esc.
package run

import (
	"context"
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the dialog's controls.
const (
	CancelID = "run_cancel"
	CloseID  = "run_close"
	AnswerID = "run_answer"
	SubmitID = "run_submit"
	// AgainID tries once more; DetailsID opens the words of the failure and
	// CopyID copies them.
	AgainID   = "run_again"
	DetailsID = "run_details"
	CopyID    = "run_copy"
	rowsID    = "run_rows"
)

const (
	dialogWidth = 680
	// askWidth is for a question alone
	askWidth = 520
	// rowsChrome is the room the dialog needs around its rows
	rowsChrome = 360
)

// ChoiceID is the ID of the button for choice i of a connector question.
func ChoiceID(i int) string { return "run_choice_" + strconv.Itoa(i) }

// Result is how a run ended. Cancelled is only set if the cancel took effect:
// an operation past its point of no return still succeeds. Failed are the
// accounts that ended with an error.
type Result struct {
	Err       error
	Cancelled bool
	Failed    []client.AccountId
}

// target is a row of the dialog.
type target struct {
	id   client.AccountId
	name string
}

// run is one open dialog; only the frame thread touches it.
type run struct {
	title   string
	targets []target
	op      client.Operation
	single  bool
	// host is set for a run whose dialog shows the result, on one host
	host      *Host
	lights    stage.Rounds
	details   bool
	onDone    func(*gg.Window, Result)
	last      client.ProgressAccounts
	done      bool
	cancelled bool
	err       error
	cancel    context.CancelFunc
	req       *requester
	asking    *request
	answer    string
	oldFocus  string
	// onProgress is set for a run in the [Background].
	onProgress func(*gg.Window, client.ProgressAccounts)
}

// Open runs op over accounts in a dialog; onDone runs once the user closed it.
func Open(w *gg.Window, title string, op client.Operation, accounts []client.Account, onDone func(*gg.Window, Result)) {
	targets := make([]target, len(accounts))
	for i, a := range accounts {
		targets[i] = target{a.Id, a.String()}
	}
	start(w, &run{title: title, targets: targets, op: op, onDone: onDone})
}

// OpenSingle runs op on the target called name in a dialog that closes
// when the run ends; onDone then decides what follows.
func OpenSingle(w *gg.Window, title, name string, op client.SingleOperation, onDone func(*gg.Window, Result)) {
	start(w, &run{title: title, targets: []target{{0, name}}, op: client.AsOperation(op), single: true, onDone: onDone})
}

// Background runs op over accounts for a page that shows the progress
// itself; only the connector's questions open a dialog, called title. done
// runs at the end, and the returned function cancels.
func Background(w *gg.Window, title string, op client.Operation, accounts []client.AccountId, progress func(*gg.Window, client.ProgressAccounts), done func(*gg.Window, Result)) (cancel func()) {
	r := &run{title: title, op: op, onProgress: progress, onDone: done}
	for _, id := range accounts {
		r.targets = append(r.targets, target{id: id})
	}
	start(w, r)
	return r.stop
}

// start runs the operation and opens the dialog.
func start(w *gg.Window, r *run) {
	r.oldFocus = w.FocusID()
	ctx, cancel := context.WithCancel(w.Ctx())
	r.cancel = cancel
	r.req = newRequester(ctx, func(q request) {
		w.QueueCommand(func(w *gg.Window) { r.ask(w, q) })
	})
	ids := make([]client.AccountId, len(r.targets))
	for i, t := range r.targets {
		ids[i] = t.id
	}

	// The forwarder drains pc even after the window closed, so the
	// operation never blocks on a send; the queue keeps the order, so the
	// result arrives after the last progress.
	pc := make(chan client.ProgressAccounts)
	forwarded := make(chan struct{})
	go func() {
		defer close(forwarded)
		for p := range pc {
			w.QueueCommand(func(w *gg.Window) {
				r.last = p
				if r.onProgress != nil {
					r.onProgress(w, p)
				}
				w.InvalidateLayout()
			})
		}
	}()
	kit.Go(w, func(context.Context) error {
		err := r.op(ctx, r.req, pc, ids...)
		close(pc)
		<-forwarded
		return err
	}, r.finish)
	if r.onProgress == nil {
		r.show(w, CancelID)
	}
}

// show opens the dialog, again if it is open, to move the focus to the
// control focus names.
func (r *run) show(w *gg.Window, focus string) {
	width := float32(dialogWidth)
	switch {
	case r.onProgress != nil:
		width = askWidth
	case r.oneHost():
		width = hostWidth
	}
	kit.Dialog(w, gg.DialogCfg{
		Title:      r.title,
		Width:      width,
		FocusID:    focus,
		CustomView: r.view,
		OnCancelNo: r.escape,
	}, nil)
	if r.oneHost() && !r.done && r.asking == nil {
		r.light(w)
	}
}

// oneHost reports whether the dialog shows the way to a host.
func (r *run) oneHost() bool { return r.onProgress == nil && (r.single || r.host != nil) }

func (r *run) ask(w *gg.Window, q request) {
	if r.done {
		return
	}
	if r.onProgress != nil {
		r.oldFocus = w.FocusID()
	}
	r.asking, r.answer = &q, ""
	focus := AnswerID
	if q.choices != nil {
		// so Enter agrees to nothing by accident
		focus = CancelID
	}
	r.show(w, focus)
}

func (r *run) reply(w *gg.Window, v any) {
	r.asking = nil
	r.req.reply(v)
	if r.onProgress != nil {
		w.DialogDismiss()
		w.SetFocus(r.oldFocus)
		return
	}
	r.show(w, CancelID)
}

func (r *run) stop() {
	r.cancelled = true
	r.cancel()
}

func (r *run) finish(w *gg.Window, err error) {
	asked := r.asking != nil
	r.done, r.err, r.asking = true, err, nil
	r.cancel()
	if r.onProgress != nil {
		if asked {
			w.DialogDismiss()
		}
		r.onDone(w, r.result())
		return
	}
	if r.single {
		r.close(w)
		return
	}
	r.show(w, CloseID)
}

// close closes the dialog and hands over the result.
func (r *run) close(w *gg.Window) {
	w.DialogDismiss()
	r.closed(w)
}

func (r *run) closed(w *gg.Window) {
	w.SetFocus(r.oldFocus)
	if r.onDone != nil {
		r.onDone(w, r.result())
	}
}

// escape handles Esc, which has closed the dialog already: it aborts a
// question, else cancels the run, or closes the dialog once it ended.
func (r *run) escape(w *gg.Window) {
	switch {
	case r.done:
		r.closed(w)
	case r.asking != nil:
		var abort any = ""
		if r.asking.choices != nil {
			abort = -1
		}
		r.reply(w, abort)
	default:
		r.stop()
		r.show(w, CancelID)
	}
}

func (r *run) result() Result {
	return Result{r.err, client.Aborted(r.err, r.cancelled, r.last), r.last.Failed()}
}

func (r *run) view(w *gg.Window) gg.View {
	if r.onProgress != nil {
		if r.asking == nil {
			return kit.DialogBody(w)
		}
		return kit.DialogBody(w, r.questionView(w)...)
	}
	if r.oneHost() {
		return r.hostView(w)
	}
	s, room := stage.New(w), kit.Room(w)
	parts := []gg.View{s.Progress(room, r.title, int(r.percent()*100), 100), r.rowsView(w, s, room)}
	if text, c := r.summary(s); text != "" {
		parts = append(parts, s.Paragraph(text, c, stage.SizeText, false, room))
	}
	if r.asking != nil {
		parts = append(parts, r.questionView(w)...)
	} else {
		parts = append(parts, r.buttonsView())
	}
	return kit.DialogBody(w, parts...)
}

func (r *run) percent() float32 {
	if len(r.last.Accounts) == 0 {
		return 0
	}
	return float32(r.last.Progress())
}

// rowsView lists the targets with their state.
func (r *run) rowsView(w *gg.Window, s *stage.Stage, room float32) gg.View {
	inner := room - 2*stage.Pad - 18 - 12
	rows := make([]gg.View, len(r.targets))
	for i, tg := range r.targets {
		icon, c, status := r.status(s, tg)
		rows[i] = stage.ListLine(room, 48, s.Icon(icon, 18, c), stage.Column(inner, 2,
			s.Paragraph(tg.name, s.Colors.Text, stage.SizeText, true, inner),
			s.Paragraph(status, c, stage.SizeSmall, false, inner)))
	}
	list := s.Sheet(room, "", nil, rows...)
	list.ID, list.Scrollable, list.ScrollMode, list.ScrollbarCfgY = rowsID, true, gg.ScrollVerticalOnly, s.Scrollbar()
	list.MaxHeight = max(stage.Under(w)-rowsChrome, 120)
	return gg.Column(list)
}

// status is the state or error of t, with its icon and color.
func (r *run) status(s *stage.Stage, t target) (icon string, c gg.Color, text string) {
	p := r.last.Accounts[t.id]
	switch {
	case p == nil:
		return stage.IconLog, s.Muted, "…"
	case p.Err != nil:
		return stage.IconWarn, s.Bad, p.Err.Error()
	case r.done && r.err == nil && !client.Aborted(r.err, r.cancelled, r.last):
		return stage.IconCheck, s.Good, i18n.T("deploy.op_success")
	case p.Status != nil:
		return stage.IconLog, s.Muted, p.Status.String()
	}
	return stage.IconLog, s.Muted, "…"
}

// summary describes the end of the run, or the cancelling in progress.
func (r *run) summary(s *stage.Stage) (string, gg.Color) {
	failed := r.last.Errors()
	switch {
	case !r.done && r.cancelled:
		return i18n.T("deploy.op_cancelling"), s.Muted
	case !r.done:
		return "", s.Muted
	case client.Aborted(r.err, r.cancelled, r.last):
		return i18n.T("deploy.op_cancelled"), s.Warn
	case r.err != nil:
		return i18n.T("deploy.op_failed", r.err), s.Bad
	case failed > 0:
		return i18n.T("deploy.op_some_failed", failed, len(r.targets)), s.Bad
	}
	return i18n.T("deploy.op_all_succeeded", len(r.targets)), s.Good
}

func (r *run) buttonsView() gg.View {
	if r.done {
		return kit.Buttons(r.button(CloseID, "popup.ok", true, r.close))
	}
	return kit.Buttons(r.button(CancelID, "crud.btn_cancel", false, func(*gg.Window) { r.stop() }))
}

func (r *run) button(id, label string, primary bool, do func(*gg.Window)) gg.View {
	if primary {
		return kit.PrimaryButton(id, i18n.T(label), do)
	}
	return kit.Button(id, i18n.T(label), do)
}
