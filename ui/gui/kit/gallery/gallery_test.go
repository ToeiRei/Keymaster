// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gallery

import (
	"testing"

	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func TestGalleryOpensEveryDialog(t *testing.T) {
	p := New()
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	for _, id := range []string{MessageID, ErrorID, ConfirmID, ChooseID, DetailsID} {
		kittest.Click(t, w, id)
		w.TestRender(nil)
		if !w.DialogIsVisible() {
			t.Fatalf("%s opens no dialog", id)
		}
		w.DialogDismiss()
		w.TestRender(nil)
	}
	kittest.Click(t, w, AskID)
	kittest.Pump(t, w, w.DialogIsVisible)
	kittest.Click(t, w, kit.SecretCancelID)
	kittest.Pump(t, w, func() bool { return p.status == "password done" })
	kittest.Click(t, w, BusyID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.BusyCancelID) })
	kittest.Click(t, w, kit.BusyCancelID)
	kittest.Pump(t, w, func() bool { return p.status == "busy done: context canceled" })
	w.ScrollToView(kittest.ID(t, w, "gallery_validate"))
	w.TestRender(nil)
	kittest.Click(t, w, "gallery_validate")
	if p.status != "valid: false" {
		t.Fatalf("status %q: the required text is empty", p.status)
	}
}
