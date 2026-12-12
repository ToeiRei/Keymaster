// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package next

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/ui/tui/next/crud"
	"github.com/toeirei/keymaster/ui/tui/next/popups/choose"
	"github.com/toeirei/keymaster/ui/tui/next/popups/message"
)

// Test menu demos for the form and crud packages.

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

func demoRows() []form.Row {
	colors := []string{"red", "green", "blue"}
	return []form.Row{
		form.Item("name", form.NewText(i18n.RawText("Name"), i18n.RawText("required"))),
		form.Item("secret", form.NewText(i18n.RawText("Secret"), i18n.RawText("masked")).Password()),
		form.Item("notes", form.NewTextArea(i18n.RawText("Notes"), i18n.RawText("several lines"), 2, 5)),
		form.Item("color", form.NewPicker(i18n.RawText("Color"), func(c *kit.Ctx, current string, set func(string) tea.Cmd) tea.Cmd {
			choose.Open(c, i18n.RawText("Color"), colors, func(s string) string { return s }, slices.Index(colors, current),
				set)
			return nil
		}, func(s string) string {
			if s == "" {
				return i18n.T("crud.none")
			}
			return s
		})),
		form.Item("enabled", form.NewCheckbox(i18n.RawText("Enabled"))),
		form.Item("labels", form.NewTags(i18n.RawText("Labels"), i18n.RawText("type, enter adds"))),
		form.Item("friends", demoFriendChips()),
	}
}

func demoFriendChips() *form.Chips[int] {
	name := func(i int) string { return demoFriends[i] }
	// Add gets the current values, so the list offers only the others;
	// without Edit, enter on a chip removes it
	return form.NewChips(i18n.RawText("Friends"), name, func(c *kit.Ctx, current []int, add func(int) tea.Cmd) tea.Cmd {
		var left []int
		for i := range demoFriends {
			if !slices.Contains(current, i) {
				left = append(left, i)
			}
		}
		if len(left) == 0 {
			message.Open(c, message.Info, i18n.RawText("Everyone is a friend already."), nil)
			return nil
		}
		choose.Open(c, i18n.RawText("Friend"), left, name, 0, add)
		return nil
	})
}

func openDemoForm(c *kit.Ctx) {
	f := form.New[demoData](append(demoRows(), form.Line(
		form.F("_cancel", form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel())),
		form.F("_submit", form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save())),
	))...)
	f.WindowTitle = i18n.RawText("Form")
	f.Compact = true
	f.DiscardGuard = crud.DiscardGuard
	f.OnCancel = func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }
	f.OnSubmit = func(c *kit.Ctx, d demoData, err error) tea.Cmd {
		if err == nil && d.Name == "" {
			err = errors.New("name is required")
		}
		if err != nil {
			message.Open(c, message.Error, i18n.RawText(err.Error()), nil)
			return nil
		}
		c.Close()
		message.Open(c, message.Success, i18n.RawText(fmt.Sprintf("%+v", d)), nil)
		return nil
	}
	c.Open(f)
}

type demoRecord struct {
	ID int
	demoData
}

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

func newDemoCrud() *crud.List[demoRecord, demoData, demoData, int] {
	s := &demoStore{recs: []demoRecord{{1, demoData{Name: "alpha", Color: "red", Enabled: true}}}, next: 1}
	save := func(ctx context.Context, id int, d demoData) (demoRecord, error) {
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
			id = s.next
			s.recs = append(s.recs, demoRecord{id, d})
		}
		i := slices.IndexFunc(s.recs, func(r demoRecord) bool { return r.ID == id })
		s.recs[i] = demoRecord{id, d}
		return s.recs[i], nil
	}
	return crud.New(&crud.Config[demoRecord, demoData, demoData, int]{
		Singular: i18n.RawText("Demo record"),
		Plural:   i18n.RawText("Demo records"),
		ID:       func(r demoRecord) int { return r.ID },
		List: func(ctx context.Context) ([]demoRecord, error) {
			if err := s.wait(ctx); err != nil {
				return nil, err
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			return slices.Clone(s.recs), nil
		},
		Create: func(ctx context.Context, d demoData) (demoRecord, error) { return save(ctx, 0, d) },
		Update: save,
		Delete: func(ctx context.Context, id int) error {
			if err := s.wait(ctx); err != nil {
				return err
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			s.recs = slices.DeleteFunc(s.recs, func(r demoRecord) bool { return r.ID == id })
			return nil
		},
		Columns: []widget.Column[demoRecord]{
			{Title: i18n.RawText("ID"), Width: 4, Value: func(r demoRecord) string { return fmt.Sprint(r.ID) }},
			{Title: i18n.RawText("Name"), Value: func(r demoRecord) string { return r.Name }},
			{Title: i18n.RawText("Color"), Width: 8, Value: func(r demoRecord) string { return r.Color }},
			{Title: i18n.RawText("Enabled"), Width: 8, Value: func(r demoRecord) string { return fmt.Sprint(r.Enabled) }},
			{Title: i18n.RawText("Labels"), Width: 14, Value: func(r demoRecord) string { return strings.Join(r.Labels, ", ") }},
		},
		CreateRows: demoRows,
		UpdateRows: demoRows,
		ToUpdate:   func(r demoRecord) demoData { return r.demoData },
		Duplicate:  func(r demoRecord) demoData { d := r.demoData; d.Name += " (copy)"; return d },
		Search:     true,
		Filters: []crud.Filter[demoRecord]{
			crud.OptionFilter(i18n.RawText("Enabled"),
				crud.FilterOption[demoRecord]{Label: i18n.RawText("yes"), Match: func(r demoRecord) bool { return r.Enabled }},
				crud.FilterOption[demoRecord]{Label: i18n.RawText("no"), Match: func(r demoRecord) bool { return !r.Enabled }},
			),
			crud.FormFilter(i18n.RawText("Name contains"), func() []form.Row {
				return []form.Row{form.Item("text", form.NewText(i18n.RawText("Text"), nil))}
			}, func(d demoNameFilter) (string, func(demoRecord) bool, error) {
				text := strings.ToLower(strings.TrimSpace(d.Text))
				if text == "" {
					return "", nil, errors.New("enter a text")
				}
				return "name ~ " + text, func(r demoRecord) bool { return strings.Contains(strings.ToLower(r.Name), text) }, nil
			}).Repeatable(),
			crud.FlagFilter(i18n.RawText("Has labels"), func(r demoRecord) bool { return len(r.Labels) > 0 }),
		},
		Actions: []crud.Action[demoRecord]{{
			Key:   key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "toggle")),
			Label: i18n.RawText("Toggle"),
			Do: func(c *kit.Ctx, r *demoRecord) tea.Cmd {
				if r == nil {
					return nil
				}
				s.mu.Lock()
				if i := slices.IndexFunc(s.recs, func(x demoRecord) bool { return x.ID == r.ID }); i >= 0 {
					s.recs[i].Enabled = !s.recs[i].Enabled
				}
				s.mu.Unlock()
				return crud.Reload(c)
			},
		}},
	})
}

// demoMulti shows a multiselect List with its selection below.
type demoMulti struct {
	list *widget.List[string]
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
	l := widget.NewList(items, func(s string) string { return s },
		func(c *kit.Ctx, sel []string) tea.Cmd {
			message.Open(c, message.Info, i18n.RawText(fmt.Sprintf("Selected: %s", strings.Join(sel, ", "))), nil)
			return nil
		})
	l.Multi = true
	return &demoMulti{l}
}

func (d *demoMulti) Title() string               { return "Multiselect" }
func (d *demoMulti) Children() []kit.Component   { return []kit.Component{d.list} }
func (d *demoMulti) FocusedChild() kit.Component { return d.list }

func (d *demoMulti) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: keys.Back(), Do: func(c *kit.Ctx) tea.Cmd {
		if r, ok := kit.Nearest[*layout.Router](c); ok {
			r.Pop()
		}
		return nil
	}}}
}

func (d *demoMulti) Render(c *kit.Ctx, w, h int) string {
	status := c.Theme().Muted.Render(fmt.Sprintf("%d selected", d.list.CheckedCount()))
	return c.RenderAt(d.list, 0, 0, w, max(0, h-2)) + "\n\n" + status
}
