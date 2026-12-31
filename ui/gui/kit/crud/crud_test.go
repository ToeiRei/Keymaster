// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// store is a list of names, safe for the background work.
type store struct {
	mu    sync.Mutex
	names []string
}

func (s *store) list(context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.names), nil
}

func (s *store) add(n string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names = append(s.names, n)
}

func (s *store) get() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.names)
}

func names(s *store) *List[string] {
	editor := func(n *string) *Editor {
		return &Editor{
			Title: "Name",
			Form:  form.New(form.NewText("name_field", "Name", n).Required()),
			Warn: func() string {
				if strings.HasPrefix(*n, "x") {
					return "names with x are odd"
				}
				return ""
			},
			Save: func(context.Context) error { s.add(*n); return nil },
		}
	}
	return New("names", "name", "names", func(n string) string { return n }, s.list,
		table.Column[string]{ID: "name", Title: "Name", Text: func(n string) string { return n }}).
		Create(func() *Editor { var n string; return editor(&n) }).
		Delete(func(_ context.Context, rs []string) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.names = slices.DeleteFunc(s.names, func(n string) bool { return slices.Contains(rs, n) })
			return nil
		}).
		Filter("short", func(n string) bool { return len(n) <= 4 })
}

func loaded(t *testing.T, l *List[string]) *gg.Window {
	w := kittest.Window(t, nil, l.View)
	kittest.Pump(t, w, func() bool { return l.loaded })
	return w
}

func TestCreateValidatesWarnsAndReloads(t *testing.T) {
	s := &store{names: []string{"alpha"}}
	l := names(s)
	w := loaded(t, l)
	kittest.Click(t, w, "names_create")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, SaveID) })
	kittest.Click(t, w, SaveID)
	if !strings.Contains(kittest.Texts(w), "required") {
		t.Fatal("empty name saved")
	}
	kittest.Type(t, w, "name_field", "xeno")
	kittest.Click(t, w, SaveID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, SaveAnywayID) })
	if !strings.HasSuffix(w.FocusID(), SaveAnywayID) {
		t.Fatalf("focus on %q", w.FocusID())
	}
	kittest.Click(t, w, SaveAnywayID)
	kittest.Pump(t, w, func() bool { return len(l.Table().Items()) == 2 })
	if !slices.Equal(s.get(), []string{"alpha", "xeno"}) || w.DialogIsVisible() {
		t.Fatalf("stored %v, dialog %v", s.get(), w.DialogIsVisible())
	}
}

// The key to save does nothing to a dialog that is saving, was cancelled or
// is only seen fading out.
func TestSavingByKeyHappensOnce(t *testing.T) {
	s := &store{}
	l := names(s)
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View { stage.FreshSave(w); return kit.Leaving(w, l.View(w)) })
	kittest.Pump(t, w, func() bool { return l.loaded })
	stage.Still(w, false)
	open := func(name string) {
		kittest.Pump(t, w, func() bool { return kittest.Shown(w, "names_create") })
		kittest.Click(t, w, "names_create")
		kittest.Pump(t, w, func() bool { return w.DialogIsVisible() && kittest.Shown(w, SaveID) })
		kittest.Type(t, w, "name_field", name)
		// a dialog that is not there yet has nothing to fade out
		in := time.Now().Add(400 * time.Millisecond)
		kittest.Pump(t, w, func() bool { return time.Now().After(in) })
		w.TestRender(nil)
	}
	open("once")
	stage.PressSave(w)
	stage.PressSave(w)
	kittest.Pump(t, w, func() bool { return !w.DialogIsVisible() })
	w.TestRender(nil)
	if !kittest.Shown(w, SaveID) {
		t.Fatal("the dialog does not fade out")
	}
	if stage.PressSave(w) {
		t.Error("the picture of the dialog saves")
	}
	kittest.Pump(t, w, func() bool { return !l.Loading() })

	open("never")
	kittest.Click(t, w, CancelID)
	w.TestRender(nil)
	if stage.PressSave(w) {
		t.Error("saves what was cancelled")
	}
	kit.Wait()
	w.FrameFn()
	if got := s.get(); !slices.Equal(got, []string{"once"}) {
		t.Errorf("stored %v", got)
	}
}

func TestDeleteAsksFirst(t *testing.T) {
	s := &store{names: []string{"alpha", "beta"}}
	l := names(s)
	w := loaded(t, l)
	l.Table().Select("beta")
	w.TestRender(nil)
	kittest.Click(t, w, "names_delete")
	w.TestRender(nil)
	kittest.Click(t, w, kit.YesID)
	kittest.Pump(t, w, func() bool { return len(l.Table().Items()) == 1 })
	if !slices.Equal(s.get(), []string{"alpha"}) {
		t.Fatalf("left %v", s.get())
	}
}

func TestFilterToggles(t *testing.T) {
	s := &store{names: []string{"alpha", "beta"}}
	l := names(s)
	w := loaded(t, l)
	kittest.Choose(t, w, FilterID("names"), stage.ChoiceID(ShowID("names"), "0"))
	if got := l.Table().Items(); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("filtered %v", got)
	}
	if s := kittest.Texts(w); !strings.Contains(s, "1 of 2 names") {
		t.Fatalf("no count:\n%s", s)
	}
	kittest.Click(t, w, ClearID("names"))
	if len(l.Table().Items()) != 2 {
		t.Fatal("filter did not turn off")
	}
}

func TestSearchWithoutMatchesOffersAWayBack(t *testing.T) {
	l := names(&store{names: []string{"alpha", "beta"}})
	w := loaded(t, l)
	kittest.Type(t, w, SearchID("names"), "zzz")
	if s := kittest.Texts(w); !strings.Contains(s, "No matches") {
		t.Fatalf("texts:\n%s", s)
	}
	kittest.Click(t, w, ClearID("names"))
	if n := len(l.Table().Visible()); n != 2 {
		t.Fatalf("%d after clearing", n)
	}
}

func TestEmptyListOffersToCreate(t *testing.T) {
	l := names(&store{})
	w := loaded(t, l)
	if s := kittest.Texts(w); !strings.Contains(s, "No names yet") || !kittest.Shown(w, "names_create") {
		t.Fatalf("texts:\n%s", s)
	}
}

func TestMoreActionsThanFitAreInAMenu(t *testing.T) {
	l := names(&store{names: []string{"alpha"}})
	ran := ""
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		l.Action(Action[string]{ID: "names_" + id, Label: "Do " + id, Many: true, Do: func(*gg.Window, []string) { ran = id }})
	}
	w := loaded(t, l)
	l.Table().Select("alpha")
	w.TestRender(nil)
	if kittest.Shown(w, "names_f") {
		t.Fatal("too many buttons")
	}
	kittest.Click(t, w, MoreID("names"))
	w.TestRender(nil)
	kittest.Click(t, w, "names_f")
	if ran != "f" {
		t.Fatalf("ran %q", ran)
	}
}

func TestAlwaysActionNeedsNoSelection(t *testing.T) {
	s := &store{names: []string{"alpha"}}
	var got []string
	ran := false
	l := names(s).Action(Action[string]{ID: "names_any", Label: "Any", Always: true, Do: func(_ *gg.Window, rs []string) { ran, got = true, rs }})
	w := loaded(t, l)
	kittest.Click(t, w, "names_any")
	if !ran || len(got) != 0 {
		t.Fatalf("ran %v with %v", ran, got)
	}
}

func TestEditorFocusesTheFirstField(t *testing.T) {
	l := names(&store{names: []string{"alpha"}})
	w := loaded(t, l)
	kittest.Click(t, w, "names_create")
	kittest.Pump(t, w, func() bool { return strings.HasSuffix(w.FocusID(), "name_field") })
}

func TestGroupingsInTheToolbar(t *testing.T) {
	s := &store{names: []string{"alpha", "beta", "anna"}}
	initial := func(n string) [][]table.GroupKey { return [][]table.GroupKey{{{Text: n[:1]}}} }
	l := names(s).Groupings(table.Grouping[string]{Label: "Initial", Levels: []string{"Initial"}, Paths: initial})
	w := loaded(t, l)
	if !kittest.Shown(w, DisplayID("names")) || l.group >= 0 {
		t.Fatalf("select or headers before grouping:\n%s", kittest.Texts(w))
	}
	kittest.Choose(t, w, DisplayID("names"), stage.ChoiceID(GroupID("names"), "0"))
	if s := kittest.Texts(w); !strings.Contains(s, "a\n2\n") || !strings.Contains(s, "b\n1\n") {
		t.Fatalf("grouped:\n%s", s)
	}
	l.SetGroup(-1)
	w.TestRender(nil)
	if strings.Contains(kittest.Texts(w), "a\n2\n") {
		t.Fatal("still grouped")
	}
}

func TestHoldReservesTheRecordWhileItsEditorIsOpen(t *testing.T) {
	s := &store{names: []string{"alpha"}}
	var mu sync.Mutex
	var fail error
	held := 0
	l := names(s)
	l.Edit(func(n string) *Editor {
		return &Editor{Title: "Edit " + n, Form: form.New(form.NewText("name_field", "Name", &n)), Save: func(context.Context) error { return nil }}
	}).Hold(func(context.Context, string) (string, func(), error) {
		mu.Lock()
		defer mu.Unlock()
		if fail != nil {
			return "", nil, fail
		}
		held++
		return "fresh", func() { mu.Lock(); defer mu.Unlock(); held-- }, nil
	})
	count := func() int { mu.Lock(); defer mu.Unlock(); return held }
	w := loaded(t, l)
	l.Table().Select("alpha")
	w.TestRender(nil)

	for _, closing := range []string{CancelID, SaveID} {
		kittest.Click(t, w, "names_edit")
		kittest.Pump(t, w, func() bool { return kittest.Shown(w, SaveID) })
		if !strings.Contains(kittest.Texts(w), "Edit fresh") || count() != 1 {
			t.Fatalf("held %d, shown %q", count(), kittest.Texts(w))
		}
		kittest.Click(t, w, closing)
		kittest.Pump(t, w, func() bool { return !w.DialogIsVisible() })
		if count() != 0 {
			t.Fatalf("still held after %s", closing)
		}
	}

	mu.Lock()
	fail = errors.New("anna edits it")
	mu.Unlock()
	kittest.Click(t, w, "names_edit")
	kittest.Pump(t, w, w.DialogIsVisible)
	if text := kittest.Texts(w); !strings.Contains(text, "anna edits it") || kittest.Shown(w, SaveID) {
		t.Fatalf("shown %q", text)
	}
}

// The focus is on the first field as soon as the editor shows, and nothing
// moves it later: what is typed right away lands where it was typed.
func TestTheFocusStaysWhereTheUserPutsIt(t *testing.T) {
	first, second := "", ""
	loading := make(chan struct{})
	l := names(&store{names: []string{"alpha"}})
	l.Edit(func(string) *Editor {
		return &Editor{Title: "Edit", Form: form.New(form.NewText("first_field", "First", &first), form.NewText("second_field", "Second", &second))}
	}).Hold(func(_ context.Context, n string) (string, func(), error) { <-loading; return n, func() {}, nil })
	w := loaded(t, l)
	l.Table().Select("alpha")
	w.TestRender(nil)
	kittest.Click(t, w, "names_edit")
	close(loading)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, "second_field") })
	if !strings.HasSuffix(w.FocusID(), "first_field") {
		t.Fatalf("focus on %q", w.FocusID())
	}
	kittest.Type(t, w, "second_field", "xyz")
	if first != "" || second != "xyz" {
		t.Fatalf("first %q, second %q", first, second)
	}
}

func TestDetailsShowOnlyForOneRecord(t *testing.T) {
	l := names(&store{names: []string{"alpha", "beta", "gamma"}})
	l.Detail(func(s *stage.Stage, n string, width float32) gg.View {
		return l.DetailHead(s, width, width-32, func(float32) gg.View {
			return gg.Row(gg.ContainerCfg{ID: "about_" + n, Width: 50, Height: 20, Sizing: gg.FixedFixed})
		})
	})
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View { return kit.Within(w, 700, func() gg.View { return l.View(w) }) })
	kittest.Pump(t, w, func() bool { return l.loaded })
	want := func(when, name string) {
		t.Helper()
		w.TestRender(nil)
		for _, n := range []string{"alpha", "beta", "gamma"} {
			if kittest.Shown(w, "about_"+n) != (n == name) {
				t.Fatalf("%s: the details of %s are wrong, want those of %q", when, n, name)
			}
		}
		if kittest.Shown(w, CloseID("names")) != (name != "") {
			t.Fatalf("%s: wrong close button", when)
		}
	}
	want("nothing selected", "")
	kittest.Click(t, w, table.RowID(1))
	want("clicked", "beta")
	kittest.Click(t, w, CloseID("names"))
	want("closed", "")
	kittest.Click(t, w, table.RowID(0)+"_check")
	want("one selected", "alpha")
	kittest.Click(t, w, table.RowID(1)+"_check")
	want("two selected", "")
	kittest.Click(t, w, table.RowID(1)+"_check")
	want("one again", "alpha")
	kittest.Click(t, w, CloseID("names"))
	want("closed", "")
	if n := len(l.table.Selected()); n != 0 {
		t.Fatalf("%d still selected", n)
	}
}

func TestNoMatchesNamesWhatNarrows(t *testing.T) {
	i18n.SetLang("en")
	for _, c := range []struct {
		query    string
		filtered bool
		want     []string
	}{
		{"zzz", false, []string{"No matches for “zzz”", "Clear search"}},
		{"zzz", true, []string{"No matches for “zzz”", "Reset search and filters"}},
		{" ", true, []string{"No matches", "Reset filters"}},
	} {
		w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
			return gg.Column(NoMatches(stage.New(w), "x", 600, c.query, c.filtered, func(*gg.Window) {}))
		})
		w.TestRender(nil)
		s := kittest.Texts(w)
		for _, want := range c.want {
			if !strings.Contains(s, want) {
				t.Errorf("%q, filtered %v: no %q in\n%s", c.query, c.filtered, want, s)
			}
		}
	}
}
