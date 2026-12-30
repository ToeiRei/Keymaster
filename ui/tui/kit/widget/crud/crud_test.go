// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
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
	failIDs []int
	deleted []int
	batches int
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
	if slices.Contains(s.failIDs, id) {
		return fmt.Errorf("cannot delete %d", id)
	}
	s.recs = slices.DeleteFunc(s.recs, func(r rec) bool { return r.ID == id })
	s.deleted = append(s.deleted, id)
	return nil
}

func (s *store) deleteMany(ctx context.Context, ids []int) error {
	s.mu.Lock()
	s.batches++
	s.mu.Unlock()
	for _, id := range ids {
		if err := s.delete(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func rows() []form.Part {
	return []form.Part{
		form.NewText("name", i18n.RawText("Name")),
		form.NewCheckbox("active", i18n.RawText("Active")),
	}
}

type list = crud.List[rec, int]

func nameColumn() widget.Column[rec] {
	return widget.Column[rec]{Title: i18n.RawText("Name"), Value: func(r rec) string { return r.Name }}
}

func readOnly(s *store) *list {
	return crud.New(i18n.RawText("Thing"), i18n.RawText("Things"), func(r rec) int { return r.ID }, s.list).
		Columns(nameColumn())
}

func full(s *store) *list {
	return readOnly(s).
		Create(crud.CreateForm(rows, s.create).
			Duplicate(func(r rec) data { return data{r.Name + " copy", r.Active} })).
		Update(crud.UpdateForm(rows, func(r rec) data { return data{r.Name, r.Active} }, s.update)).
		Delete(s.delete)
}

func mount(t *testing.T, l *list) (*kittest.Harness, *layout.Router) {
	t.Helper()
	i18n.SetLang("en")
	router := layout.NewRouter(&home{})
	router.Push(l)
	h := kittest.New(t, router)
	h.Settle()
	return h, router
}

func setup(t *testing.T, s *store, mods ...func(*list)) (*kittest.Harness, *list, *layout.Router) {
	t.Helper()
	l := full(s)
	for _, m := range mods {
		m(l)
	}
	h, router := mount(t, l)
	return h, l, router
}

type home struct{}

func (*home) Render(*kit.Ctx, int, int) string { return "home" }

func names(rs []rec) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Name)
	}
	return strings.Join(out, ",")
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func three() *store {
	return &store{recs: []rec{{1, "alpha", true}, {2, "beta", false}, {3, "gamma", true}}, next: 3}
}

func selectedName(l *list) string {
	r, _ := l.Selected()
	return r.Name
}

func helpKeys(h *kittest.Harness) string {
	var ks []string
	for _, g := range h.App.Help() {
		for _, b := range g.Bindings {
			ks = append(ks, b.Key.Help().Key)
		}
	}
	return strings.Join(ks, " ")
}

func binding(k string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, k)) }

func TestLoadAndCreate(t *testing.T) {
	s := &store{recs: []rec{{1, "a", false}}, next: 1}
	h, l, router := setup(t, s)
	if names(l.Records()) != "a" || h.App.Title() != "Things" {
		t.Fatalf("load: %q title=%q", names(l.Records()), h.App.Title())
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
	if names(l.Records()) != "a,b" || !l.Records()[1].Active {
		t.Fatalf("records: %+v", l.Records())
	}
	if selectedName(l) != "b" {
		t.Fatalf("new record not selected: %q", selectedName(l))
	}
	h.Press("esc")
	if router.Depth() != 1 {
		t.Fatalf("esc should leave the list: depth=%d", router.Depth())
	}
}

func TestSaveErrorKeepsPage(t *testing.T) {
	h, _, router := setup(t, &store{})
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
	if router.Depth() != 2 || names(l.Records()) != "a,bx" {
		t.Fatalf("update: depth=%d %q", router.Depth(), names(l.Records()))
	}

	h.Press("e")
	h.Type("y")
	h.Press("esc")
	h.Press("right")
	h.Press("enter") // discard
	if router.Depth() != 2 || h.App.Layers() != 0 || names(l.Records()) != "a,bx" {
		t.Fatalf("discard: depth=%d layers=%d %q", router.Depth(), h.App.Layers(), names(l.Records()))
	}
}

func TestDeleteNeedsConfirmation(t *testing.T) {
	s := &store{recs: []rec{{1, "a", false}, {2, "b", false}}, next: 2}
	h, l, _ := setup(t, s)
	h.Press("delete")
	if !strings.Contains(screen(h), "delete this Thing") {
		t.Fatalf("question:\n%s", screen(h))
	}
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
	if names(l.Records()) != "b" || len(s.deleted) != 1 || h.App.Layers() != 0 {
		t.Fatalf("delete: %q deleted=%v layers=%d", names(l.Records()), s.deleted, h.App.Layers())
	}
}

func TestDuplicate(t *testing.T) {
	s := &store{recs: []rec{{1, "a", true}}, next: 1}
	h, l, _ := setup(t, s)
	h.Press("d")
	h.Press("ctrl+s")
	if names(l.Records()) != "a,a copy" || !l.Records()[1].Active {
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
	h.Settle()
	if h.App.Layers() != 0 || names(l.Records()) != "a" {
		t.Fatalf("reload: layers=%d %q", h.App.Layers(), names(l.Records()))
	}

	s.mu.Lock()
	s.failAll = errors.New("offline")
	s.mu.Unlock()
	h.Press("r")
	h.Settle()
	h.Press("esc")
	if router.Depth() != 1 {
		t.Fatalf("close should leave the list: depth=%d", router.Depth())
	}
}

func TestReadOnlyOffersNoChanges(t *testing.T) {
	s := three()
	var opened string
	l := readOnly(s).Open(func(c *kit.Ctx, r rec) tea.Cmd { opened = r.Name; return nil })
	h, router := mount(t, l)
	for _, k := range []string{"a", "e", "d", "delete"} {
		h.Press(k)
	}
	if router.Depth() != 2 || h.App.Layers() != 0 || len(s.deleted) != 0 {
		t.Fatalf("read-only list changed something: depth=%d layers=%d", router.Depth(), h.App.Layers())
	}
	if sc := screen(h); !strings.Contains(sc, "[ Open ]") || strings.Count(sc, "[ ") != 1 {
		t.Fatalf("read-only list should offer only open:\n%s", sc)
	}
	h.Press("down")
	h.Press("enter")
	if opened != "beta" {
		t.Fatalf("enter opened %q", opened)
	}
}

func TestOpenAndEditShareTheList(t *testing.T) {
	var opened string
	h, router := mount(t, full(three()).Open(func(c *kit.Ctx, r rec) tea.Cmd { opened = r.Name; return nil }))
	h.Press("enter")
	if opened != "alpha" || router.Depth() != 2 {
		t.Fatalf("enter should open, not edit: opened=%q depth=%d", opened, router.Depth())
	}
	h.Press("e")
	if router.Depth() != 3 {
		t.Fatalf("e should still edit")
	}
}

func TestActionsGetTheirRecordsAndReload(t *testing.T) {
	s := &store{recs: []rec{{1, "a", false}}, next: 1}
	var got []rec
	l := readOnly(s).Actions(crud.Many(nil, binding("x"), func(c *kit.Ctx, rs []rec) tea.Cmd {
		got = rs
		s.mu.Lock()
		s.recs = append(s.recs, rec{2, "b", false})
		s.mu.Unlock()
		return crud.Reload(c)
	}))
	h, _ := mount(t, l)
	h.Press("x")
	h.Settle()
	if names(got) != "a" || names(l.Records()) != "a,b" {
		t.Fatalf("action: got=%v %q", got, names(l.Records()))
	}
}

func TestMultiBulkDeleteOneByOne(t *testing.T) {
	s := three()
	s.failIDs = []int{3}
	h, l, _ := setup(t, s, func(l *list) { l.Multi() })
	h.Press("space")
	h.Press("down")
	h.Press("down")
	h.Press("space")
	if names(l.Checked()) != "alpha,gamma" || !strings.Contains(screen(h), "2 selected") {
		t.Fatalf("checked=%q\n%s", names(l.Checked()), screen(h))
	}
	h.Press("delete")
	if !strings.Contains(screen(h), "delete 2 Things") {
		t.Fatalf("question:\n%s", screen(h))
	}
	h.Press("right")
	h.Press("enter")
	h.Settle()
	if names(l.Records()) != "beta,gamma" || !strings.Contains(screen(h), "1 of 2 Things could not be deleted") {
		t.Fatalf("records=%q deleted=%v\n%s", names(l.Records()), s.deleted, screen(h))
	}
	if names(l.Checked()) != "gamma" {
		t.Fatalf("the failed record should stay checked: %q", names(l.Checked()))
	}
}

func TestMultiBulkDeleteInOneCall(t *testing.T) {
	s := three()
	h, l, _ := setup(t, s, func(l *list) { l.Multi().DeleteMany(s.deleteMany) })
	h.Press("ctrl+a")
	h.Press("delete")
	h.Press("right")
	h.Press("enter")
	h.Settle()
	if len(l.Records()) != 0 || s.batches != 1 {
		t.Fatalf("records=%q batches=%d", names(l.Records()), s.batches)
	}
}

func TestOneActionsNeedOneRecord(t *testing.T) {
	h, l, router := setup(t, three(), func(l *list) { l.Multi() })
	h.Press("space")
	h.Press("down")
	h.Press("space")
	if strings.Contains(helpKeys(h), "e/enter") {
		t.Fatalf("edit offered with two checked: %q", helpKeys(h))
	}
	h.Press("e")
	if router.Depth() != 2 {
		t.Fatalf("edit opened with two checked")
	}
	h.Press("space") // beta off: alpha is the only one checked
	h.Press("e")
	if router.Depth() != 3 || !strings.Contains(screen(h), "> alpha") {
		t.Fatalf("edit should take the checked record:\n%s", screen(h))
	}
	_ = l
}

func TestManyActsOnAGroupRow(t *testing.T) {
	var got []rec
	byState := func(r rec) []widget.GroupKey {
		return []widget.GroupKey{{Key: fmt.Sprint(r.Active), Title: i18n.RawText(fmt.Sprint(r.Active))}}
	}
	l := readOnly(three()).
		Groupings(crud.GroupBy(i18n.RawText("State"), byState)).
		Actions(crud.Many(i18n.RawText("Mark"), binding("x"), func(c *kit.Ctx, rs []rec) tea.Cmd { got = rs; return nil }))
	h, _ := mount(t, l)
	h.Press("o")
	h.Press("right") // grouping: State
	h.Press("ctrl+s")
	h.Press("x")
	if names(got) != "alpha,gamma" {
		t.Fatalf("group row: %q\n%s", names(got), screen(h))
	}
}

// The toolbar takes clicks only on the lines it draws, not on the table
// header below it.
func TestHeaderClickUnderToolbarSorts(t *testing.T) {
	s := &store{recs: []rec{{1, "b", false}, {2, "a", false}, {3, "c", false}}, next: 3}
	col := nameColumn()
	col.Compare = widget.CompareText(func(r rec) string { return r.Name })
	h, l, _ := setup(t, s, func(l *list) { l.Columns(col).Search() })
	y := slices.IndexFunc(strings.Split(screen(h), "\n"), func(l string) bool { return strings.HasPrefix(l, " Name") })
	if y < 0 {
		t.Fatalf("no header:\n%s", screen(h))
	}
	h.Click(3, y)
	if !strings.Contains(screen(h), "Name ▲") {
		t.Fatalf("header click did not sort:\n%s", screen(h))
	}
	h.Click(3, y+1)
	if selectedName(l) != "a" {
		t.Fatalf("click on the first row selected %q", selectedName(l))
	}
}

func TestCreateConfirm(t *testing.T) {
	s := &store{}
	h, l, router := setup(t, s, func(l *list) {
		l.Create(crud.CreateForm(rows, s.create).Confirm(func(d data) fmt.Stringer {
			if d.Name == "risky" {
				return i18n.RawText("Risky name")
			}
			return nil
		}))
	})
	h.Press("a")
	h.Type("risky")
	h.Press("ctrl+s")
	if h.App.Layers() != 1 || !strings.Contains(screen(h), "Risky name") || len(l.Records()) != 0 {
		t.Fatalf("question not asked: layers=%d records=%v\n%s", h.App.Layers(), l.Records(), screen(h))
	}
	h.Press("esc")
	if router.Depth() != 3 || h.App.Layers() != 0 || len(l.Records()) != 0 {
		t.Fatalf("cancel should go back to the form: depth=%d layers=%d", router.Depth(), h.App.Layers())
	}
	h.Press("ctrl+s")
	h.Press("right")
	h.Press("enter")
	h.Settle()
	if router.Depth() != 2 || names(l.Records()) != "risky" {
		t.Fatalf("save anyway: depth=%d records=%v", router.Depth(), l.Records())
	}
}

func TestHoldReservesTheRecordWhileItsPageIsOpen(t *testing.T) {
	s := &store{recs: []rec{{1, "alpha", false}}}
	var mu sync.Mutex
	var fail error
	held := 0
	hold := func(_ context.Context, r rec) (rec, func(), error) {
		mu.Lock()
		defer mu.Unlock()
		if fail != nil {
			return rec{}, nil, fail
		}
		held++
		r.Name = "fresh"
		return r, func() { mu.Lock(); defer mu.Unlock(); held-- }, nil
	}
	h, l, router := setup(t, s, func(l *list) {
		l.Update(crud.UpdateForm(rows, func(r rec) data { return data{r.Name, r.Active} }, s.update).Hold(hold))
	})
	for _, closing := range []string{"esc", "ctrl+s"} {
		h.Press("e")
		h.Settle()
		if held != 1 || !strings.Contains(screen(h), "fresh") {
			t.Fatalf("held %d:\n%s", held, screen(h))
		}
		h.Press(closing)
		h.Settle()
		if held != 0 || router.Top() != kit.Component(l) {
			t.Fatalf("%s: held %d:\n%s", closing, held, screen(h))
		}
	}

	fail = errors.New("anna edits it")
	h.Press("e")
	h.Settle()
	if !strings.Contains(screen(h), "anna edits it") || router.Top() != kit.Component(l) {
		t.Fatalf("no refusal:\n%s", screen(h))
	}
}
