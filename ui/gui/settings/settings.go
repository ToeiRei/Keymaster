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
	content := stage.Column(room, 24, parts...)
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
	picker := func(id, label, value string, options []stage.Option, pick func(string)) gg.View {
		return s.Picker(stage.Picker{ID: id, Label: label, Options: options, Values: []string{value}, Width: width,
			Pick: func(_ *gg.Window, vs []string) { pick(vs[0]); p.changed = true }})
	}
	views := []gg.View{
		s.Section(i18n.T("settings.section_appearance")),
		s.Labelled(i18n.T("menu.language"), picker(LanguageID, i18n.T("menu.language"), p.prefs.Language, languages,
			func(v string) { p.prefs.Language = v }), i18n.T("gui.language_hint"), "", width),
		s.Labelled(i18n.T("menu.theme"), p.tiles(s, width), i18n.T("gui.theme_hint"), "", width),
		gg.Row(stage.Bare(gg.ContainerCfg{Padding: gg.NewPadding(8, 0, 0, 0), Sizing: gg.FitFit, Content: []gg.View{s.Section(i18n.T("menu.dashboard"))}})),
		s.Labelled(i18n.T("settings.dashboard_activity.title"), picker(ActivityID, i18n.T("settings.dashboard_activity.title"), string(p.prefs.Activity), filters,
			func(v string) { p.prefs.Activity = client.AuditFilter(v) }), i18n.T("settings.dashboard_activity.hint"), "", width),
	}
	switch {
	case p.status == "":
	case p.failed:
		views = append(views, s.Banner(width, stage.ToneBad, stage.IconWarn, p.status, ""))
	default:
		views = append(views, s.Paragraph(p.status, s.Muted, stage.SizeSmall, false, width))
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
			inner := width - 32
			return s.Panel(width, i18n.T("settings.section_files"), nil, stage.Column(inner, 4,
				p.path(s, ConfigCopyID, i18n.T("gui.config_file"), p.env.ConfigFile, inner),
				s.Line(),
				p.path(s, LogCopyID, i18n.T("gui.log_file"), p.env.LogFile, inner)))
		})
	}
	return cards
}

// profileCard names the running profile and the default one.
func (p *Page) profileCard(s *stage.Stage, width float32) gg.View {
	inner := width - 32
	title := i18n.T("settings.section_profiles")
	manage := stage.Row(0, 0, kit.Button(ProfilesID, i18n.T("settings.manage_profiles"), p.openProfiles))
	ps, err := p.env.Profiles.List()
	if err != nil {
		return s.Panel(width, title, nil, s.Paragraph(i18n.T("profiles.save_failed", err), s.Bad, stage.SizeText, false, inner), manage)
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
		room := inner - s.TextWidth(badge, stage.SizeSmall, true) - 32
		active = stage.Row(inner, 8,
			stage.Column(room, 2,
				s.Paragraph(running.Name, s.Colors.Text, stage.SizeText, true, room),
				s.Paragraph(running.where(), s.Muted, stage.SizeSmall, false, room)),
			stage.Gap(), s.Badge(badge, stage.ToneGood))
	}
	count := i18n.T("settings.profiles_count", len(ps)) + " · " + i18n.T("settings.profiles_default", def)
	return s.Panel(width, title, nil, active, s.Paragraph(count, s.Muted, stage.SizeSmall, false, inner), manage)
}

// path is a file's path with a button to copy it; an empty one is off.
func (p *Page) path(s *stage.Stage, id, label, path string, width float32) gg.View {
	labelled := s.Text(label, s.Muted, stage.SizeText, false)
	// all but the label, the button and the space between
	room := width - s.TextWidth(label, stage.SizeText, false) - 32 - 2*8
	// the value has its own box, so that it never pushes the button out
	box := func(v gg.View) gg.View {
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, HAlign: gg.HAlignEnd, Clip: true, Content: []gg.View{v}}))
	}
	if path == "" {
		return stage.Row(width, 8, labelled, box(s.Text(i18n.T("settings.off"), s.Colors.Text, stage.SizeText, false)), stage.Cell(32, stage.Row(0, 0)))
	}
	short := middle(s, path, room)
	value := s.Text(short, s.Colors.Text, stage.SizeText, false)
	if short != path {
		value = s.Hint(id+"_full", path, value)
	}
	icon := stage.IconCopy
	if p.copied == id {
		icon = stage.IconCheck
	}
	return stage.Row(width, 8, labelled, box(value),
		s.Button(stage.Button{ID: id, Label: i18n.T("settings.copy_path"), Kind: stage.Symbol, Icon: icon, Do: func(w *gg.Window) {
			w.SetClipboard(path)
			p.copied = id
		}}))
}

// middle cuts the middle of text to fit width: of a path, the start and the
// file name tell the most.
func middle(s *stage.Stage, text string, width float32) string {
	r := []rune(text)
	short := text
	for keep := len(r) - 1; keep > 1 && s.TextWidth(short, stage.SizeText, false) > width; keep-- {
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
