// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package settings is the settings page: who uses it, language, theme, the
// pattern behind the pages, the dashboard activity, the database profiles and where Keymaster keeps its files.
// Every change applies and saves at once.
package settings

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/person"
)

// IDs of the page's controls. The tile of a theme is
// stage.ChoiceID(ThemeID, name), that of a pattern stage.ChoiceID(BackdropID,
// name) with "none" for none; the Copy IDs copy a file's path, the Show IDs
// show it in its folder.
const (
	LanguageID   = "settings_language"
	ThemeID      = "settings_theme"
	BackdropID   = "settings_backdrop"
	ActivityID   = "settings_activity"
	ProfilesID   = "settings_profiles"
	ConfigCopyID = "settings_config_copy"
	LogCopyID    = "settings_log_copy"
	ConfigShowID = "settings_config_show"
	LogShowID    = "settings_log_show"
)

// cardGap is between the cards of the page, which are under each other.
const cardGap = 24

// Prefs are the settings the GUI shows and saves.
type Prefs struct {
	Language string
	// Theme is a name from [kit.Themes]; "" follows the system.
	Theme    string
	Activity client.AuditFilter
	// Background is one of [stage.Backdrops], or [stage.Glyphs].
	Background string
	Person     person.Person
	// HiddenHints are the hints that were closed, separated by commas.
	HiddenHints string
	// Unlocked are the patterns that were found, separated by commas.
	Unlocked string
	// Sound lets the opening of the window sound.
	Sound bool
	// NarrowNav shows only the icons of the navigation.
	NarrowNav bool
	// OpenNav shows its names even in a window with little room for them.
	OpenNav bool
}

// Unlock picks the pattern name, which can be picked from now on.
func (p *Prefs) Unlock(name string) {
	p.Background = name
	if !slices.Contains(p.patterns(), name) {
		p.Unlocked = strings.TrimPrefix(p.Unlocked+","+name, ",")
	}
}

// patterns are those to pick from.
func (p Prefs) patterns() []string {
	names := slices.Clone(stage.Backdrops)
	if slices.Contains(strings.Split(p.Unlocked, ","), stage.Glyphs) {
		names = append(names, stage.Glyphs)
	}
	return names
}

// Hidden tells whether the hint name was closed.
func (p Prefs) Hidden(name string) bool {
	return slices.Contains(strings.Split(p.HiddenHints, ","), name)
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
	// told is set while the header tells that a change is saved
	told bool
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

// Prefs are the settings as they are now.
func (p *Page) Prefs() Prefs { return p.prefs }

// Change applies and saves what fn does to the settings, for changes that are
// made elsewhere. On an error the change stays for the session.
func (p *Page) Change(w *gg.Window, fn func(*Prefs)) error {
	fn(&p.prefs)
	return p.apply(w)
}

// Refresh loads an open profile list again.
func (p *Page) Refresh(w *gg.Window) {
	if p.profiles != nil {
		p.profiles.list.Reload(w)
	}
}

// CloseProfiles goes back from the list of the profiles to the settings.
func (p *Page) CloseProfiles() { p.profiles = nil }

// OpenProfiles shows the list of the profiles.
func (p *Page) OpenProfiles(w *gg.Window) {
	if p.env.Profiles != nil && p.profiles == nil {
		p.openProfiles(w)
	}
}

// apply shows the language and theme and saves the prefs; on failure they
// stay active for the session.
func (p *Page) apply(w *gg.Window) error {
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
	err := p.saveOrNot(saved)
	switch {
	case p.save == nil:
		p.status, p.failed = i18n.T("settings.applied_session"), false
	case err != nil:
		p.status, p.failed = i18n.T("settings.save_failed", err), true
	default:
		p.status, p.failed = i18n.T("settings.saved"), false
	}
	p.tell(w)
	if p.applied != nil {
		p.applied(w, saved)
	}
	return err
}

// toldFor is how long the header tells that a change is saved.
const toldFor = 2500 * time.Millisecond

// tell shows for a moment how a change went; an error stays in the page.
func (p *Page) tell(w *gg.Window) {
	const told = "settings_told"
	p.told = !p.failed
	w.AnimationRemove(told)
	if p.told {
		w.AnimationAdd(&gg.Animate{AnimID: told, Delay: toldFor, Callback: func(*gg.Animate, *gg.Window) { p.told = false }})
	}
}

// saved is what [Page.tell] shows, in the header.
func (p *Page) saved(w *gg.Window) []gg.View {
	to := float32(0)
	if p.told {
		to = 1
	}
	share := stage.Move(w, "settings_saved", to, stage.Swift)
	if share == 0 {
		return nil
	}
	s := stage.New(w)
	c := stage.Bare(gg.ContainerCfg{Sizing: gg.FitFit, Spacing: gg.SpacingPx(6), VAlign: gg.VAlignMiddle, A11YRole: gg.AccessRoleGroup, A11YCfg: gg.A11YCfg{A11YLabel: p.status},
		Content: []gg.View{s.Icon(stage.IconCheck, 16, s.Good), s.Text(p.status, s.Muted, stage.SizeSmall, false)}})
	stage.Fade(&c, share)
	return []gg.View{gg.Row(c)}
}

// saveOrNot saves prefs if the page has a way to.
func (p *Page) saveOrNot(prefs Prefs) error {
	if p.save == nil {
		return nil
	}
	return p.save(prefs)
}

// View is the open profile list, or the settings with the profile and the files
// below them.
func (p *Page) View(w *gg.Window) gg.View {
	if p.changed {
		p.changed = false
		// the page itself tells how it went
		w.QueueCommand(func(w *gg.Window) { _ = p.apply(w) })
	}
	if p.profiles != nil {
		return p.profiles.View(w)
	}
	s, width := stage.New(w), kit.Room(w)
	var parts []gg.View
	if p.failed {
		parts = append(parts, s.Banner(width, stage.ToneBad, stage.IconWarn, p.status, ""))
	}
	if st := person.Of(w); st != nil {
		parts = append(parts, p.personCard(s, st, width))
	}
	parts = append(parts, p.choices(s, width))
	for _, card := range p.cards(s) {
		parts = append(parts, card(width))
	}
	return kit.PageScroll(w, "settings_scroll", stage.Column(width, cardGap, parts...))
}

// personCard is the name and the picture of who uses Keymaster here.
func (p *Page) personCard(s *stage.Stage, st *person.Store, width float32) gg.View {
	const control = 240
	inner := width - 2*stage.Pad
	head := func(width float32, title, hint string) gg.View {
		return stage.Column(width, 2, s.Text(title, s.Colors.Text, stage.SizeText, true), s.Paragraph(hint, s.Muted, stage.SizeSmall, false, width))
	}
	const face = 56
	text := inner - face - 16
	var name gg.View
	if beside := text - control - 16; beside >= 160 {
		name = stage.Row(inner, 16, s.Avatar(st.Avatar(), face), head(beside, i18n.T("gui.person.name"), i18n.T("gui.person.name_hint")), st.NameField(s, control))
	} else {
		name = stage.Row(inner, 16, s.Avatar(st.Avatar(), face), stage.Column(text, 8, head(text, i18n.T("gui.person.name"), i18n.T("gui.person.name_hint")), st.NameField(s, text)))
	}
	return gg.Column(s.Sheet(width, i18n.T("gui.person.title"), nil,
		stage.Inset(width, 0, name),
		stage.Inset(width, stage.Rest, head(inner, i18n.T("gui.person.picture"), i18n.T("gui.person.picture_hint")), st.Pictures(s, inner))))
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
				p.tiles(s, inner)),
			stage.Inset(width, stage.Rest,
				stage.Column(inner, 2, s.Text(i18n.T("gui.backdrop"), s.Colors.Text, stage.SizeText, true), s.Paragraph(i18n.T("gui.backdrop_hint"), s.Muted, stage.SizeSmall, false, inner)),
				p.backdrops(s, inner)))),
		gg.Column(s.Sheet(width, i18n.T("menu.dashboard"), nil,
			s.Setting(width, stage.IconLog, activity, i18n.T("settings.dashboard_activity.hint"),
				picker(ActivityID, activity, string(p.prefs.Activity), filters, func(v string) { p.prefs.Activity = client.AuditFilter(v) }), control))),
	}
	return stage.Column(width, cardGap, views...)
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
				p.path(s, ConfigCopyID, ConfigShowID, stage.IconFile, i18n.T("gui.config_file"), p.env.ConfigFile, width),
				p.path(s, LogCopyID, LogShowID, stage.IconLog, i18n.T("gui.log_file"), p.env.LogFile, width)))
		})
	}
	return cards
}

// profileCard names the running profile and the default one.
func (p *Page) profileCard(s *stage.Stage, width float32) gg.View {
	inner := width - 32
	title := i18n.T("settings.section_profiles")
	manage := s.Button(stage.Button{ID: ProfilesID, Label: i18n.T("settings.manage_profiles"), Kind: stage.Link, Flush: true, Do: p.openProfiles})
	ps, err := p.env.Profiles.List()
	if err != nil {
		return s.Panel(width, title, manage, s.Paragraph(i18n.T("profiles.save_failed", err), s.Bad, stage.SizeText, false, inner))
	}
	def := i18n.T("settings.profiles_no_default")
	var running *Profile
	for _, pr := range ps {
		if pr.Default {
			def = pr.Shown()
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
				s.Paragraph(running.Shown(), s.Colors.Text, stage.SizeText, true, room),
				s.Paragraph(running.where(), s.Muted, stage.SizeSmall, false, room)),
			stage.Gap(), s.Badge(badge, stage.ToneGood))
	}
	count := i18n.T("settings.profiles_count", len(ps)) + " · " + i18n.T("settings.profiles_default", def)
	return gg.Column(s.Sheet(width, title, manage, stage.Inset(width, 0, active), stage.ListLine(width, 44, s.Paragraph(count, s.Muted, stage.SizeSmall, false, inner))))
}

// path is a file with its place, to copy and to show in its folder; "" is one that is off.
func (p *Page) path(s *stage.Stage, id, show, icon, label, path string, width float32) gg.View {
	const tile, button = 36, 32
	room := width - 2*stage.Pad - tile - button - 3*12
	if canReveal {
		room -= button + 4
	}
	short := i18n.T("gui.settings.off")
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
	var buttons []gg.View
	if canReveal {
		buttons = append(buttons, s.Button(stage.Button{ID: show, Label: i18n.T("gui.settings.show_file"), Kind: stage.Symbol, Icon: stage.IconFolder, Do: reveal(path)}))
	}
	buttons = append(buttons, s.Button(stage.Button{ID: id, Label: i18n.T("gui.settings.copy_path"), Kind: stage.Symbol, Icon: copied, Do: func(w *gg.Window) {
		w.SetClipboard(path)
		p.copied = id
	}}))
	return stage.ListLine(width, 64, append(line, stage.Row(0, 4, buttons...))...)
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
