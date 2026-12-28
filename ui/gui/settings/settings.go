// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package settings is the settings page: language, theme, the dashboard
// activity, the database profiles and where Keymaster keeps its files.
// Every change applies and saves at once.
package settings

import (
	"errors"
	"maps"
	"slices"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
)

// IDs of the page's controls.
const (
	LanguageID = "settings_language"
	ThemeID    = "settings_theme"
	ActivityID = "settings_activity"
	ProfilesID = "settings_profiles"
)

// Prefs are the settings the GUI shows and saves.
type Prefs struct {
	Language string
	// Theme is a name from [kit.Themes]; "" follows the system.
	Theme    string
	Activity client.AuditFilter
}

// Env is what the page shows besides the prefs; zero values hide it.
type Env struct {
	// OpenPassword opens the authenticated web frontend’s native password form.
	OpenPassword       func()
	OpenPasskeys       func()
	OpenSessionTimeout func()
	// Profiles manages the database profiles; nil hides them.
	Profiles *ProfileStore
	// ConfigFile is where the settings are saved; LogFile the log, "" off.
	ConfigFile, LogFile string
}

// Page shows and saves the settings.
type Page struct {
	prefs   Prefs
	save    func(Prefs) error
	applied func(*gg.Window, Prefs)
	env     Env
	look    *form.Form
	dash    *form.Form
	status  string
	failed  bool
	// changed is set by the controls; the next view applies the prefs
	changed bool
	// profiles is the open profile list, nil for the settings
	profiles kit.Page
}

// New shows prefs; save persists them (nil keeps them for the session) and
// applied runs after every change, e.g. to rebuild texts in a new language.
func New(prefs Prefs, save func(Prefs) error, applied func(*gg.Window, Prefs), env Env) *Page {
	if prefs.Language == "" {
		prefs.Language = i18n.GetLang()
	}
	if prefs.Theme == "" {
		prefs.Theme = kit.SystemTheme
	}
	if !prefs.Activity.Valid() {
		prefs.Activity = client.AuditAll
	}
	p := &Page{prefs: prefs, save: save, applied: applied, env: env}
	p.build()
	return p
}

// build makes the forms, in the language set now.
func (p *Page) build() {
	locales := i18n.GetAvailableLocales()
	languages := make([]form.Option, 0, len(locales))
	for _, code := range slices.Sorted(maps.Keys(locales)) {
		languages = append(languages, form.Option{Value: code, Label: locales[code]})
	}
	themes := make([]form.Option, 0)
	for _, name := range kit.Themes() {
		label := name
		if name == kit.SystemTheme {
			label = i18n.T("gui.theme_system")
		}
		themes = append(themes, form.Option{Value: name, Label: label})
	}
	filters := make([]form.Option, 0, 3)
	for _, f := range []client.AuditFilter{client.AuditAll, client.AuditNotable, client.AuditAttention} {
		filters = append(filters, form.Option{Value: string(f), Label: i18n.T("audit_filter." + string(f))})
	}
	activity := string(p.prefs.Activity)
	p.look = form.New(
		form.NewSelect(LanguageID, i18n.T("menu.language"), &p.prefs.Language, func() []form.Option { return languages }).
			OnChange(func(string) { p.changed = true }),
		form.Note(func() string { return i18n.T("gui.language_hint") }),
		form.NewSelect(ThemeID, i18n.T("menu.theme"), &p.prefs.Theme, func() []form.Option { return themes }).
			OnChange(func(string) { p.changed = true }),
		form.Note(func() string { return i18n.T("gui.theme_hint") }),
	)
	p.dash = form.New(
		form.NewSelect(ActivityID, i18n.T("settings.dashboard_activity.title"), &activity, func() []form.Option { return filters }).
			OnChange(func(v string) { p.prefs.Activity = client.AuditFilter(v); p.changed = true }),
		form.Note(func() string { return i18n.T("settings.dashboard_activity.hint") }),
	)
}

// apply shows the language and theme and saves the prefs; on failure they
// stay active for the session.
func (p *Page) apply(w *gg.Window) {
	lang := i18n.GetLang()
	i18n.SetLang(p.prefs.Language)
	if i18n.GetLang() != lang {
		gg.SetLocale(kit.Locale())
		p.build()
	}
	kit.ApplyTheme(w, p.prefs.Theme)
	saved := p.prefs
	if saved.Theme == kit.SystemTheme {
		saved.Theme = ""
	}
	switch err := p.saveOrNot(saved); {
	case p.save == nil:
		p.status, p.failed = i18n.T("settings.applied_session"), false
	case err != nil:
		p.status, p.failed = i18n.T("settings.save_failed", err), true
	case p.env.ConfigFile != "":
		p.status, p.failed = i18n.T("settings.saved_to", p.env.ConfigFile), false
	default:
		p.status, p.failed = i18n.T("settings.saved"), false
	}
	if p.applied != nil {
		p.applied(w, saved)
	}
}

// saveOrNot saves prefs if the page has a way to.
func (p *Page) saveOrNot(prefs Prefs) error {
	if p.save == nil {
		return nil
	}
	return p.save(prefs)
}

// View is the open profile list, or the settings in cards.
func (p *Page) View(w *gg.Window) gg.View {
	if p.changed {
		p.changed = false
		w.QueueCommand(p.apply)
	}
	if p.profiles != nil {
		return p.profiles.View(w)
	}
	t := gg.CurrentTheme()
	cards := []gg.View{
		kit.Card(i18n.T("settings.section_appearance"), p.look.View(w)),
		kit.Card(i18n.T("settings.section_dashboard"), p.dash.View(w)),
	}
	var signIn []gg.View
	if p.env.OpenPassword != nil {
		signIn = append(signIn, kit.Button("settings_change_password", "Change Password", func(*gg.Window) { p.env.OpenPassword() }))
	}
	if p.env.OpenPasskeys != nil {
		signIn = append(signIn, kit.Button("settings_passkeys", "Manage Passkeys", func(*gg.Window) { p.env.OpenPasskeys() }))
	}
	if p.env.OpenSessionTimeout != nil {
		signIn = append(signIn, kit.Button("settings_session_timeout", "Session Timeout", func(*gg.Window) { p.env.OpenSessionTimeout() }))
	}
	if len(signIn) > 0 {
		cards = append(cards, kit.Card("Operator sign-in", signIn...))
	}
	if p.env.Profiles != nil {
		cards = append(cards, kit.Card(i18n.T("settings.section_profiles"),
			kit.Wrapped(p.profileSummary()),
			gg.Row(gg.ContainerCfg{Padding: gg.NoPadding, Content: []gg.View{
				kit.Button(ProfilesID, i18n.T("settings.manage_profiles"), p.openProfiles),
			}}),
		))
	}
	if p.env.ConfigFile != "" {
		log := kit.Wrapped(i18n.T("settings.log_off"))
		if p.env.LogFile != "" {
			log = kit.Path(i18n.T("gui.log_file"), p.env.LogFile)
		}
		cards = append(cards, kit.Card(i18n.T("settings.section_files"),
			kit.Path(i18n.T("gui.config_file"), p.env.ConfigFile), log))
	}
	content := []gg.View{kit.Muted(i18n.T("settings.intro")), kit.Cards(cards...)}
	if p.status != "" {
		style := t.TextStyleSecondary
		if p.failed {
			style = t.TextStyleError
		}
		content = append(content, kit.Styled(p.status, style))
	}
	return kit.Scroll(w, "settings_scroll", 120, content...)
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

func (p *Page) openProfiles(*gg.Window) {
	p.profiles = newProfiles(p.env.Profiles, func(*gg.Window) { p.profiles = nil })
}

// errSaving wraps a store error for a dialog.
func errSaving(err error) error { return errors.New(i18n.T("profiles.save_failed", err)) }
