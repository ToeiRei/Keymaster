// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package next

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
	"github.com/toeirei/keymaster/v2/ui/tui/next/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/next/menu"
	"github.com/toeirei/keymaster/v2/ui/tui/next/placeholder"
)

const (
	menuMin      = 20
	menuMax      = 40
	menuCollapse = 50
)

// content is the menu beside a router. A pushed page takes focus; with only
// the base page, focus stays where the user put it.
type content struct {
	client       client.Client
	stack        *layout.Stack
	menu         *menu.Menu
	router       *layout.Router
	saveLanguage func(code string) error
}

// [content] implements [kit.Component]
var _ kit.Component = (*content)(nil)

// [content] implements [kit.Container]
var _ kit.Container = (*content)(nil)

// [content] implements [kit.Keyed]
var _ kit.Keyed = (*content)(nil)

func newContent(c client.Client, test bool, saveLanguage func(code string) error) *content {
	items := []menu.Item{
		menu.Entry("dashboard.show", i18n.Text("menu.dashboard")),
		menu.Entry("publickey.list", i18n.Text("menu.public_keys")),
		menu.Entry("account.list", i18n.Text("menu.accounts")),
		menu.Entry("auditlog.list", i18n.Text("menu.auditlog")),
		menu.Entry("", i18n.Text("menu.deploy"),
			menu.Entry("deploy.dirty", i18n.Text("menu.deploy_dirty")),
			menu.Entry("deploy.all", i18n.Text("menu.deploy_all")),
			menu.Entry("deploy.verify", i18n.Text("menu.verify_all")),
		),
		menu.Entry("", i18n.Text("menu.settings"),
			menu.Entry("settings.language", i18n.Text("menu.language")),
			menu.Entry("settings.theme", i18n.Text("menu.theme")),
		),
	}
	if test {
		items = append(items, menu.Entry("", i18n.RawText("Test"),
			menu.Entry("test.message", i18n.RawText("Message")),
			menu.Entry("test.progress.spinner", i18n.RawText("Progress Spinner")),
			menu.Entry("test.progress.bar", i18n.RawText("Progress Bar")),
			menu.Entry("test.progress.stacked", i18n.RawText("Stacked Progress")),
			menu.Entry("test.form", i18n.RawText("Form")),
			menu.Entry("test.crud", i18n.RawText("CRUD")),
			menu.Entry("test.multilist", i18n.RawText("Multiselect")),
			menu.Entry("test.groups", i18n.RawText("Groups")),
			menu.Entry("test.layout", i18n.RawText("Layout")),
			menu.Entry("test.disabled", i18n.RawText("Disabled")),
			menu.Entry("test.elements", i18n.RawText("Form elements")),
		))
	}

	ct := &content{
		client:       c,
		menu:         menu.New(items...),
		router:       layout.NewRouter(dashboard.New(c)),
		saveLanguage: saveLanguage,
	}
	ct.menu.OnSelect = ct.selected
	ct.stack = layout.NewStack(layout.Horizontal,
		layout.Item{Comp: ct.menu, Size: layout.Func(ct.menuWidth)},
		layout.Item{Comp: ct.router, Size: layout.Flex(1)},
	).FocusFn(func(focus int) int {
		if ct.router.Depth() > 1 {
			return 1
		}
		return focus
	})
	return ct
}

func (ct *content) menuFocused() bool { return ct.stack.FocusedChild() == ct.menu }

func (ct *content) menuWidth(remaining, _ int) int {
	if !ct.menuFocused() {
		if remaining <= menuCollapse {
			return 0
		}
		return menuMin
	}
	return max(menuMin, min(ct.menu.NaturalWidth(), menuMax, remaining))
}

func (ct *content) Children() []kit.Component   { return []kit.Component{ct.stack} }
func (ct *content) FocusedChild() kit.Component { return ct.stack }

func (ct *content) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(ct.stack, 0, 0, w, h) }

// Bindings returns from the base page to the menu.
func (ct *content) Bindings(c *kit.Ctx) []kit.Binding {
	if ct.menuFocused() || ct.router.Depth() > 1 {
		return nil
	}
	return []kit.Binding{{Key: keys.LeftBack(), Do: func(*kit.Ctx) tea.Cmd { ct.stack.Focus = 0; return nil }}}
}

func (ct *content) selected(c *kit.Ctx, item menu.Item) tea.Cmd {
	switch item.ID {
	case "dashboard.show":
		ct.router.Reset(dashboard.New(ct.client))
	case "settings.language":
		ct.chooseLanguage(c)
	case "settings.theme":
		ct.chooseTheme(c)
	case "test.message":
		message.Open(c, message.Info, i18n.RawText("Popups stack, close themselves and restore title and key help."), nil)
	case "test.progress.spinner":
		progress.New(progress.Spinner, i18n.RawText("Test Progress Spinner"), sleepWork(2*time.Second, 1)).Open(c, done(c))
	case "test.progress.bar":
		progress.New(progress.Bar, i18n.RawText("Test Progress Bar"), sleepWork(25*time.Millisecond, 100)).
			Cancellable().
			Open(c, done(c))
	case "test.progress.stacked":
		progress.New(progress.Bar, i18n.RawText("Lower: keeps running"), sleepWork(80*time.Millisecond, 50)).
			Cancellable().
			Open(c, done(c))
		progress.New(progress.Spinner, i18n.RawText("Upper: closes first"), sleepWork(2*time.Second, 1)).
			Open(c, func(error) tea.Cmd { return nil })
	case "test.form":
		openDemoForm(c)
	case "test.elements":
		openDemoElements(c)
	case "test.crud":
		ct.router.Push(newDemoCrud())
	case "test.readonly":
		ct.router.Push(newDemoReadOnly())
	case "test.multilist":
		ct.router.Push(newDemoMulti())
	case "test.groups":
		ct.router.Push(newDemoGroups())
	case "test.layout":
		ct.router.Push(newDemoLayout())
	case "test.disabled":
		ct.router.Push(newDemoDisabled())
	default:
		ct.router.Push(placeholder.New(item.Name))
	}
	return nil
}

// sleepWork simulates work in steps and honours cancellation.
func sleepWork(step time.Duration, steps int) func(ctx context.Context, report progress.Report) error {
	return func(ctx context.Context, report progress.Report) error {
		for i := range steps {
			select {
			case <-time.After(step):
			case <-ctx.Done():
				return ctx.Err()
			}
			if steps > 1 {
				status := i18n.RawText(fmt.Sprintf("%d / %d", i+1, steps))
				report(progress.Progress{Percent: float64(i+1) / float64(steps), Status: status})
			}
		}
		return nil
	}
}

func done(c *kit.Ctx) func(error) tea.Cmd {
	return func(err error) tea.Cmd {
		if err != nil {
			return notify(c, message.Warning, err.Error())
		}
		return notify(c, message.Success, "Done.")
	}
}

type langOption struct{ Code, Name string }

func (ct *content) chooseLanguage(c *kit.Ctx) {
	locales := i18n.GetAvailableLocales()
	opts := make([]langOption, 0, len(locales))
	for _, code := range slices.Sorted(maps.Keys(locales)) {
		opts = append(opts, langOption{code, locales[code]})
	}
	current := max(0, slices.IndexFunc(opts, func(o langOption) bool { return o.Code == i18n.GetLang() }))
	choose.New(i18n.Text("settings.language.select"), opts, func(o langOption) string { return o.Name }).
		Current(current).
		Open(c, func(o langOption) tea.Cmd { ct.setLanguage(c, o.Code); return nil })
}

func (ct *content) setLanguage(c *kit.Ctx, code string) {
	i18n.SetLang(code)
	if ct.saveLanguage == nil {
		return
	}
	if err := ct.saveLanguage(code); err != nil {
		message.Open(c, message.Error, i18n.WrapError(err, "settings.language.save_failed"), nil)
	}
}

func (ct *content) chooseTheme(c *kit.Ctx) {
	themes := theme.Builtin()
	current := max(0, slices.IndexFunc(themes, func(t theme.Theme) bool { return t.Name == c.App().Theme().Name }))
	choose.New(i18n.Text("settings.theme.select"), themes, func(t theme.Theme) string { return t.Name }).
		Current(current).
		Open(c, func(t theme.Theme) tea.Cmd { c.App().SetTheme(t); return nil })
}
