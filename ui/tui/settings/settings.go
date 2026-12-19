// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package settings is the settings page: language, theme, the dashboard
// activity, the database profiles and where Keymaster keeps its files.
// Every change applies and saves at once.
package settings

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/profiles"
)

// Prefs are the persistent user settings.
type Prefs struct {
	Language string             `form:"language"`
	Theme    string             `form:"theme"`
	Activity client.AuditFilter `form:"activity"`
}

// Env is what the page shows besides the prefs; zero values hide it.
type Env struct {
	// Profiles manages the database profiles; nil hides them.
	Profiles *profiles.Store
	// ConfigFile is where the settings are saved; LogFile the log, "" off.
	ConfigFile, LogFile string
}

// status is the outcome of the last save.
type status struct {
	text fmt.Stringer
	err  bool
}

type Page struct {
	form   *form.Form[Prefs]
	save   func(Prefs) error
	env    Env
	status status
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

// text is a text built when it is shown, e.g. from data that changes.
type text func() string

func (t text) String() string { return t() }

// New shows the current settings; save applies and persists them.
func New(current theme.Theme, activity client.AuditFilter, save func(Prefs) error, env Env) *Page {
	locales := i18n.GetAvailableLocales()
	themes := theme.Builtin()
	names := make([]string, len(themes))
	for i, t := range themes {
		names[i] = t.Name
	}
	p := &Page{save: save, env: env}
	parts := []form.Part{
		form.NewLabel(i18n.Text("settings.intro")),
		form.NewSpacer(1), form.NewHeading(i18n.Text("settings.section_appearance")),
		form.NewSelect("language", i18n.Text("menu.language"), slices.Sorted(maps.Keys(locales)), func(code string) string { return locales[code] }).
			Hint(i18n.Text("settings.language_hint")),
		form.NewChoice("theme", i18n.Text("menu.theme"), names, nil).
			Hint(i18n.Text("settings.theme_hint")),
		form.NewSpacer(1), form.NewHeading(i18n.Text("settings.section_dashboard")),
		form.NewSelect("activity", i18n.Text("settings.dashboard_activity.title"),
			[]client.AuditFilter{client.AuditAll, client.AuditNotable, client.AuditAttention},
			func(f client.AuditFilter) string { return i18n.T("audit_filter." + string(f)) }).
			Hint(i18n.Text("settings.dashboard_activity.hint")),
	}
	if env.Profiles != nil {
		parts = append(parts,
			form.NewSpacer(1), form.NewHeading(i18n.Text("settings.section_profiles")),
			form.NewLabel(text(p.profileSummary)),
			form.Row(form.NewButton(i18n.Text("settings.manage_profiles"), p.manageProfiles)).Left(),
		)
	}
	if env.ConfigFile != "" {
		parts = append(parts,
			form.NewSpacer(1), form.NewHeading(i18n.Text("settings.section_files")),
			form.NewLabel(i18n.Text("settings.config_file", env.ConfigFile)),
			form.NewLabel(text(p.logFile)),
		)
	}
	p.form = form.New[Prefs](parts...).
		SetInitial(Prefs{i18n.GetLang(), current.Name, activity}).
		Compact().
		OnChange(p.apply)
	return p
}

// apply shows the theme and saves the settings; on failure they stay
// active for the session.
func (p *Page) apply(c *kit.Ctx) tea.Cmd {
	data, err := p.form.Get()
	if t, ok := theme.Find(theme.Builtin(), data.Theme); ok {
		c.App().SetTheme(t)
	}
	switch {
	case err != nil:
	case p.save == nil:
		p.status = status{i18n.Text("settings.applied_session"), false}
		return nil
	default:
		err = p.save(data)
	}
	switch {
	case err != nil:
		p.status = status{i18n.WrapError(err, "settings.save_failed"), true}
	case p.env.ConfigFile != "":
		p.status = status{i18n.Text("settings.saved_to", p.env.ConfigFile), false}
	default:
		p.status = status{i18n.Text("settings.saved"), false}
	}
	return nil
}

// manageProfiles opens the profile list on the page's router.
func (p *Page) manageProfiles(c *kit.Ctx) tea.Cmd {
	if router, ok := kit.Nearest[*layout.Router](c); ok {
		router.Push(profiles.New(p.env.Profiles))
	}
	return nil
}

// profileSummary counts the profiles and names the default and the
// running one.
func (p *Page) profileSummary() string {
	ps, err := p.env.Profiles.List()
	if err != nil {
		return i18n.T("profiles.save_failed", err)
	}
	def, running := i18n.T("settings.profiles_no_default"), i18n.T("settings.profiles_override")
	for _, pr := range ps {
		if pr.Default {
			def = pr.Name
		}
		if pr.Running {
			running = pr.Name + " (" + pr.Type + ")"
		}
	}
	return strings.Join([]string{
		i18n.T("settings.profiles_count", len(ps)),
		i18n.T("settings.profiles_default", def),
		i18n.T("settings.profiles_running", running),
	}, " · ")
}

func (p *Page) logFile() string {
	if p.env.LogFile == "" {
		return i18n.T("settings.log_off")
	}
	return i18n.T("settings.log_file", p.env.LogFile)
}

func (p *Page) Title() string               { return i18n.T("menu.settings") }
func (p *Page) Children() []kit.Component   { return []kit.Component{p.form} }
func (p *Page) FocusedChild() kit.Component { return p.form }

// Render puts the form top left at its natural width, the outcome of the
// last save below it.
func (p *Page) Render(c *kit.Ctx, w, h int) string {
	fw, fh := lipgloss.Size(c.Render(p.form, w, h))
	out := c.RenderAt(p.form, 0, 0, fw, fh)
	if p.status.text == nil || fh+2 > h {
		return out
	}
	st := c.Theme().Muted
	if p.status.err {
		st = c.Theme().Error
	}
	return lipgloss.JoinVertical(lipgloss.Left, out, "", st.Width(w).Render(p.status.text.String()))
}
