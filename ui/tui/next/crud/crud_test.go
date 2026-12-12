// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/next/crud"
)

type rec struct {
	ID     int
	Name   string
	Active bool
}

type data struct {
	Name   string `form:"name"`
	Active bool   `form:"active"`
}

type store struct {
	mu      sync.Mutex
	recs    []rec
	next    int
	failAll error
	deleted []int
}

func (s *store) list(context.Context) ([]rec, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.recs), s.failAll
}

func (s *store) create(_ context.Context, d data) (rec, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.Name == "" {
		return rec{}, errors.New("name required")
	}
	s.next++
	r := rec{s.next, d.Name, d.Active}
	s.recs = append(s.recs, r)
	return r, nil
}

func (s *store) update(_ context.Context, id int, d data) (rec, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.recs, func(r rec) bool { return r.ID == id })
	s.recs[i] = rec{id, d.Name, d.Active}
	return s.recs[i], nil
}

func (s *store) delete(_ context.Context, id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs = slices.DeleteFunc(s.recs, func(r rec) bool { return r.ID == id })
	s.deleted = append(s.deleted, id)
	return nil
}

func rows() []form.Part {
	return []form.Part{
		form.NewText("name", i18n.RawText("Name")),
		form.NewCheckbox("active", i18n.RawText("Active")),
	}
}

type config = crud.Config[rec, data, data, int]

func setup(t *testing.T, s *store, mods ...func(*config)) (*kittest.Harness, *crud.List[rec, data, data, int], *layout.Router) {
	t.Helper()
	i18n.SetLang("en")
	cfg := &config{
		Singular: i18n.RawText("Thing"),
		Plural:   i18n.RawText("Things"),
		ID:       func(r rec) int { return r.ID },
		List:     s.list,
		Create:   s.create,
		Update:   s.update,
		Delete:   s.delete,
		Columns: []widget.Column[rec]{
			{Title: i18n.RawText("Name"), Value: func(r rec) string { return r.Name }},
		},
		CreateRows: rows,
		UpdateRows: rows,
		ToUpdate:   func(r rec) data { return data{r.Name, r.Active} },
		Duplicate:  func(r rec) data { return data{r.Name + " copy", r.Active} },
	}
	for _, m := range mods {
		m(cfg)
	}
	l := crud.New(cfg)
	router := layout.NewRouter(&home{})
	router.Push(l)
	h := kittest.New(t, router)
	return h, l, router
}

type home struct{}

func (*home) Render(*kit.Ctx, int, int) string { return "home" }

func names(l *crud.List[rec, data, data, int]) string {
	var out []string
	for _, r := range l.Records() {
		out = append(out, r.Name)
	}
	return strings.Join(out, ",")
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func TestLoadAndCreate(t *testing.T) {
	s := &store{recs: []rec{{1, "a", false}}, next: 1}
	h, l, router := setup(t, s)
	if names(l) != "a" || h.App.Title() != "Things" {
		t.Fatalf("load: %q title=%q", names(l), h.App.Title())
	}
	h.Press("a")
	if router.Depth() != 3 {
		t.Fatalf("create page not pushed")
	}
	h.Type("b")
	h.Press("tab")
	h.Press("space")
	h.Press("ctrl+s")
	if router.Depth() != 2 || h.App.Layers() != 0 {
		t.Fatalf("after save: depth=%d layers=%d", router.Depth(), h.App.Layers())
	}
	if names(l) != "a,b" || !l.Records()[1].Active {
		t.Fatalf("records: %+v", l.Records())
	}
	if r, _ := l.Selected(); r.Name != "b" {
		t.Fatalf("new record not selected: %+v", r)
	}
	h.Press("esc")
	if router.Depth() != 1 {
		t.Fatalf("esc should leave the list: depth=%d", router.Depth())
	}
}

func TestSaveErrorKeepsPage(t *testing.T) {
	s := &store{}
	h, _, router := setup(t, s)
	h.Press("a")
	h.Press("ctrl+s")
	if router.Depth() != 3 || h.App.Layers() != 1 || !strings.Contains(screen(h), "name required") {
		t.Fatalf("error not shown on the page: depth=%d layers=%d\n%s", router.Depth(), h.App.Layers(), screen(h))
	}
}

func TestEditAndDiscardGuard(t *testing.T) {
	s := &store{recs: []rec{{1, "a", false}, {2, "b", false}}, next: 2}
	h, l, router := setup(t, s)
	h.Press("down")
	h.Press("enter")
	if router.Depth() != 3 || !strings.Contains(screen(h), "> b") {
		t.Fatalf("edit page not prefilled:\n%s", screen(h))
	}
	h.Press("esc")
	if router.Depth() != 2 {
		t.Fatalf("esc on an unchanged form should leave")
	}

	h.Press("e")
	h.Type("x")
	h.Press("esc")
	if router.Depth() != 3 || h.App.Layers() != 1 {
		t.Fatalf("guard not asked: depth=%d layers=%d", router.Depth(), h.App.Layers())
	}
	h.View()
	h.Click(0, 0)
	if router.Depth() != 3 || h.App.Layers() != 0 {
		t.Fatalf("a click beside must keep the changes: depth=%d layers=%d", router.Depth(), h.App.Layers())
	}
	h.Press("ctrl+s")
	if router.Depth() != 2 || names(l) != "a,bx" {
		t.Fatalf("update: depth=%d %q", router.Depth(), names(l))
	}

	h.Press("e")
	h.Type("y")
	h.Press("esc")
	h.Press("right")
	h.Press("enter") // discard
	if router.Depth() != 2 || h.App.Layers() != 0 || names(l) != "a,bx" {
		t.Fatalf("discard: depth=%d layers=%d %q", router.Depth(), h.App.Layers(), names(l))
	}
}

func TestDeleteNeedsConfirmation(t *testing.T) {
	s := &store{recs: []rec{{1, "a", false}, {2, "b", false}}, next: 2}
	h, l, _ := setup(t, s)
	h.Press("delete")
	h.View()
	h.Click(0, 0)
	if h.App.Layers() != 0 || len(s.deleted) != 0 {
		t.Fatalf("click beside must not delete: layers=%d deleted=%v", h.App.Layers(), s.deleted)
	}
	h.Press("delete")
	h.Press("enter") // focus starts on cancel
	if len(s.deleted) != 0 {
		t.Fatalf("enter on cancel deleted")
	}
	h.Press("delete")
	h.Press("right")
	h.Press("enter")
	if names(l) != "b" || len(s.deleted) != 1 || h.App.Layers() != 0 {
		t.Fatalf("delete: %q deleted=%v layers=%d", names(l), s.deleted, h.App.Layers())
	}
}

func TestDuplicate(t *testing.T) {
	s := &store{recs: []rec{{1, "a", true}}, next: 1}
	h, l, _ := setup(t, s)
	h.Press("d")
	h.Press("ctrl+s")
	if names(l) != "a,a copy" || !l.Records()[1].Active {
		t.Fatalf("duplicate: %+v", l.Records())
	}
}

func TestLoadErrorOffersReload(t *testing.T) {
	s := &store{recs: []rec{{1, "a", false}}, failAll: errors.New("offline")}
	h, l, router := setup(t, s)
	if h.App.Layers() != 1 || !strings.Contains(screen(h), "offline") {
		t.Fatalf("load error not shown:\n%s", screen(h))
	}
	s.mu.Lock()
	s.failAll = nil
	s.mu.Unlock()
	h.Press("right")
	h.Press("enter")
	if h.App.Layers() != 0 || names(l) != "a" {
		t.Fatalf("reload: layers=%d %q", h.App.Layers(), names(l))
	}

	s.mu.Lock()
	s.failAll = errors.New("offline")
	s.mu.Unlock()
	h.Press("r")
	h.Press("esc")
	if router.Depth() != 1 {
		t.Fatalf("close should leave the list: depth=%d", router.Depth())
	}
}

func TestActionsGetSelectionAndReload(t *testing.T) {
	s := &store{recs: []rec{{1, "a", false}}, next: 1}
	var got *rec
	l := crud.New(&crud.Config[rec, data, data, int]{
		Singular: i18n.RawText("Thing"), Plural: i18n.RawText("Things"),
		ID: func(r rec) int { return r.ID }, List: s.list,
		Columns: []widget.Column[rec]{{Title: i18n.RawText("Name"), Value: func(r rec) string { return r.Name }}},
		Actions: []crud.Action[rec]{{Key: kittestBinding("x"), Do: func(c *kit.Ctx, r *rec) tea.Cmd {
			got = r
			s.mu.Lock()
			s.recs = append(s.recs, rec{2, "b", false})
			s.mu.Unlock()
			return crud.Reload(c)
		}}},
	})
	h := kittest.New(t, layout.NewRouter(l))
	h.Press("x")
	if got == nil || got.Name != "a" || names(l) != "a,b" {
		t.Fatalf("action: got=%v %q", got, names(l))
	}
	h.Press("a")
	if h.App.Layers() != 0 {
		t.Fatalf("create without Create func should be unbound")
	}
}

func kittestBinding(k string) key.Binding { return key.NewBinding(key.WithKeys(k)) }

// The toolbar takes clicks only on the lines it draws, not on the table
// header below it.
func TestHeaderClickUnderToolbarSorts(t *testing.T) {
	s := &store{recs: []rec{{1, "b", false}, {2, "a", false}, {3, "c", false}}, next: 3}
	h, l, _ := setup(t, s, func(c *config) {
		c.Search = true
		c.Columns[0].Compare = widget.CompareText(func(r rec) string { return r.Name })
	})
	h.Settle()
	y := slices.IndexFunc(strings.Split(screen(h), "\n"), func(l string) bool { return strings.HasPrefix(l, " Name") })
	if y < 0 {
		t.Fatalf("no header:\n%s", screen(h))
	}
	h.Click(3, y)
	if !strings.Contains(screen(h), "Name ▲") {
		t.Fatalf("header click did not sort:\n%s", screen(h))
	}
	h.Click(3, y+1)
	if r, _ := l.Selected(); r.Name != "a" {
		t.Fatalf("click on the first row selected %q", r.Name)
	}
}
