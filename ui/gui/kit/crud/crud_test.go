// Copyright (c) 2027 Keymaster Team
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

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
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

func TestDeleteAsksFirst(t *testing.T) {
	s := &store{names: []string{"alpha", "beta"}}
	l := names(s)
	w := loaded(t, l)
	l.Table().Select("beta")
	w.TestRender(nil)
	kittest.Click(t, w, "names_delete")
	w.TestRender(nil)
	var yes string
	for _, id := range w.EffectiveIDs() {
		if strings.HasSuffix(id, ":1") {
			yes = id
		}
	}
	if err := w.TestClick(yes); err != nil {
		t.Fatal(err)
	}
	kittest.Pump(t, w, func() bool { return len(l.Table().Items()) == 1 })
	if !slices.Equal(s.get(), []string{"alpha"}) {
		t.Fatalf("left %v", s.get())
	}
}

func TestFilterToggles(t *testing.T) {
	s := &store{names: []string{"alpha", "beta"}}
	l := names(s)
	w := loaded(t, l)
	kittest.Click(t, w, "names_filter_a")
	if got := l.Table().Items(); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("filtered %v", got)
	}
	kittest.Click(t, w, "names_filter_a")
	if len(l.Table().Items()) != 2 {
		t.Fatal("filter did not turn off")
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
	if !kittest.Shown(w, GroupID("names")) || strings.Contains(kittest.Texts(w), "Initial: a") {
		t.Fatalf("select or headers before grouping:\n%s", kittest.Texts(w))
	}
	l.SetGroup(0)
	w.TestRender(nil)
	if s := kittest.Texts(w); !strings.Contains(s, "Initial: a (2)") || !strings.Contains(s, "Initial: b (1)") {
		t.Fatalf("grouped:\n%s", s)
	}
	l.SetGroup(-1)
	w.TestRender(nil)
	if strings.Contains(kittest.Texts(w), "Initial: a") {
		t.Fatal("still grouped")
	}
}

func TestChipLinesAndTheirToggle(t *testing.T) {
	s := &store{names: []string{"alpha", "beta"}}
	l := names(s).Chips("Chips", func(n string) []table.Chip { return []table.Chip{{Text: "tag-" + n, Color: "blue"}} })
	w := loaded(t, l)
	if s := kittest.Texts(w); !strings.Contains(s, "tag-alpha") || !strings.Contains(s, "tag-beta") {
		t.Fatalf("no chip lines:\n%s", s)
	}
	kittest.Click(t, w, ChipsID("names"))
	w.TestRender(nil)
	if strings.Contains(kittest.Texts(w), "tag-alpha") {
		t.Fatal("toggle did not hide the chip lines")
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
