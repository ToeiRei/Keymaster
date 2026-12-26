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
	kittest.Click(t, w, kit.YesID)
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

func TestChipShowsItsText(t *testing.T) {
	w := kittest.Window(t, nil, func(*gg.Window) gg.View { return kit.Chip("os:debian", "orange") })
	if !strings.Contains(kittest.Texts(w), "os:debian") {
		t.Fatalf("chip text missing:\n%s", kittest.Texts(w))
	}
}

func TestOldThemeNamesBecomeLightOrDark(t *testing.T) {
	for name, want := range map[string]string{"": kit.SystemTheme, "system": kit.SystemTheme, "gnome-dark": kit.DarkTheme, "gnome": kit.LightTheme, "nonsense": kit.SystemTheme} {
		if got := kit.ThemeName(name); got != want {
			t.Errorf("%q is %q, want %q", name, got, want)
		}
	}
}

func TestAClickBesideADialog(t *testing.T) {
	w := kittest.Window(t, nil, empty)
	open, cancelled := false, false
	body := func(*gg.Window) gg.View { return kit.Button("inside", "Inside", func(*gg.Window) {}) }
	at := func(x, y float32) {
		w.TestRender(nil)
		w.EventFn(&gg.Event{Type: gg.EventMouseDown, MouseX: x, MouseY: y})
		w.EventFn(&gg.Event{Type: gg.EventMouseUp, MouseX: x, MouseY: y})
		w.TestRender(nil)
	}
	width, height := w.WindowSize()
	for _, c := range []struct {
		name   string
		leave  kit.Leave
		closes bool
	}{{"reading", kit.ClickAway, true}, {"blocking", nil, false}, {"a form with something in it", func() bool { return open }, false}} {
		cancelled = false
		kit.Dialog(w, gg.DialogCfg{Title: "Title", Width: 300, OnCancelNo: func(*gg.Window) { cancelled = true }, CustomView: body}, c.leave)
		// on the card, beside its button
		at(float32(width)/2+100, float32(height)/2)
		if !w.DialogIsVisible() {
			t.Fatalf("%s: a click on the dialog closes it", c.name)
		}
		at(4, 4)
		if w.DialogIsVisible() == c.closes || cancelled != c.closes {
			t.Fatalf("%s: visible %v, cancelled %v", c.name, w.DialogIsVisible(), cancelled)
		}
		w.DialogDismiss()
	}
}
