// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package demo

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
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
	save    *form.Button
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
	name := form.NewText("name", i18n.RawText("Name")).Placeholder(i18n.RawText("Save stays disabled while empty"))
	color := demoColorPicker()
	save := form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()).Disable(true)
	f := form.New[demoLock](
		form.NewCheckbox("lock", i18n.RawText("Lock name and color")),
		name,
		color,
		form.NewTags("labels", i18n.RawText("Labels")).Placeholder(i18n.RawText("type, enter adds")),
		form.Row(save).Right(),
	).OnSubmit(func(c *kit.Ctx, d demoLock, _ error) tea.Cmd {
		return notify(c, message.Success, fmt.Sprintf("%+v", d))
	})
	f.OnChange(func(*kit.Ctx) tea.Cmd {
		d, _ := f.Get()
		name.Disabled, color.Disabled = d.Lock, d.Lock
		save.Disabled = strings.TrimSpace(d.Name) == ""
		return nil
	})

	show := func(s string) func(*kit.Ctx) tea.Cmd {
		return func(c *kit.Ctx) tea.Cmd { return notify(c, message.Info, s) }
	}
	list := widget.NewList([]string{"Alpha", "Bravo", "Charlie", "Delta", "Echo"}, identity,
		func(c *kit.Ctx, s []string) tea.Cmd { return notify(c, message.Info, "Selected "+s[0]) })
	buttons := widget.NewButtons(
		widget.Button{Label: i18n.RawText("One"), Press: show("One")},
		widget.Button{Label: i18n.RawText("Two (disabled)"), Disabled: true, Press: show("Two")},
		widget.Button{Label: i18n.RawText("Three"), Press: show("Three")},
	)

	body := layout.NewStack(layout.Horizontal,
		layout.Item{Comp: f, Size: layout.Flex(1)},
		layout.Item{Comp: list, Size: layout.Fixed(20)},
	).Gap(2)
	root := layout.NewStack(layout.Vertical,
		layout.Item{Comp: caption("The checkbox disables Name and Color; Save needs a name."), Size: layout.Fixed(1)},
		layout.Item{Comp: body, Size: layout.Flex(1)},
		layout.Item{Comp: buttons, Size: layout.Fixed(1)},
	)
	root.Focus = 1
	return &demoDisabled{root, body, f, list, buttons, save}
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
		popBinding(c),
		{Key: key.NewBinding(key.WithKeys("ctrl+n"), key.WithHelp("ctrl+n", "next pane")), Do: d.nextPane},
		toggle("ctrl+l", "form", &d.form.Disabled),
		toggle("ctrl+t", "list", &d.list.Disabled),
	}
}

func (d *demoDisabled) Render(c *kit.Ctx, w, h int) string {
	status := fmt.Sprintf("form %s · list %s", disabledText(d.form.Disabled), disabledText(d.list.Disabled))
	return renderWithStatus(c, d.root, w, h, status)
}

func disabledText(disabled bool) string {
	if disabled {
		return "disabled"
	}
	return "enabled"
}
