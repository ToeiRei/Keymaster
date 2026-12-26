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

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the page's controls. The tile of a theme is
// stage.ChoiceID(ThemeID, name); the Copy IDs copy a file's path.
const (
	LanguageID   = "settings_language"
	ThemeID      = "settings_theme"
	ActivityID   = "settings_activity"
	ProfilesID   = "settings_profiles"
	ConfigCopyID = "settings_config_copy"
	LogCopyID    = "settings_log_copy"
)

// sideBySide is the room the settings and the cards need beside each other.
const sideBySide = 700

// Prefs are the settings the GUI shows and saves.
type Prefs struct {
	Language string
	// Theme is a name from [kit.Themes]; "" follows the system.
	Theme    string
	Activity client.AuditFilter
}

// Env is what the page shows besides the prefs; zero values hide it.
type Env struct {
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
	status  string
	failed  bool
	// changed is set by the controls; the next view applies the prefs
	changed bool
	// copied is the ID of the path copied last
	copied string
	// profiles is the open profile list, nil for the settings
	profiles *profiles
}

// *[Page] has, for its profile list, an own header with its buttons.
var (
	_ kit.Backed    = (*Page)(nil)
	_ kit.Headed    = (*Page)(nil)
	_ kit.Subtitled = (*Page)(nil)
)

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
	return &Page{prefs: prefs, save: save, applied: applied, env: env}
}

// Subtitle tells that there is nothing to save.
func (p *Page) Subtitle() string { return i18n.T("settings.intro") }

// apply shows the language and theme and saves the prefs; on failure they
// stay active for the session.
func (p *Page) apply(w *gg.Window) {
	lang := i18n.GetLang()
	i18n.SetLang(p.prefs.Language)
	if i18n.GetLang() != lang {
		gg.SetLocale(kit.Locale())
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

// View is the open profile list, or the settings with, beside or below them,
// the profile and the files.
func (p *Page) View(w *gg.Window) gg.View {
	if p.changed {
		p.changed = false
		w.QueueCommand(p.apply)
	}
	if p.profiles != nil {
		return p.profiles.View(w)
	}
	s, room := stage.New(w), kit.Room(w)
	cards := p.cards(s)
	left, right := room, room
	wide := room >= sideBySide && len(cards) > 0
	if wide {
		left = float32(int((room - 16) * .52))
		right = room - 16 - left
	}
	parts := []gg.View{p.choices(s, left)}
	if len(cards) > 0 {
		side := make([]gg.View, len(cards))
		for i, c := range cards {
			side[i] = c(right)
		}
		parts = append(parts, stage.Column(right, 16, side...))
	}
	content := stage.Column(room, 16, parts...)
	if wide {
		content = gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(16), Content: parts}))
	}
	return kit.PageScroll(w, "settings_scroll", content)
}

// choices are the controls of the prefs, width wide.
func (p *Page) choices(s *stage.Stage, width float32) gg.View {
	locales := i18n.GetAvailableLocales()
	var languages []stage.Option
	for _, code := range slices.Sorted(maps.Keys(locales)) {
		languages = append(languages, stage.Option{Value: code, Label: locales[code]})
	}
	var filters []stage.Option
	for _, f := range []client.AuditFilter{client.AuditAll, client.AuditNotable, client.AuditAttention} {
		filters = append(filters, stage.Option{Value: string(f), Label: i18n.T("audit_filter." + string(f))})
	}
	const control = 200
	picker := func(id, label, value string, options []stage.Option, pick func(string)) gg.View {
		return s.Picker(stage.Picker{ID: id, Label: label, Options: options, Values: []string{value}, Width: control,
			Pick: func(_ *gg.Window, vs []string) { pick(vs[0]); p.changed = true }})
	}
	language, activity := i18n.T("menu.language"), i18n.T("settings.dashboard_activity.title")
	inner := width - 2*stage.Pad
	views := []gg.View{
		gg.Column(s.Sheet(width, i18n.T("settings.section_appearance"), nil,
			s.Setting(width, stage.IconGlobe, language, i18n.T("gui.language_hint"),
				picker(LanguageID, language, p.prefs.Language, languages, func(v string) { p.prefs.Language = v }), control),
			stage.Inset(width, stage.Rest,
				stage.Column(inner, 2, s.Text(i18n.T("menu.theme"), s.Colors.Text, stage.SizeText, true), s.Paragraph(i18n.T("gui.theme_hint"), s.Muted, stage.SizeSmall, false, inner)),
				p.tiles(s, inner)))),
		gg.Column(s.Sheet(width, i18n.T("menu.dashboard"), nil,
			s.Setting(width, stage.IconLog, activity, i18n.T("settings.dashboard_activity.hint"),
				picker(ActivityID, activity, string(p.prefs.Activity), filters, func(v string) { p.prefs.Activity = client.AuditFilter(v) }), control))),
	}
	switch {
	case p.status == "":
	case p.failed:
		views = append(views, s.Banner(width, stage.ToneBad, stage.IconWarn, p.status, ""))
	default:
		views = append(views, stage.Row(width, 8, s.Icon(stage.IconCheck, 16, s.Good), s.Paragraph(p.status, s.Muted, stage.SizeSmall, false, width-24)))
	}
	return stage.Column(width, 16, views...)
}

// cards are the profile and the files, each to be drawn at a width.
func (p *Page) cards(s *stage.Stage) []func(float32) gg.View {
	var cards []func(float32) gg.View
	if p.env.Profiles != nil {
		cards = append(cards, func(width float32) gg.View { return p.profileCard(s, width) })
	}
	if p.env.ConfigFile != "" {
		cards = append(cards, func(width float32) gg.View {
			return gg.Column(s.Sheet(width, i18n.T("settings.section_files"), nil,
				p.path(s, ConfigCopyID, stage.IconFile, i18n.T("gui.config_file"), p.env.ConfigFile, width),
				p.path(s, LogCopyID, stage.IconLog, i18n.T("gui.log_file"), p.env.LogFile, width)))
		})
	}
	return cards
}

// profileCard names the running profile and the default one.
func (p *Page) profileCard(s *stage.Stage, width float32) gg.View {
	inner := width - 32
	title := i18n.T("settings.section_profiles")
	manage := s.Button(stage.Button{ID: ProfilesID, Label: i18n.T("settings.manage_profiles"), Kind: stage.Link, Do: p.openProfiles})
	ps, err := p.env.Profiles.List()
	if err != nil {
		return s.Panel(width, title, manage, s.Paragraph(i18n.T("profiles.save_failed", err), s.Bad, stage.SizeText, false, inner))
	}
	def := i18n.T("settings.profiles_no_default")
	var running *Profile
	for _, pr := range ps {
		if pr.Default {
			def = pr.Name
		}
		if pr.Running {
			running = &pr
		}
	}
	var active gg.View
	if running == nil {
		active = s.Paragraph(i18n.T("settings.profiles_running", i18n.T("settings.profiles_override")), s.Colors.Text, stage.SizeText, false, inner)
	} else {
		badge := i18n.T("profiles.col_running")
		room := inner - s.PillWidth(badge) - 36 - 3*12
		active = stage.Row(inner, 12,
			s.Tile(stage.IconData, 36, s.Accent, s.Selected),
			stage.Column(room, 2,
				s.Paragraph(running.Name, s.Colors.Text, stage.SizeText, true, room),
				s.Paragraph(running.where(), s.Muted, stage.SizeSmall, false, room)),
			stage.Gap(), s.Badge(badge, stage.ToneGood))
	}
	count := i18n.T("settings.profiles_count", len(ps)) + " · " + i18n.T("settings.profiles_default", def)
	return gg.Column(s.Sheet(width, title, manage, stage.Inset(width, 0, active), stage.ListLine(width, 44, s.Paragraph(count, s.Muted, stage.SizeSmall, false, inner))))
}

// path is a file with its place, to copy; "" is one that is off.
func (p *Page) path(s *stage.Stage, id, icon, label, path string, width float32) gg.View {
	const tile, button = 36, 32
	room := width - 2*stage.Pad - tile - button - 3*12
	short := i18n.T("settings.off")
	if path != "" {
		short = middle(s, path, room)
	}
	value := s.Text(short, s.Muted, stage.SizeSmall, false)
	if path != "" && short != path {
		value = s.Hint(id+"_full", path, value)
	}
	line := []gg.View{s.Tile(icon, tile, s.Accent, s.Selected), stage.Column(room, 2, s.Text(label, s.Colors.Text, stage.SizeText, true), value), stage.Gap()}
	if path == "" {
		return stage.ListLine(width, 64, line...)
	}
	copied := stage.IconCopy
	if p.copied == id {
		copied = stage.IconCheck
	}
	return stage.ListLine(width, 64, append(line,
		s.Button(stage.Button{ID: id, Label: i18n.T("settings.copy_path"), Kind: stage.Symbol, Icon: copied, Do: func(w *gg.Window) {
			w.SetClipboard(path)
			p.copied = id
		}}))...)
}

// middle cuts the middle of text to fit width: of a path, the start and the
// file name tell the most.
func middle(s *stage.Stage, text string, width float32) string {
	r := []rune(text)
	short := text
	for keep := len(r) - 1; keep > 1 && s.TextWidth(short, stage.SizeSmall, false) > width; keep-- {
		head := keep * 2 / 5
		short = string(r[:head]) + "…" + string(r[len(r)-(keep-head):])
	}
	return short
}

func (p *Page) openProfiles(*gg.Window) {
	p.profiles = newProfiles(p.env.Profiles, func(*gg.Window) { p.profiles = nil })
}

// errSaving wraps a store error for a dialog.
func errSaving(err error) error { return errors.New(i18n.T("profiles.save_failed", err)) }
