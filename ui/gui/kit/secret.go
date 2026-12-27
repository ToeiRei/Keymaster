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
	// cfg is the dialog shown last, nil if it is not from [Dialog].
	cfg *gg.DialogCfg
	// own is a dialog that is there for the question only.
	own bool
	ask *secret
}

type secret struct {
	label, problem string
	text           string
	reply          chan bool
}

var slots sync.Map // *gg.Window -> *slot

func slotOf(w *gg.Window) *slot {
	s, _ := slots.LoadOrStore(w, &slot{})
	return s.(*slot)
}

// Dialog opens a dialog with a CustomView, which [AskSecret] can interrupt.
func Dialog(w *gg.Window, cfg gg.DialogCfg) {
	s := slotOf(w)
	s.cfg, s.own = &cfg, false
	s.open(w)
}

// open opens the dialog, or again to move the focus.
func (s *slot) open(w *gg.Window) {
	cfg := *s.cfg
	view, cancel := cfg.CustomView, cfg.OnCancelNo
	if s.ask != nil {
		cfg.FocusID = SecretID
	}
	cfg.CustomView = func(w *gg.Window) gg.View {
		if s.ask != nil {
			return s.askView()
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
	w.Dialog(cfg)
}

// show makes the question visible: in the open dialog, or in its own.
func (s *slot) show(w *gg.Window) {
	switch {
	case !w.DialogIsVisible():
		s.cfg, s.own = &gg.DialogCfg{DialogType: gg.DialogCustom, Width: 460, CustomView: func(*gg.Window) gg.View { return gg.Column(gg.ContainerCfg{}) }}, true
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

func (s *slot) askView() gg.View {
	a := s.ask
	done := func(w *gg.Window) { s.answer(w, true) }
	content := []gg.View{Wrapped(a.label)}
	if a.problem != "" {
		content = append(content, Styled(a.problem, gg.CurrentTheme().TextStyleError))
	}
	content = append(content, gg.Input(gg.InputCfg{
		ID:            SecretID,
		Text:          a.text,
		IsPassword:    true,
		Sizing:        gg.FillFit,
		A11YCfg:       gg.A11YCfg{A11YLabel: a.label},
		OnTextChanged: func(t string, _ gg.EventCtx) { a.text = t },
		OnEnter:       func(ctx gg.EventCtx) { done(ctx.Window) },
	}), Buttons(
		Button(SecretCancelID, i18n.T("crud.btn_cancel"), func(w *gg.Window) { s.answer(w, false) }),
		PrimaryButton(SecretOKID, i18n.T("popup.ok"), done),
	))
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: content})
}

// AskSecret asks for a password in the middle of background work, above an
// open dialog, and waits for the answer; problem says why it asks again.
// Never call it on the frame thread.
func AskSecret(ctx context.Context, w *gg.Window, label, problem string) (string, error) {
	a := &secret{label: label, problem: problem, reply: make(chan bool, 1)}
	w.QueueCommand(func(w *gg.Window) {
		s := slotOf(w)
		s.ask = a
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
