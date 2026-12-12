// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package next

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/ui/tui/next/popups/choose"
	"github.com/toeirei/keymaster/ui/tui/next/popups/message"
)

type demoLock struct {
	Lock   bool     `form:"lock"`
	Name   string   `form:"name"`
	Color  string   `form:"color"`
	Labels []string `form:"labels"`
}

// demoDisabled shows disabled form fields, a disabled form, list and button.
type demoDisabled struct {
	root    *layout.Stack
	body    *layout.Stack
	form    *form.Form[demoLock]
	list    *widget.List[string]
	buttons *widget.Buttons
}

// [demoDisabled] implements [kit.Component]
var _ kit.Component = (*demoDisabled)(nil)

// [demoDisabled] implements [kit.Container]
var _ kit.Container = (*demoDisabled)(nil)

// [demoDisabled] implements [kit.Keyed]
var _ kit.Keyed = (*demoDisabled)(nil)

// [demoDisabled] implements [kit.Titled]
var _ kit.Titled = (*demoDisabled)(nil)

func newDemoDisabled() *demoDisabled {
	colors := []string{"red", "green", "blue"}
	name := form.NewText(i18n.RawText("Name"), i18n.RawText("Save stays disabled while empty"))
	color := form.NewPicker(i18n.RawText("Color"), func(c *kit.Ctx, current string, set func(string) tea.Cmd) tea.Cmd {
		choose.Open(c, i18n.RawText("Color"), colors, func(s string) string { return s }, slices.Index(colors, current), set)
		return nil
	}, func(s string) string {
		if s == "" {
			return i18n.T("crud.none")
		}
		return s
	})
	save := form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save())
	save.Disabled = true

	f := form.New[demoLock](
		form.Item("lock", form.NewCheckbox(i18n.RawText("Lock name and color"))),
		form.Item("name", name),
		form.Item("color", color),
		form.Item("labels", form.NewTags(i18n.RawText("Labels"), i18n.RawText("type, enter adds"))),
		form.Line(form.F("_save", save)).Aligned(form.Right),
	)
	f.OnChange = func(c *kit.Ctx) tea.Cmd {
		d, _ := f.Get()
		name.Disabled, color.Disabled = d.Lock, d.Lock
		save.Disabled = strings.TrimSpace(d.Name) == ""
		return nil
	}
	f.OnSubmit = func(c *kit.Ctx, d demoLock, err error) tea.Cmd {
		message.Open(c, message.Success, i18n.RawText(fmt.Sprintf("%+v", d)), nil)
		return nil
	}

	show := func(s string) func(c *kit.Ctx) tea.Cmd {
		return func(c *kit.Ctx) tea.Cmd {
			message.Open(c, message.Info, i18n.RawText(s), nil)
			return nil
		}
	}
	list := widget.NewList([]string{"Alpha", "Bravo", "Charlie", "Delta", "Echo"}, func(s string) string { return s },
		func(c *kit.Ctx, s []string) tea.Cmd { return show("Selected " + s[0])(c) })
	buttons := widget.NewButtons(
		widget.Button{Label: i18n.RawText("One"), Press: show("One")},
		widget.Button{Label: i18n.RawText("Two (disabled)"), Disabled: true, Press: show("Two")},
		widget.Button{Label: i18n.RawText("Three"), Press: show("Three")},
	)

	body := layout.NewStack(layout.Horizontal,
		layout.Item{Comp: f, Size: layout.Flex(1)},
		layout.Item{Comp: list, Size: layout.Fixed(20)},
	)
	body.Gap = 2
	root := layout.NewStack(layout.Vertical,
		layout.Item{Comp: caption("The checkbox disables Name and Color; Save needs a name."), Size: layout.Fixed(1)},
		layout.Item{Comp: body, Size: layout.Flex(1)},
		layout.Item{Comp: buttons, Size: layout.Fixed(1)},
	)
	root.Focus = 1
	return &demoDisabled{root, body, f, list, buttons}
}

func (d *demoDisabled) Title() string               { return "Disabled" }
func (d *demoDisabled) Children() []kit.Component   { return []kit.Component{d.root} }
func (d *demoDisabled) FocusedChild() kit.Component { return d.root }

// nextPane cycles form, list and buttons, disabled or not.
func (d *demoDisabled) nextPane(*kit.Ctx) tea.Cmd {
	switch {
	case d.root.Focus == 2:
		d.root.Focus, d.body.Focus = 1, 0
	case d.body.Focus == 0:
		d.body.Focus = 1
	default:
		d.root.Focus = 2
	}
	return nil
}

func toggle(keyName, what string, disabled *bool) kit.Binding {
	verb := "lock "
	if *disabled {
		verb = "unlock "
	}
	return kit.Binding{
		Key: key.NewBinding(key.WithKeys(keyName), key.WithHelp(keyName, verb+what)),
		Do:  func(*kit.Ctx) tea.Cmd { *disabled = !*disabled; return nil },
	}
}

func (d *demoDisabled) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{
		{Key: keys.Back(), Do: func(c *kit.Ctx) tea.Cmd {
			if r, ok := kit.Nearest[*layout.Router](c); ok {
				r.Pop()
			}
			return nil
		}},
		{Key: key.NewBinding(key.WithKeys("ctrl+n"), key.WithHelp("ctrl+n", "next pane")), Do: d.nextPane},
		toggle("ctrl+l", "form", &d.form.Disabled),
		toggle("ctrl+t", "list", &d.list.Disabled),
	}
}

func (d *demoDisabled) Render(c *kit.Ctx, w, h int) string {
	state := func(disabled bool) string {
		if disabled {
			return "disabled"
		}
		return "enabled"
	}
	status := c.Theme().Muted.Render(fmt.Sprintf("form %s · list %s", state(d.form.Disabled), state(d.list.Disabled)))
	return c.RenderAt(d.root, 0, 0, w, max(0, h-2)) + "\n\n" + status
}
