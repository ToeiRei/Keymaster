// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func empty(*gg.Window) gg.View { return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill}) }

func TestLoadDeliversOnTheFrameThread(t *testing.T) {
	w := kittest.Window(t, nil, empty)
	var got string
	var gotErr error
	kit.Load(w, func(context.Context) (string, error) { return "keys", errors.New("partial") },
		func(_ *gg.Window, v string, err error) { got, gotErr = v, err })
	kittest.Pump(t, w, func() bool { return got != "" })
	if got != "keys" || gotErr == nil {
		t.Fatalf("got %q, %v", got, gotErr)
	}
}

// Closing the window cancels the work's context, so Wait returns.
func TestWorkEndsWithTheWindow(t *testing.T) {
	w := kittest.Window(t, nil, empty)
	started := make(chan struct{})
	kit.Go(w, func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }, nil)
	<-started
	w.WindowCleanup()
	kit.Wait()
}

func TestConfirmRunsYes(t *testing.T) {
	w := kittest.Window(t, nil, empty)
	yes := false
	kit.Confirm(w, "Delete?", "Really?", func(*gg.Window) { yes = true })
	w.TestRender(nil)
	// go-gui gives Yes the dialog's focus ID with ":1"
	ids := w.EffectiveIDs()
	var yesID string
	for _, id := range ids {
		if strings.HasSuffix(id, ":1") {
			yesID = id
		}
	}
	if yesID == "" {
		t.Fatalf("no Yes button in %v", ids)
	}
	if err := w.TestClick(yesID); err != nil {
		t.Fatal(err)
	}
	if !yes {
		t.Fatal("yes did not run")
	}
}

func TestLocaleUsesOurTexts(t *testing.T) {
	i18n.SetLang("de")
	t.Cleanup(func() { i18n.SetLang("en") })
	l := kit.Locale()
	if l.StrYes != "Ja" || l.ID != "de-DE" {
		t.Fatalf("locale %s, yes %q", l.ID, l.StrYes)
	}
}

func TestChoosePicksAndChains(t *testing.T) {
	w := kittest.Window(t, nil, empty)
	picked := -1
	kit.Choose(w, "Type", "Which?", []string{"a", "b"}, func(w *gg.Window, i int) {
		picked = i
		kit.Message(w, "Done", "picked")
	})
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(1)) })
	kittest.Click(t, w, kit.ChooseID(1))
	w.TestRender(nil)
	if picked != 1 || !w.DialogIsVisible() {
		t.Fatalf("picked %d, follow-up shown %v", picked, w.DialogIsVisible())
	}
}

func TestDetailsLeavesEmptyFieldsOut(t *testing.T) {
	w := kittest.Window(t, nil, empty)
	kit.Details(w, "Entry", []kit.Group{
		{Heading: "", Fields: []kit.Field{{Label: "Time", Value: "now"}, {Label: "Host", Value: ""}}},
		{Heading: "Empty", Fields: []kit.Field{{Label: "Nothing", Value: ""}}},
		{Heading: "Outcome", Fields: []kit.Field{{Label: "result", Value: "success"}}},
	})
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.DetailsCloseID) })
	s := kittest.Texts(w)
	for _, want := range []string{"Time", "now", "Outcome", "success"} {
		if !strings.Contains(s, want) {
			t.Errorf("details miss %q:\n%s", want, s)
		}
	}
	for _, unwanted := range []string{"Host", "Empty", "Nothing"} {
		if strings.Contains(s, unwanted) {
			t.Errorf("details show %q:\n%s", unwanted, s)
		}
	}
	kittest.Click(t, w, kit.DetailsCloseID)
	w.TestRender(nil)
	if w.DialogIsVisible() {
		t.Fatal("still open")
	}
}

func TestThemesOfferTheSystemFirst(t *testing.T) {
	names := kit.Themes()
	if names[0] != kit.SystemTheme || !slices.Contains(names, "dark") || !slices.Contains(names, "light") {
		t.Fatalf("themes %v", names)
	}
	w := kittest.Window(t, nil, empty)
	kit.ApplyTheme(w, "light")
	kit.ApplyTheme(w, "no such theme")
}

func TestPathBreaksAfterSeparators(t *testing.T) {
	w := kittest.Window(t, nil, func(*gg.Window) gg.View { return kit.Path("Log", `C:\Users\me/logs\km.log`) })
	w.TestRender(nil)
	if s := kittest.Texts(w); !strings.Contains(s, "Log\nC:\\\nUsers\\\nme/\nlogs\\\nkm.log") {
		t.Fatalf("path parts:\n%q", s)
	}
}

func TestRingShowsItsText(t *testing.T) {
	w := kittest.Window(t, nil, func(*gg.Window) gg.View { return kit.Ring("os:debian", "orange") })
	w.TestRender(nil)
	if !strings.Contains(kittest.Texts(w), "os:debian") {
		t.Fatalf("ring text missing:\n%s", kittest.Texts(w))
	}
}
