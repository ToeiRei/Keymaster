// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package settings

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/profiles"
)

func store() *profiles.Store {
	return &profiles.Store{
		Types: []string{"sqlite"},
		List: func() ([]profiles.Profile, error) {
			return []profiles.Profile{{Name: "main", Type: "sqlite", DSN: "./secret.db", Default: true}, {Name: "event", Type: "postgres", DSN: "x", Running: true}}, nil
		},
	}
}

func start(t *testing.T, save func(Prefs) error, env Env) (*kittest.Harness, *layout.Router) {
	t.Helper()
	i18n.SetLang("en")
	router := layout.NewRouter(New(theme.Builtin()[0], client.AuditNotable, save, env))
	h := kittest.New(t, router)
	h.Send(tea.WindowSizeMsg{Width: 100, Height: 40})
	return h, router
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func TestSettingsShowSectionsProfilesAndFiles(t *testing.T) {
	h, _ := start(t, nil, Env{store(), "/home/u/.config/keymaster/keymaster.yaml", ""})
	s := screen(h)
	for _, want := range []string{
		i18n.T("settings.section_appearance"), i18n.T("settings.section_dashboard"),
		i18n.T("settings.section_profiles"), i18n.T("settings.section_files"),
		"Profiles: 2", "default: main", "running: event (postgres)",
		"/home/u/.config/keymaster/keymaster.yaml", i18n.T("settings.log_off"),
		i18n.T("settings.manage_profiles"),
	} {
		if !strings.Contains(s, want) {
			t.Errorf("settings miss %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "secret") {
		t.Errorf("settings show a DSN:\n%s", s)
	}
}

func TestSettingsHideWhatTheyAreNotGiven(t *testing.T) {
	h, _ := start(t, nil, Env{})
	s := screen(h)
	for _, hidden := range []string{i18n.T("settings.section_profiles"), i18n.T("settings.section_files")} {
		if strings.Contains(s, hidden) {
			t.Errorf("settings show %q:\n%s", hidden, s)
		}
	}
}

func TestSaveFeedback(t *testing.T) {
	var saved Prefs
	h, _ := start(t, func(p Prefs) error { saved = p; return nil }, Env{ConfigFile: "/x/keymaster.yaml"})
	h.Press("tab") // theme
	h.Press("right")
	if saved.Theme == theme.Builtin()[0].Name || !strings.Contains(screen(h), "Saved to /x/keymaster.yaml") {
		t.Fatalf("saved %+v\n%s", saved, screen(h))
	}

	h, _ = start(t, func(Prefs) error { return errors.New("disk full") }, Env{ConfigFile: "/x/keymaster.yaml"})
	h.Press("tab")
	h.Press("right")
	if s := screen(h); !strings.Contains(s, "disk full") || h.App.Layers() != 0 {
		t.Fatalf("error not shown on the page (layers %d):\n%s", h.App.Layers(), s)
	}
}

func TestManageProfilesOpensTheList(t *testing.T) {
	h, router := start(t, nil, Env{Profiles: store()})
	for range 3 { // language, theme, activity, then the button
		h.Press("tab")
	}
	h.Press("enter")
	if router.Depth() != 2 || h.App.Title() != i18n.T("profiles.entity_plural") {
		t.Fatalf("depth %d, title %q\n%s", router.Depth(), h.App.Title(), screen(h))
	}
}

func TestTabWalksThroughTheBoxes(t *testing.T) {
	h, router := start(t, nil, Env{Profiles: store(), ConfigFile: "/x/keymaster.yaml"})
	opens := func(want string) {
		t.Helper()
		h.Press("enter")
		if h.App.Layers() != 1 || !strings.Contains(screen(h), want) {
			t.Fatalf("enter did not open %q (layers %d):\n%s", want, h.App.Layers(), screen(h))
		}
		h.Press("esc")
	}
	h.Press("tab")
	h.Press("tab") // into the dashboard box
	opens(i18n.T("audit_filter.attention"))
	h.Press("tab")
	h.Press("tab") // past the profiles box and the files box, around to the top
	opens("Deutsch")
	h.Press("shift+tab") // around to the profiles button
	h.Press("enter")
	if router.Depth() != 2 {
		t.Fatalf("shift+tab did not reach the profiles button:\n%s", screen(h))
	}
}
