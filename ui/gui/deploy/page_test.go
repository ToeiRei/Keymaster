// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

func page(t *testing.T, kind Kind, cl client.Client) (*Page, *gg.Window) {
	t.Helper()
	p := NewPage(kind, cl)
	w := kittest.Window(t, nil, p.View)
	kittest.Pump(t, w, func() bool { return p.loaded })
	return p, w
}

func dirtyCount(t *testing.T, cl client.Client) int {
	t.Helper()
	d, err := cl.ListAccountsDirty(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(d)
}

func TestDeployDirtyThenRefresh(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	n := dirtyCount(t, cl)
	if n == 0 {
		t.Fatal("fixture has no dirty accounts")
	}
	p, w := page(t, Deploy, cl)
	if len(p.selected()) != n {
		t.Fatalf("%d selected, want %d", len(p.selected()), n)
	}
	kittest.Click(t, w, Deploy.StartID())
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, run.CloseID) })
	kittest.Click(t, w, run.CloseID)
	kittest.Pump(t, w, func() bool { return !p.loading && len(p.data.dirty) == dirtyCount(t, cl) })
	if dirtyCount(t, cl) >= n {
		t.Fatalf("still %d dirty", dirtyCount(t, cl))
	}
}

func TestVerifyWithoutAccountsSaysSo(t *testing.T) {
	_, w := page(t, Verify, testui.NewClient())
	kittest.Click(t, w, Verify.StartID())
	if !strings.Contains(kittest.Texts(w), "No outdated accounts.") {
		t.Fatal("no message")
	}
}
