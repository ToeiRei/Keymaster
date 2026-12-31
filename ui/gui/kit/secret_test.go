// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package kit_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

type secretAnswer struct {
	text string
	err  error
}

func askSecret(ctx context.Context, w *gg.Window, problem string) chan secretAnswer {
	got := make(chan secretAnswer, 1)
	kit.Go(w, func(context.Context) error {
		s, err := kit.AskSecret(ctx, w, "Server", "Password?", problem)
		got <- secretAnswer{s, err}
		return nil
	}, nil)
	return got
}

func TestAskSecretInterruptsADialog(t *testing.T) {
	w := kittest.Window(t, nil, empty)
	cancelled := false
	kit.Dialog(w, gg.DialogCfg{DialogType: gg.DialogCustom, Title: "Work", OnCancelNo: func(*gg.Window) { cancelled = true },
		CustomView: func(*gg.Window) gg.View { return kit.Button("work_button", "Work", func(*gg.Window) {}) }}, nil)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, "work_button") })

	got := askSecret(t.Context(), w, "wrong one")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.SecretID) })
	if !strings.Contains(kittest.Texts(w), "wrong one") {
		t.Error("does not say why it asks again")
	}
	kittest.Type(t, w, kit.SecretID, "s3cret")
	kittest.Click(t, w, kit.SecretOKID)
	kittest.Pump(t, w, func() bool { return len(got) == 1 && kittest.Shown(w, "work_button") })
	if a := <-got; a.text != "s3cret" || a.err != nil {
		t.Errorf("answer %+v", a)
	}

	got = askSecret(t.Context(), w, "")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.SecretID) })
	kittest.Click(t, w, kit.SecretCancelID)
	kittest.Pump(t, w, func() bool { return len(got) == 1 && kittest.Shown(w, "work_button") })
	if a := <-got; !errors.Is(a.err, kit.ErrNoAnswer) || cancelled {
		t.Errorf("answer %+v, dialog cancelled %v", a, cancelled)
	}
}

func TestAskSecretWithoutADialog(t *testing.T) {
	w := kittest.Window(t, nil, empty)
	kit.Message(w, "Title", "Read this first")
	got := askSecret(t.Context(), w, "")
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "Read this first") })
	if kittest.Shown(w, kit.SecretID) {
		t.Error("the question replaced a message")
	}
	w.DialogDismiss()
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.SecretID) })
	kittest.Type(t, w, kit.SecretID, "x")
	kittest.Click(t, w, kit.SecretOKID)
	kittest.Pump(t, w, func() bool { return len(got) == 1 && !w.DialogIsVisible() })

	ctx, cancel := context.WithCancel(t.Context())
	got = askSecret(ctx, w, "")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.SecretID) })
	cancel()
	kittest.Pump(t, w, func() bool { return len(got) == 1 && !w.DialogIsVisible() })
}
