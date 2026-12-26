// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package run is the dialog that runs a connector operation: progress per
// target, connector questions inside the dialog, cancel with Esc.
package run

import (
	"cmp"
	"context"
	"fmt"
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
	rowsID   = "run_rows"
	barID    = "run_progress"
)

const (
	dialogWidth = 680
	nameWidth   = 240
	rowsHeight  = 360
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
	title     string
	targets   []target
	op        client.Operation
	single    bool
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
	kit.Dialog(w, gg.DialogCfg{
		Title:      r.title,
		Width:      dialogWidth,
		FocusID:    focus,
		CustomView: r.view,
		OnCancelNo: r.escape,
	}, nil)
}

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
		focus = ChoiceID(0)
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
		var question []gg.View
		if r.asking != nil {
			question = r.questionView()
		}
		return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: question})
	}
	content := []gg.View{
		gg.ProgressBar(gg.ProgressBarCfg{ID: barID, Percent: r.percent(), Sizing: gg.FillFit, TextShow: true}),
		r.rowsView(),
	}
	if s, style := r.summary(); s != "" {
		content = append(content, kit.Styled(s, style))
	}
	if r.asking != nil {
		content = append(content, r.questionView()...)
	} else {
		content = append(content, r.buttonsView())
	}
	return gg.Column(gg.ContainerCfg{
		Sizing:  gg.FillFit,
		Padding: gg.NoPadding,
		Spacing: gg.SpacingMedium,
		Content: content,
	})
}

func (r *run) percent() float32 {
	if len(r.last.Accounts) == 0 {
		return 0
	}
	return float32(r.last.Progress())
}

// rowsView lists the targets with their state.
func (r *run) rowsView() gg.View {
	rows := make([]gg.View, 0, len(r.targets))
	for _, tg := range r.targets {
		status, style := r.status(tg)
		rows = append(rows, gg.Row(gg.ContainerCfg{
			Sizing:  gg.FillFit,
			Padding: gg.NoPadding,
			Content: []gg.View{
				gg.Column(gg.ContainerCfg{
					Width:   nameWidth,
					Sizing:  gg.FixedFit,
					Padding: gg.NoPadding,
					Content: []gg.View{gg.Text(gg.TextCfg{Text: tg.name, Mode: gg.TextModeWrap, Sizing: gg.FillFit})},
				}),
				gg.Text(gg.TextCfg{Text: status, TextStyle: style, Mode: gg.TextModeWrap, Sizing: gg.FillFit}),
			},
		}))
	}
	return gg.Column(gg.ContainerCfg{
		ID:         rowsID,
		Sizing:     gg.FillFit,
		MaxHeight:  rowsHeight,
		Scrollable: true,
		Padding:    gg.NewPadding(0, stage.BarRoom, 0, 0),
		Spacing:    gg.SpacingSmall,
		Content:    rows,
	})
}

// status is the state or error of t.
func (r *run) status(t target) (string, gg.TextStyle) {
	th := gg.CurrentTheme()
	p := r.last.Accounts[t.id]
	switch {
	case p == nil:
		return "…", th.TextStyleSecondary
	case p.Err != nil:
		return "✗ " + p.Err.Error(), th.TextStyleError
	case r.done && r.err == nil && !client.Aborted(r.err, r.cancelled, r.last):
		return "✓ " + i18n.T("deploy.op_success"), th.TextStyleSuccess
	case p.Status != nil:
		return p.Status.String(), th.TextStyleDef
	}
	return "…", th.TextStyleSecondary
}

// summary describes the end of the run, or the cancelling in progress.
func (r *run) summary() (string, gg.TextStyle) {
	th := gg.CurrentTheme()
	failed := r.last.Errors()
	switch {
	case !r.done && r.cancelled:
		return i18n.T("deploy.op_cancelling"), th.TextStyleSecondary
	case !r.done:
		return "", th.TextStyleSecondary
	case client.Aborted(r.err, r.cancelled, r.last):
		return i18n.T("deploy.op_cancelled"), th.TextStyleWarning
	case r.err != nil:
		return i18n.T("deploy.op_failed", r.err), th.TextStyleError
	case failed > 0:
		return i18n.T("deploy.op_some_failed", failed, len(r.targets)), th.TextStyleError
	}
	return i18n.T("deploy.op_all_succeeded", len(r.targets)), th.TextStyleSuccess
}

// questionView asks the connector's question in place of the buttons.
func (r *run) questionView() []gg.View {
	q := r.asking
	if q.choices != nil {
		prompt := cmp.Or[fmt.Stringer](q.prompt, i18n.Text("deploy.op_connector_choice"))
		buttons := make([]gg.View, 0, len(q.choices)+1)
		for i, c := range q.choices {
			buttons = append(buttons, gg.Button(gg.ButtonCfg{
				ID:      ChoiceID(i),
				Label:   c.String(),
				OnClick: func(ctx gg.EventCtx) { r.reply(ctx.Window, i); ctx.Consume() },
			}))
		}
		buttons = append(buttons, r.button(CancelID, "crud.btn_cancel", false, func(w *gg.Window) { r.reply(w, -1) }))
		return []gg.View{kit.Wrapped(prompt.String()), gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: buttons})}
	}
	return []gg.View{
		kit.Wrapped(q.prompt.String()),
		gg.Input(gg.InputCfg{
			ID:            AnswerID,
			Text:          r.answer,
			Sizing:        gg.FillFit,
			OnTextChanged: func(s string, _ gg.EventCtx) { r.answer = s },
			OnEnter:       func(ctx gg.EventCtx) { r.reply(ctx.Window, r.answer); ctx.Consume() },
		}),
		kit.Buttons(
			r.button(CancelID, "crud.btn_cancel", false, func(w *gg.Window) { r.reply(w, "") }),
			r.button(SubmitID, "deploy.op_submit", true, func(w *gg.Window) { r.reply(w, r.answer) }),
		),
	}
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
