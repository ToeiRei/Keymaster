// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
)

var choices = []ProfileChoice{{"default", "", "sqlite"}, {"event-2027", "Sommer-Fest für alle", "postgres"}}

func startPicker(t *testing.T) (*profilePicker, *kittest.Harness) {
	t.Helper()
	i18n.SetLang("en")
	p := newProfilePicker(choices)
	return p, kittest.New(t, p, appOptions(p.help, "", "")...)
}

func TestProfilePickerShowsNamesAndTypes(t *testing.T) {
	_, h := startPicker(t)
	screen := ansi.Strip(h.View())
	for _, want := range []string{"default               sqlite", "Sommer-Fest für alle  postgres", i18n.T("profile.pick")} {
		if !strings.Contains(screen, want) {
			t.Errorf("picker misses %q:\n%s", want, screen)
		}
	}
}

func TestProfilePickerChooses(t *testing.T) {
	p, h := startPicker(t)
	h.Press("down")
	h.Press("enter")
	if !h.Quit || p.chosen != "event-2027" {
		t.Fatalf("quit = %v, chosen = %q", h.Quit, p.chosen)
	}
}

func TestProfilePickerQuitsWithoutChoice(t *testing.T) {
	for _, k := range []string{"esc", "q", "ctrl+c"} {
		p, h := startPicker(t)
		h.Press(k)
		if !h.Quit || p.chosen != "" {
			t.Fatalf("%s: quit = %v, chosen = %q", k, h.Quit, p.chosen)
		}
	}
}

func TestHeaderShowsProfileAndDatabase(t *testing.T) {
	i18n.SetLang("en")
	for _, tt := range []struct{ profile, want string }{
		{"event-2027", "event-2027 · sqlite"},
		{"", "sqlite"},
	} {
		r := New(Options{Client: mock.NewClient(), Database: "sqlite", Profile: tt.profile})
		h := kittest.New(t, &r.header)
		top := strings.SplitN(ansi.Strip(h.View()), "\n", 2)[0]
		if !strings.HasSuffix(strings.TrimRight(top, " "), tt.want) {
			t.Errorf("header = %q, want it to end with %q", top, tt.want)
		}
	}
}
