// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package settings is the settings popup: language and theme, with a live
// theme preview.
package settings

import (
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// Prefs are the persistent user settings.
type Prefs struct {
	Language string `form:"language"`
	Theme    string `form:"theme"`
}

type Popup struct {
	form *form.Form[Prefs]
	// orig is the theme to restore when the changes are discarded.
	orig theme.Theme
}

// [Popup] implements [kit.Component]
var _ kit.Component = (*Popup)(nil)

// [Popup] implements [kit.Container]
var _ kit.Container = (*Popup)(nil)

// [Popup] implements [kit.Keyed]
var _ kit.Keyed = (*Popup)(nil)

// [Popup] implements [kit.Titled]
var _ kit.Titled = (*Popup)(nil)

// Open shows the current language and theme; onSave gets the saved prefs.
// The theme is already applied when onSave runs.
func Open(c *kit.Ctx, onSave func(Prefs) tea.Cmd) kit.LayerID {
	return kit.OpenFor(c, New(c.App().Theme()), onSave)
}

func New(current theme.Theme) *Popup {
	locales := i18n.GetAvailableLocales()
	themes := theme.Builtin()
	names := make([]string, len(themes))
	for i, t := range themes {
		names[i] = t.Name
	}
	p := &Popup{orig: current}
	p.form = form.New[Prefs](
		form.NewSelect("language", i18n.Text("menu.language"), slices.Sorted(maps.Keys(locales)), func(code string) string { return locales[code] }),
		form.NewSelect("theme", i18n.Text("menu.theme"), names, nil),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
		).Center(),
	).
		SetInitial(Prefs{i18n.GetLang(), current.Name}).
		WindowTitle(i18n.Text("menu.settings")).
		Compact().
		Align(form.Center).
		DiscardGuard(crud.DiscardGuard).
		OnChange(p.preview).
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.App().SetTheme(p.orig); c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, data Prefs, err error) tea.Cmd {
			if err == nil {
				c.Resolve(data)
			}
			return nil
		})
	return p
}

func (p *Popup) preview(c *kit.Ctx) tea.Cmd {
	data, _ := p.form.Get()
	if t, ok := theme.Find(theme.Builtin(), data.Theme); ok {
		c.App().SetTheme(t)
	}
	return nil
}

func (p *Popup) Title() string                      { return p.form.Title() }
func (p *Popup) Children() []kit.Component          { return []kit.Component{p.form} }
func (p *Popup) FocusedChild() kit.Component        { return p.form }
func (p *Popup) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(p.form, 0, 0, w, h) }

// Bindings closes on a click outside while nothing changed; with changes the
// click does nothing, because closing would discard them.
func (p *Popup) Bindings(c *kit.Ctx) []kit.Binding {
	closeKey := keys.Cancel()
	closeKey.SetEnabled(!p.form.Changed())
	return []kit.Binding{{Key: closeKey, Do: func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }, Hidden: true, ClickOutside: true}}
}
