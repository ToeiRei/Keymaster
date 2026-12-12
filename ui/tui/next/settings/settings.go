// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package settings is the settings page: language and theme, with a live
// theme preview. Leaving it with unsaved changes asks through the router.
package settings

import (
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
)

// Prefs are the persistent user settings.
type Prefs struct {
	Language string `form:"language"`
	Theme    string `form:"theme"`
}

type Page struct {
	form *form.Form[Prefs]
	save func(Prefs) error
	// saved is the theme of the saved state, restored when changes are dropped.
	saved theme.Theme
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Unmounter]
var _ kit.Unmounter = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

// New shows the current language and theme; save applies and persists them.
func New(current theme.Theme, save func(Prefs) error) *Page {
	locales := i18n.GetAvailableLocales()
	themes := theme.Builtin()
	names := make([]string, len(themes))
	for i, t := range themes {
		names[i] = t.Name
	}
	p := &Page{save: save, saved: current}
	p.form = form.New[Prefs](
		form.NewSelect("language", i18n.Text("menu.language"), slices.Sorted(maps.Keys(locales)), func(code string) string { return locales[code] }),
		form.NewSelect("theme", i18n.Text("menu.theme"), names, nil),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_reset"), form.Do(form.Reset)),
			form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
		).Center(),
	).
		SetInitial(Prefs{i18n.GetLang(), current.Name}).
		Compact().
		DiscardGuard(crud.DiscardGuard).
		OnChange(p.preview).
		OnReset(p.preview).
		OnSubmit(p.submit)
	return p
}

func (p *Page) preview(c *kit.Ctx) tea.Cmd {
	data, _ := p.form.Get()
	if t, ok := theme.Find(theme.Builtin(), data.Theme); ok {
		c.App().SetTheme(t)
	}
	return nil
}

func (p *Page) submit(c *kit.Ctx, data Prefs, err error) tea.Cmd {
	if err == nil && p.save != nil {
		err = p.save(data)
	}
	if err != nil {
		message.Open(c, message.Error, i18n.WrapError(err, "settings.save_failed"), nil)
		return nil
	}
	p.form.SetInitial(data)
	p.saved = c.App().Theme()
	return nil
}

// Unmount drops a previewed theme that was not saved.
func (p *Page) Unmount(c *kit.Ctx) {
	if p.form.Changed() {
		c.App().SetTheme(p.saved)
	}
}

func (p *Page) Title() string               { return i18n.T("menu.settings") }
func (p *Page) Children() []kit.Component   { return []kit.Component{p.form} }
func (p *Page) FocusedChild() kit.Component { return p.form }

// Render centers the form in the page.
func (p *Page) Render(c *kit.Ctx, w, h int) string {
	fw, fh := lipgloss.Size(c.Render(p.form, w, h))
	x, y := max(0, (w-fw)/2), max(0, (h-fh)/2)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, c.RenderAt(p.form, x, y, fw, fh))
}
