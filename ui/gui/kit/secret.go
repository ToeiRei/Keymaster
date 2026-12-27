// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package kit

import (
	"context"
	"errors"
	"sync"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the question of [AskSecret].
const (
	SecretID       = "kit_secret"
	SecretOKID     = "kit_secret_ok"
	SecretCancelID = "kit_secret_cancel"
)

// ErrNoAnswer is returned by [AskSecret] when the user cancelled.
var ErrNoAnswer = errors.New("cancelled")

// slot is the dialog of a window. A question asked while it is open takes
// its place until it is answered. Only the frame thread may use it.
type slot struct {
	// cfg is the dialog shown last, nil for a [note].
	cfg *gg.DialogCfg
	// own is a dialog that is there for the question only.
	own bool
	// leave is that of cfg
	leave Leave
	ask   *secret
}

type secret struct {
	title, label, problem string
	text                  string
	reply                 chan bool
}

var slots sync.Map // *gg.Window -> *slot

func slotOf(w *gg.Window) *slot {
	s, _ := slots.LoadOrStore(w, &slot{})
	return s.(*slot)
}

// open opens the dialog, or again to move the focus.
func (s *slot) open(w *gg.Window) {
	cfg := *s.cfg
	view, cancel := cfg.CustomView, cfg.OnCancelNo
	if s.ask != nil {
		cfg.Title, cfg.Width, cfg.FocusID = s.ask.title, askWidth, SecretID
	}
	cfg.CustomView = func(w *gg.Window) gg.View {
		if s.ask != nil {
			return s.ask.view(w, s)
		}
		return view(w)
	}
	cfg.OnCancelNo = func(w *gg.Window) {
		switch {
		case s.ask != nil:
			s.answer(w, false)
		case cancel != nil:
			cancel(w)
		}
	}
	dress(w, cfg, func() bool { return s.ask == nil && s.leave != nil && s.leave() })
}

// show makes the question visible: in the open dialog, or in its own.
func (s *slot) show(w *gg.Window) {
	switch {
	case !w.DialogIsVisible():
		// answered, it still shows the question while it fades out
		a := s.ask
		s.cfg, s.leave, s.own = &gg.DialogCfg{CustomView: func(w *gg.Window) gg.View { return a.view(w, s) }}, nil, true
	case s.cfg == nil:
		// a message; the question follows once it is closed
		return
	}
	s.open(w)
}

func (s *slot) answer(w *gg.Window, ok bool) {
	a := s.ask
	if a == nil {
		return
	}
	s.ask = nil
	a.reply <- ok
	if s.own {
		if w.DialogIsVisible() {
			w.DialogDismiss()
		}
		return
	}
	if s.cfg != nil {
		s.open(w)
	}
}

func (a *secret) view(w *gg.Window, s *slot) gg.View {
	st, room := stage.New(w), Room(w)
	done := func(w *gg.Window) { s.answer(w, true) }
	field := st.Input(stage.Input{ID: SecretID, Value: a.text, Label: a.title, Masked: true, Bad: a.problem != "",
		Change: func(_ *gg.Window, v string) { a.text, a.problem = v, "" }, Enter: done})
	return DialogBody(w,
		st.Paragraph(a.label, st.Muted, stage.SizeText, false, room),
		st.Labelled("", field, "", a.problem, room),
		Buttons(
			Button(SecretCancelID, i18n.T("crud.btn_cancel"), func(w *gg.Window) { s.answer(w, false) }),
			PrimaryButton(SecretOKID, i18n.T("password.submit"), done),
		))
}

// AskSecret asks for a password in the middle of background work, above an
// open dialog, and waits for the answer; label says what for, problem why it
// asks again.
// Never call it on the frame thread.
func AskSecret(ctx context.Context, w *gg.Window, title, label, problem string) (string, error) {
	a := &secret{title: title, label: label, problem: problem, reply: make(chan bool, 1)}
	w.QueueCommand(func(w *gg.Window) {
		s := slotOf(w)
		s.ask = a
		stage.HideSecrets(w)
		s.show(w)
	})
	// a dialog that closed or was replaced took the question with it
	again := time.NewTicker(300 * time.Millisecond)
	defer again.Stop()
	for {
		select {
		case ok := <-a.reply:
			if !ok {
				return "", ErrNoAnswer
			}
			return a.text, nil
		case <-ctx.Done():
			w.QueueCommand(func(w *gg.Window) {
				if s := slotOf(w); s.ask == a {
					s.answer(w, false)
				}
			})
			return "", ctx.Err()
		case <-again.C:
			w.QueueCommand(func(w *gg.Window) {
				if s := slotOf(w); s.ask == a && !w.DialogIsVisible() {
					s.show(w)
				}
			})
		}
	}
}
