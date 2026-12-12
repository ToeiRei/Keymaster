// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package links is a page editing one side of the account <-> public key
// links in one step: a checkbox per record on the other side.
package links

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

// Option is one checkbox: a record on the other side of the link.
type Option struct {
	ID     int
	Label  string
	Linked bool
}

type selection = map[string]any

type loaded struct {
	options []Option
	err     error
}

// Page loads the options and saves only the difference, so existing links
// (and their expiry) stay untouched.
type Page struct {
	// empty is shown when there is nothing to link
	title, intro, empty fmt.Stringer
	load                func(context.Context) ([]Option, error)
	apply               func(ctx context.Context, add, remove []int) error
	done                func() tea.Cmd

	options []Option
	form    *form.Form[selection]
	loading bool
	err     error
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Keyed]
var _ kit.Keyed = (*Page)(nil)

// [Page] implements [kit.Handler]
var _ kit.Handler = (*Page)(nil)

// [Page] implements [kit.Mounter]
var _ kit.Mounter = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

// Open pushes the page on the router c belongs to; done runs after saving.
func Open(
	c *kit.Ctx, title, intro, empty fmt.Stringer,
	load func(context.Context) ([]Option, error),
	apply func(ctx context.Context, add, remove []int) error,
	done func() tea.Cmd,
) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	router.Push(&Page{title: title, intro: intro, empty: empty, load: load, apply: apply, done: done})
	return nil
}

func (p *Page) Title() string { return p.title.String() }

func (p *Page) Mount(c *kit.Ctx) tea.Cmd {
	p.loading = true
	return c.Go(func(ctx context.Context) tea.Msg {
		options, err := p.load(ctx)
		return loaded{options, err}
	})
}

func (p *Page) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(loaded); ok {
		p.loading, p.err, p.options = false, msg.err, msg.options
		if p.err == nil && len(p.options) > 0 {
			p.form = p.build(c)
		}
	}
	return nil
}

func rowID(id int) string { return "o" + strconv.Itoa(id) }

func (p *Page) build(c *kit.Ctx) *form.Form[selection] {
	parts := make([]form.Part, 0, len(p.options)+1)
	initial := selection{}
	for _, o := range p.options {
		parts = append(parts, form.NewCheckbox(rowID(o.ID), i18n.RawText(o.Label)))
		initial[rowID(o.ID)] = o.Linked
	}
	parts = append(parts, form.Row(
		form.NewButton(i18n.Text("crud.btn_reset"), form.Do(form.Reset)),
		form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
		form.NewButton(i18n.Text("link_select.btn_save"), form.Do(form.Submit), keys.Save()),
	))
	return form.New[selection](parts...).
		SetInitial(initial).
		DiscardGuard(crud.DiscardGuard).
		OnCancel(func(*kit.Ctx) tea.Cmd { p.leave(c); return nil }).
		OnSubmit(func(fc *kit.Ctx, data selection, err error) tea.Cmd { return p.save(c, fc, data, err) })
}

// Diff compares the checked boxes with the loaded options.
func Diff(options []Option, data map[string]any) (add, remove []int) {
	for _, o := range options {
		switch checked, _ := data[rowID(o.ID)].(bool); {
		case checked && !o.Linked:
			add = append(add, o.ID)
		case !checked && o.Linked:
			remove = append(remove, o.ID)
		}
	}
	return add, remove
}

func (p *Page) save(c, fc *kit.Ctx, data selection, err error) tea.Cmd {
	if err != nil {
		message.Open(fc, message.Error, i18n.Text("link_select.save_failed", err), nil)
		return nil
	}
	add, remove := Diff(p.options, data)
	if len(add) == 0 && len(remove) == 0 {
		p.leave(c)
		return nil
	}
	work := func(ctx context.Context, _ progress.Report) error { return p.apply(ctx, add, remove) }
	progress.New(progress.Spinner, i18n.Text("link_select.saving"), work).Open(fc, func(err error) tea.Cmd {
		if err != nil {
			message.Open(fc, message.Error, i18n.Text("link_select.save_failed", err), nil)
			return nil
		}
		p.leave(c)
		return p.done()
	})
	return nil
}

func (p *Page) leave(c *kit.Ctx) {
	if router, ok := kit.Nearest[*layout.Router](c); ok && router.Top() == kit.Component(p) {
		router.Pop()
	}
}

func (p *Page) Children() []kit.Component {
	if p.form == nil {
		return nil
	}
	return []kit.Component{p.form}
}

func (p *Page) FocusedChild() kit.Component {
	if p.form == nil {
		return nil
	}
	return p.form
}

// Bindings leave the page while there is no form to cancel.
func (p *Page) Bindings(c *kit.Ctx) []kit.Binding {
	back := keys.Back()
	back.SetEnabled(p.form == nil)
	return []kit.Binding{{Key: back, Do: func(*kit.Ctx) tea.Cmd { p.leave(c); return nil }}}
}

func (p *Page) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	intro := st.Muted.Width(w).Render(p.intro.String())
	top := lipgloss.Height(intro) + 1
	var body string
	switch {
	case p.loading:
		body = st.Muted.Render(i18n.T("link_select.loading"))
	case p.err != nil:
		body = st.Error.Width(w).Render(i18n.T("link_select.load_failed", p.err))
	case p.form == nil:
		body = st.Muted.Width(w).Render(p.empty.String())
	default:
		body = c.RenderAt(p.form, 0, top, w, max(0, h-top))
	}
	return intro + "\n\n" + body
}
