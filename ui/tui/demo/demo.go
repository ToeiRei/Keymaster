// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package demo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
)

// Test menu demos for the form and crud packages, and helpers shared by all demos.

// popBinding goes back to the page below; as the base page it leaves esc to
// the parent.
func popBinding(c *kit.Ctx) kit.Binding {
	back := keys.Back()
	r, ok := kit.Nearest[*layout.Router](c)
	back.SetEnabled(ok && r.Depth() > 1)
	return kit.Binding{Key: back, Do: func(*kit.Ctx) tea.Cmd { r.Pop(); return nil }}
}

// renderWithStatus renders comp with a muted status line below.
func renderWithStatus(c *kit.Ctx, comp kit.Component, w, h int, status string) string {
	return c.RenderAt(comp, 0, 0, w, max(0, h-2)) + "\n\n" + c.Theme().Muted.Render(status)
}

func notify(c *kit.Ctx, severity message.Severity, text string) tea.Cmd {
	message.Open(c, severity, i18n.RawText(text), nil)
	return nil
}

func closePopup(c *kit.Ctx) tea.Cmd { c.Close(); return nil }

func identity(s string) string { return s }

// popupForm makes f a compact popup that closes on cancel.
func popupForm[T any](f *form.Form[T], title string) *form.Form[T] {
	return f.WindowTitle(i18n.RawText(title)).Compact().DiscardGuard(crud.DiscardGuard).OnCancel(closePopup)
}

func cancelSaveButtons() []form.Element {
	return []form.Element{
		form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
		form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
	}
}

var demoColors = []string{"red", "green", "blue"}

func demoColorPicker() *form.Picker[string] {
	pick := func(c *kit.Ctx, current string, set func(string) tea.Cmd) tea.Cmd {
		choose.New(i18n.RawText("Color"), demoColors, identity).Current(slices.Index(demoColors, current)).Open(c, set)
		return nil
	}
	return form.NewPicker("color", i18n.RawText("Color"), pick, func(s string) string { return cmp.Or(s, i18n.T("crud.none")) })
}

type demoData struct {
	Name    string   `form:"name"`
	Secret  string   `form:"secret"`
	Notes   string   `form:"notes"`
	Color   string   `form:"color"`
	Enabled bool     `form:"enabled"`
	Labels  []string `form:"labels"`
	Friends []int    `form:"friends"`
}

var demoFriends = []string{"Ada", "Brian", "Grace", "Ken", "Linus", "Margaret"}

type demoNameFilter struct {
	Text string `form:"text"`
}

func demoRows() []form.Part {
	return []form.Part{
		form.NewText("name", i18n.RawText("Name")).Placeholder(i18n.RawText("required")),
		form.NewText("secret", i18n.RawText("Secret")).Placeholder(i18n.RawText("masked")).Password(),
		form.NewTextArea("notes", i18n.RawText("Notes")).Placeholder(i18n.RawText("several lines")).Lines(2, 5),
		demoColorPicker(),
		form.NewCheckbox("enabled", i18n.RawText("Enabled")),
		form.NewTags("labels", i18n.RawText("Labels")).Placeholder(i18n.RawText("type, enter adds")),
		demoFriendChips(),
	}
}

func demoFriendChips() *form.Chips[int] {
	name := func(i int) string { return demoFriends[i] }
	// Add gets the current values, so the list offers only the others;
	// without Edit, enter on a chip removes it
	add := func(c *kit.Ctx, current []int, add func(int) tea.Cmd) tea.Cmd {
		var left []int
		for i := range demoFriends {
			if !slices.Contains(current, i) {
				left = append(left, i)
			}
		}
		if len(left) == 0 {
			return notify(c, message.Info, "Everyone is a friend already.")
		}
		// grouped by initial; typing filters the list
		initial := func(i int) []widget.GroupKey { return []widget.GroupKey{{Key: demoFriends[i][:1]}} }
		choose.New(i18n.RawText("Friend"), left, name).Groups(initial).Search().Open(c, add)
		return nil
	}
	return form.NewChips("friends", i18n.RawText("Friends"), name, add)
}

func openDemoForm(c *kit.Ctx) {
	f := form.New[demoData](append(demoRows(), form.Row(cancelSaveButtons()...))...)
	c.Open(popupForm(f, "Form").OnSubmit(submitDemoForm))
}

func submitDemoForm(c *kit.Ctx, d demoData, err error) tea.Cmd {
	if err == nil && d.Name == "" {
		err = errors.New("name is required")
	}
	if err != nil {
		return notify(c, message.Error, err.Error())
	}
	c.Close()
	return notify(c, message.Success, fmt.Sprintf("%+v", d))
}

type demoRecord struct {
	ID int
	demoData
}

// demoStore is the slow in-memory backend of the crud demo.
type demoStore struct {
	mu   sync.Mutex
	recs []demoRecord
	next int
}

func (s *demoStore) wait(ctx context.Context) error {
	select {
	case <-time.After(400 * time.Millisecond):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *demoStore) list(ctx context.Context) ([]demoRecord, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.recs), nil
}

func (s *demoStore) create(ctx context.Context, d demoData) (demoRecord, error) {
	return s.save(ctx, 0, d)
}

// save creates a record for id 0 and updates it otherwise.
func (s *demoStore) save(ctx context.Context, id int, d demoData) (demoRecord, error) {
	if err := s.wait(ctx); err != nil {
		return demoRecord{}, err
	}
	if strings.TrimSpace(d.Name) == "" {
		return demoRecord{}, errors.New("name is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == 0 {
		s.next++
		s.recs = append(s.recs, demoRecord{s.next, d})
		return s.recs[len(s.recs)-1], nil
	}
	i := slices.IndexFunc(s.recs, func(r demoRecord) bool { return r.ID == id })
	s.recs[i] = demoRecord{id, d}
	return s.recs[i], nil
}

func (s *demoStore) delete(ctx context.Context, id int) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs = slices.DeleteFunc(s.recs, func(r demoRecord) bool { return r.ID == id })
	return nil
}

func (s *demoStore) deleteMany(ctx context.Context, ids []int) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs = slices.DeleteFunc(s.recs, func(r demoRecord) bool { return slices.Contains(ids, r.ID) })
	return nil
}

func (s *demoStore) toggle(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.recs, func(r demoRecord) bool { return r.ID == id }); i >= 0 {
		s.recs[i].Enabled = !s.recs[i].Enabled
	}
}

func newDemoStore() *demoStore {
	return &demoStore{recs: []demoRecord{
		{1, demoData{Name: "delta", Color: "red", Enabled: true}},
		{2, demoData{Name: "Alpha", Color: "green", Labels: []string{"ops"}}},
		{3, demoData{Name: "charlie", Color: "blue", Enabled: true}},
		{4, demoData{Name: "bravo", Color: "red", Labels: []string{"dev", "ops"}}},
	}, next: 4}
}

func demoColumns() []widget.Column[demoRecord] {
	return []widget.Column[demoRecord]{
		{Title: i18n.RawText("ID"), Size: layout.Fit(), Value: func(r demoRecord) string { return fmt.Sprint(r.ID) }, Compare: widget.CompareBy(func(r demoRecord) int { return r.ID })},
		{Title: i18n.RawText("Name"), Value: func(r demoRecord) string { return r.Name }, Compare: widget.CompareText(func(r demoRecord) string { return r.Name })},
		{Title: i18n.RawText("Color"), Size: layout.Fit(), Value: func(r demoRecord) string { return r.Color }, Compare: widget.CompareText(func(r demoRecord) string { return r.Color })},
		{Title: i18n.RawText("Enabled"), Size: layout.Fit().Shrink(), Value: func(r demoRecord) string { return fmt.Sprint(r.Enabled) }, Compare: widget.CompareBool(func(r demoRecord) bool { return r.Enabled })},
		{Title: i18n.RawText("Labels"), Size: layout.Fit().Shrink(), Value: func(r demoRecord) string { return strings.Join(r.Labels, ", ") }},
	}
}

func byColor(r demoRecord) []widget.GroupKey {
	return []widget.GroupKey{{Key: r.Color, Title: i18n.RawText(cmp.Or(r.Color, "no color"))}}
}

func byEnabled(r demoRecord) []widget.GroupKey {
	if r.Enabled {
		return []widget.GroupKey{{Key: "on", Title: i18n.RawText("enabled")}}
	}
	return []widget.GroupKey{{Key: "off", Title: i18n.RawText("disabled")}}
}

// byLabel puts a record in the group of each label; records without a label
// need a group of their own.
func byLabel(r demoRecord) []widget.GroupKey {
	groups := make([]widget.GroupKey, 0, len(r.Labels))
	for _, label := range r.Labels {
		if label := strings.TrimSpace(label); label != "" {
			groups = append(groups, widget.GroupKey{Key: label, Title: i18n.RawText(label)})
		}
	}
	if len(groups) == 0 {
		return []widget.GroupKey{{Key: "__no_label", Title: i18n.RawText("no label")}}
	}
	return groups
}

func newDemoCrud() *crud.List[demoRecord, int] {
	s := newDemoStore()
	toggle := key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "toggle"))
	return crud.New(i18n.RawText("Demo record"), i18n.RawText("Demo records"), func(r demoRecord) int { return r.ID }, s.list).
		Columns(demoColumns()...).
		Create(crud.CreateForm(demoRows, s.create).
			Duplicate(func(r demoRecord) demoData { d := r.demoData; d.Name += " (copy)"; return d })).
		Update(crud.UpdateForm(demoRows, func(r demoRecord) demoData { return r.demoData }, s.save)).
		Delete(s.delete).
		DeleteMany(s.deleteMany).
		Multi().
		Search().
		Filters(
			crud.OptionFilter(i18n.RawText("Enabled"),
				crud.FilterOption[demoRecord]{Label: i18n.RawText("yes"), Match: func(r demoRecord) bool { return r.Enabled }},
				crud.FilterOption[demoRecord]{Label: i18n.RawText("no"), Match: func(r demoRecord) bool { return !r.Enabled }},
			),
			crud.FormFilter(i18n.RawText("Name contains"), func() []form.Part {
				return []form.Part{form.NewText("text", i18n.RawText("Text"))}
			}, nameContains).Repeatable(),
			crud.FlagFilter(i18n.RawText("Has labels"), func(r demoRecord) bool { return len(r.Labels) > 0 }),
		).
		Groupings(
			crud.GroupBy(i18n.RawText("Color"), byColor),
			crud.GroupBy(i18n.RawText("Enabled"), byEnabled),
			crud.GroupBy(i18n.RawText("Label"), byLabel),
			crud.GroupBy(i18n.RawText("Enabled, then color"), byEnabled, byColor),
		).
		HideableColumns(0, 4).
		Actions(crud.Many(i18n.RawText("Toggle"), toggle, func(c *kit.Ctx, rs []demoRecord) tea.Cmd {
			for _, r := range rs {
				s.toggle(r.ID)
			}
			return crud.Reload(c)
		}))
}

// newDemoReadOnly lists the demo records without changing them; enter shows
// a record.
func newDemoReadOnly() *crud.List[demoRecord, int] {
	s := newDemoStore()
	return crud.New(i18n.RawText("Demo record"), i18n.RawText("Read-only records"), func(r demoRecord) int { return r.ID }, s.list).
		Columns(demoColumns()...).
		Open(func(c *kit.Ctx, r demoRecord) tea.Cmd { return notify(c, message.Info, fmt.Sprintf("%+v", r)) }).
		Search().
		Groupings(crud.GroupBy(i18n.RawText("Color"), byColor))
}

func nameContains(d demoNameFilter) (string, func(demoRecord) bool, error) {
	text := strings.ToLower(strings.TrimSpace(d.Text))
	if text == "" {
		return "", nil, errors.New("enter a text")
	}
	match := func(r demoRecord) bool { return strings.Contains(strings.ToLower(r.Name), text) }
	return "name ~ " + text, match, nil
}

// demoMulti shows a multiselect List with its selection below; ctrl+o
// cycles the scroll modes.
type demoMulti struct {
	list   *widget.List[string]
	scroll int
}

var demoScrolls = []struct {
	name   string
	scroll widget.Scroll
}{
	{"edge", widget.ScrollEdge()},
	{"margin 3", widget.ScrollMargin(3)},
	{"center", widget.ScrollCenter()},
	{"paged", widget.ScrollPaged()},
}

// [demoMulti] implements [kit.Component]
var _ kit.Component = (*demoMulti)(nil)

// [demoMulti] implements [kit.Container]
var _ kit.Container = (*demoMulti)(nil)

// [demoMulti] implements [kit.Keyed]
var _ kit.Keyed = (*demoMulti)(nil)

// [demoMulti] implements [kit.Titled]
var _ kit.Titled = (*demoMulti)(nil)

func newDemoMulti() *demoMulti {
	items := make([]string, 40)
	for i := range items {
		items[i] = fmt.Sprintf("Item %02d", i+1)
	}
	return &demoMulti{list: widget.NewList(items, identity, func(c *kit.Ctx, sel []string) tea.Cmd {
		return notify(c, message.Info, "Selected: "+strings.Join(sel, ", "))
	}).Multi(true)}
}

func (d *demoMulti) Title() string               { return "Multiselect" }
func (d *demoMulti) Children() []kit.Component   { return []kit.Component{d.list} }
func (d *demoMulti) FocusedChild() kit.Component { return d.list }

func (d *demoMulti) Bindings(c *kit.Ctx) []kit.Binding {
	cycle := key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", "scroll mode"))
	return []kit.Binding{popBinding(c), {Key: cycle, Do: func(*kit.Ctx) tea.Cmd {
		d.scroll = (d.scroll + 1) % len(demoScrolls)
		d.list.Scroll(demoScrolls[d.scroll].scroll)
		return nil
	}}}
}

func (d *demoMulti) Render(c *kit.Ctx, w, h int) string {
	status := fmt.Sprintf("%d selected · scroll: %s", d.list.CheckedCount(), demoScrolls[d.scroll].name)
	return renderWithStatus(c, d.list, w, h, status)
}
