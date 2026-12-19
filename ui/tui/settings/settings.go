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
	// appearance and dashboard hold the prefs between them
	appearance, dashboard *form.Form[Prefs]
	boxes                 []*box
	active                int
	save                  func(Prefs) error
	env                   Env
	status                status
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

// [Page] implements [kit.FocusSetter]
var _ kit.FocusSetter = (*Page)(nil)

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
	initial := Prefs{i18n.GetLang(), current.Name, activity}
	p.appearance = form.New[Prefs](
		form.NewSelect("language", i18n.Text("menu.language"), slices.Sorted(maps.Keys(locales)), func(code string) string { return locales[code] }).
			Hint(i18n.Text("settings.language_hint")),
		form.NewChoice("theme", i18n.Text("menu.theme"), names, nil).
			Hint(i18n.Text("settings.theme_hint")),
	).SetInitial(initial).Compact().OnChange(p.apply).OnEdge(p.edge)
	p.dashboard = form.New[Prefs](
		form.NewSelect("activity", i18n.Text("settings.dashboard_activity.title"),
			[]client.AuditFilter{client.AuditAll, client.AuditNotable, client.AuditAttention},
			func(f client.AuditFilter) string { return i18n.T("audit_filter." + string(f)) }).
			Hint(i18n.Text("settings.dashboard_activity.hint")),
	).SetInitial(initial).Compact().OnChange(p.apply).OnEdge(p.edge)
	p.boxes = []*box{
		newBox(i18n.Text("settings.section_appearance"), p.appearance, true),
		newBox(i18n.Text("settings.section_dashboard"), p.dashboard, true),
	}
	if env.Profiles != nil {
		f := form.New[struct{}](
			form.NewLabel(text(p.profileSummary)),
			form.Row(form.NewButton(i18n.Text("settings.manage_profiles"), p.manageProfiles)).Left(),
		).Compact().OnEdge(p.edge)
		p.boxes = append(p.boxes, newBox(i18n.Text("settings.section_profiles"), f, true))
	}
	if env.ConfigFile != "" {
		f := form.New[struct{}](
			form.NewLabel(i18n.Text("settings.config_file", env.ConfigFile)),
			form.NewLabel(text(p.logFile)),
		).Compact()
		p.boxes = append(p.boxes, newBox(i18n.Text("settings.section_files"), f, false))
	}
	return p
}

// apply shows the theme and saves the settings; on failure they stay
// active for the session.
func (p *Page) apply(c *kit.Ctx) tea.Cmd {
	look, err := p.appearance.Get()
	dash, dashErr := p.dashboard.Get()
	if err == nil {
		err = dashErr
	}
	data := Prefs{look.Language, look.Theme, dash.Activity}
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

// edge moves focus from the end of one box to the next one with keys, or
// from its start to the previous one, wrapping around.
func (p *Page) edge(_ *kit.Ctx, a form.Action) tea.Cmd {
	step := 1
	if a == form.Prev {
		step = -1
	}
	for i := 1; i <= len(p.boxes); i++ {
		j := ((p.active+step*i)%len(p.boxes) + len(p.boxes)) % len(p.boxes)
		if b := p.boxes[j]; b.keys {
			p.active = j
			if step > 0 {
				b.form.FocusFirst()
			} else {
				b.form.FocusLast()
			}
			return nil
		}
	}
	return nil
}

func (p *Page) Title() string { return i18n.T("menu.settings") }

func (p *Page) Children() []kit.Component {
	cs := make([]kit.Component, len(p.boxes))
	for i, b := range p.boxes {
		cs[i] = b
	}
	return cs
}

func (p *Page) FocusedChild() kit.Component { return p.boxes[p.active] }

// FocusChild focuses the box clicked, if it has anything to focus.
func (p *Page) FocusChild(child kit.Component) bool {
	for i, b := range p.boxes {
		if kit.Component(b) == child && b.keys {
			p.active = i
			return true
		}
	}
	return false
}

// Render stacks the boxes top left, all as wide as the widest needs, with
// the intro above them and the outcome of the last save below.
func (p *Page) Render(c *kit.Ctx, w, h int) string {
	bw := 0
	for _, b := range p.boxes {
		bw = max(bw, b.naturalWidth(c, w))
	}
	bw = min(bw, w)
	lines := []string{c.Theme().Muted.Width(w).Render(i18n.T("settings.intro"))}
	y := len(strings.Split(lines[0], "\n"))
	for _, b := range p.boxes {
		bh := lipgloss.Height(c.Render(b, bw, h)) // natural height
		if y+bh > h {
			break
		}
		lines = append(lines, c.RenderAt(b, 0, y, bw, bh))
		y += bh
	}
	if p.status.text != nil && y+2 <= h {
		st := c.Theme().Muted
		if p.status.err {
			st = c.Theme().Error
		}
		lines = append(lines, "", st.Width(w).Render(p.status.text.String()))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
