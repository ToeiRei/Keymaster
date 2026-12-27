// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows the dialog that runs one operation on one host, with its
// progress and outcome.

package run

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

const (
	// hostWidth is the width of the dialog about one host.
	hostWidth = 560
	// lightID is the animation of its picture, lightRound how long the light
	// takes from one end to the other.
	lightID    = "run_way"
	lightRound = 2200 * time.Millisecond
)

// atLeast is how long the way is shown: a run that is over at once would only
// flash. A variable for the tests.
var atLeast = 700 * time.Millisecond

// Host is an operation on one host whose result the dialog shows.
type Host struct {
	// Title is what is done, Name the account, Done what a success means.
	Title, Name, Done string
	Op                client.SingleOperation
	// Found is what a success has found out; it may be nil.
	Found func() []client.HostInfo
	// Closed runs once the user closed the dialog.
	Closed func(*gg.Window, Result)
}

// OpenHost runs h in a dialog that shows how far it got and lets the user try
// again.
func OpenHost(w *gg.Window, h Host) {
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		began := time.Now()
		err := h.Op(ctx, ur, pc)
		select {
		case <-ctx.Done():
		case <-time.After(atLeast - time.Since(began)):
		}
		return err
	}
	start(w, &run{title: h.Title, targets: []target{{0, h.Name}}, op: client.AsOperation(op), host: &h, onDone: h.Closed})
}

// again starts the operation once more in the same dialog.
func (r *run) again(w *gg.Window) {
	before := r.oldFocus
	next := &run{title: r.title, targets: r.targets, op: r.op, host: r.host, onDone: r.onDone}
	start(w, next)
	next.oldFocus = before
}

// light moves the light of the picture while the run is at work.
func (r *run) light(w *gg.Window) {
	r.lights.Start(w, lightID, lightRound, 0, 0, func(w *gg.Window) bool {
		return !r.done && r.asking == nil && w.DialogIsVisible()
	})
}

// failure is why the run on one host ended, nil if it went well.
func (r *run) failure() error {
	if p := r.last.Accounts[r.targets[0].id]; p != nil && p.Err != nil {
		return p.Err
	}
	return r.err
}

// hostView is the dialog about one host: the way there, and below it where the
// run is or how it ended.
func (r *run) hostView(w *gg.Window) gg.View {
	s, room := stage.New(w), kit.Room(w)
	err, cancelled := r.failure(), client.Aborted(r.err, r.cancelled, r.last)
	var way Way
	switch {
	case !r.done:
		way.Light, _ = r.lights.Pass(0)
	case cancelled:
	case err != nil:
		way = wayOf(err)
	default:
		way.Arrived = true
	}
	const pad = 20
	var parts []gg.View
	if r.host != nil {
		parts = append(parts, s.Paragraph(r.targets[0].name, s.Muted, stage.SizeText, false, room))
	}
	parts = append(parts, gg.Column(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Color: s.Soft, Radius: gg.RadiusPx(stage.CardRadius), Padding: gg.PadVH(pad, 0), HAlign: gg.HAlignCenter,
		Content: []gg.View{way.View(s, room)}})))
	switch {
	case r.asking != nil:
		return kit.DialogBody(w, append(parts, r.questionView(w)...)...)
	case !r.done:
		return kit.DialogBody(w, append(parts, s.Paragraph(r.doing(), s.Muted, stage.SizeText, false, room), r.buttonsView())...)
	}
	return kit.DialogBody(w, append(parts, r.outcome(s, room, err, cancelled)...)...)
}

// doing is what the run is at.
func (r *run) doing() string {
	if r.cancelled {
		return i18n.T("deploy.op_cancelling")
	}
	if p := r.last.Accounts[r.targets[0].id]; p != nil && p.Status != nil {
		return sentence(p.Status.String())
	}
	return i18n.T("gui.way.connecting")
}

// sentence is text with a capital at its start: messages begin small, to stand
// behind others. A host at the start stays as it is.
func sentence(text string) string {
	if word, _, _ := strings.Cut(text, " "); strings.ContainsAny(strings.TrimRight(word, ".:"), ".:@_") {
		return text
	}
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}

// wayOf is where err ended the way. What a connector tells of a test that was
// under way already says it better than any picture.
func wayOf(err error) Way {
	if own(err) {
		return Way{}
	}
	return WayTo(client.FailureOf(err))
}

// own reports whether err is worded for the user and has more to say than its
// kind, such as that a file is left to check.
func own(err error) bool {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if m, ok := e.(i18n.Localized); ok && strings.HasPrefix(m.MessageID(), "errors.connector.probe_") {
			return true
		}
	}
	return client.FailureOf(err) == client.FailureOther
}

// outcome tells how the run ended, what helps, and what one can do.
func (r *run) outcome(s *stage.Stage, room float32, err error, cancelled bool) []gg.View {
	say := func(title, text string) gg.View {
		views := []gg.View{s.Paragraph(title, s.Colors.Text, stage.SizeText, true, room)}
		if text != "" {
			views = append(views, s.Paragraph(text, s.Muted, stage.SizeText, false, room))
		}
		return stage.Column(room, 4, views...)
	}
	shut := r.button(CloseID, "gui.way.close", false, r.close)
	retry := kit.PrimaryButton(AgainID, i18n.T("gui.flow.retry"), r.again)
	switch {
	case cancelled:
		return []gg.View{say(i18n.T("deploy.op_cancelled"), ""), kit.Buttons(shut, retry)}
	case err == nil:
		if r.host == nil {
			return []gg.View{kit.Buttons(shut)}
		}
		parts := []gg.View{say(i18n.T("gui.way.works"), r.host.Done)}
		if r.host.Found != nil {
			if info := r.host.Found(); len(info) > 0 {
				facts := make([][2]string, len(info))
				for i, h := range info {
					facts[i] = [2]string{h.Label.String(), h.Value.String()}
				}
				parts = append(parts, gg.Column(s.Sheet(room, "", nil, s.Facts(room, facts...))))
			}
		}
		return append(parts, kit.Buttons(r.button(CloseID, "gui.way.done", true, r.close)))
	case own(err):
		return []gg.View{say(i18n.T("gui.way.failed"), sentence(err.Error())), kit.Buttons(shut, retry)}
	}
	name := "gui.failure." + string(client.FailureOf(err))
	said := strings.Join(strings.Fields(err.Error()), " ")
	const pad = 12
	details := s.Disclosure(DetailsID, "", i18n.T("gui.way.details"), room, r.details, func(*gg.Window) { r.details = !r.details },
		gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, pad, pad, stage.Pad), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignTop, Content: []gg.View{
			s.Paragraph(said, s.Muted, stage.SizeSmall, false, room-stage.Pad-pad-32), s.CopyTool(CopyID, said, i18n.T("gui.flow.copy"), i18n.T("gui.flow.copied"))}})))
	return []gg.View{say(i18n.T(name), i18n.T(name+"_hint")), gg.Column(s.Sheet(room, "", nil, details)), kit.Buttons(shut, retry)}
}
