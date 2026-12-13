// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package nextold

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/next/demo"
	"github.com/toeirei/keymaster/v2/ui/tui/nextold/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/nextold/menu"
	"github.com/toeirei/keymaster/v2/ui/tui/nextold/placeholder"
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
		var sub []menu.Item
		for i, e := range demo.Entries() {
			sub = append(sub, menu.Entry(fmt.Sprintf("test.%d", i), i18n.RawText(e.Name)))
		}
		items = append(items, menu.Entry("", i18n.RawText("Test"), sub...))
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
	switch {
	case item.ID == "dashboard.show":
		ct.router.Reset(dashboard.New(ct.client))
	case item.ID == "settings.language":
		ct.chooseLanguage(c)
	case item.ID == "settings.theme":
		ct.chooseTheme(c)
	case strings.HasPrefix(item.ID, "test."):
		i, _ := strconv.Atoi(strings.TrimPrefix(item.ID, "test."))
		if e := demo.Entries()[i]; e.Page != nil {
			ct.router.Push(e.Page())
		} else {
			e.Popup(c)
		}
	default:
		ct.router.Push(placeholder.New(item.Name))
	}
	return nil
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
