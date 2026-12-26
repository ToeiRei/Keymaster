// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package profiles

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

// fake keeps profiles in memory, with the rules the real store applies.
type fake struct {
	profiles []Profile
}

func (f *fake) store() *Store {
	find := func(name string) int {
		return slices.IndexFunc(f.profiles, func(p Profile) bool { return p.Name == name })
	}
	return &Store{
		Types: []string{"sqlite", "postgres", "mysql"},
		List:  func() ([]Profile, error) { return slices.Clone(f.profiles), nil },
		Put: func(old string, p Profile) error {
			if p.Name == "" || p.DSN == "" {
				return errors.New("name and dsn required")
			}
			if i := find(old); i >= 0 {
				p.Default, p.Running = f.profiles[i].Default, f.profiles[i].Running
				f.profiles[i] = p
				return nil
			}
			f.profiles = append(f.profiles, p)
			return nil
		},
		Delete: func(name string) error {
			i := find(name)
			if f.profiles[i].Running {
				return errors.New("in use")
			}
			f.profiles = slices.Delete(f.profiles, i, i+1)
			return nil
		},
		SetDefault: func(name string) error {
			for i := range f.profiles {
				f.profiles[i].Default = f.profiles[i].Name == name
			}
			return nil
		},
	}
}

type home struct{}

func (*home) Render(*kit.Ctx, int, int) string { return "home" }

func start(t *testing.T) (*fake, *kittest.Harness, *layout.Router) {
	t.Helper()
	i18n.SetLang("en")
	f := &fake{[]Profile{{Name: "main", Type: "sqlite", DSN: "./main.db", Default: true, Running: true}, {Name: "test", Type: "postgres", DSN: "postgres://secret@x/db"}}}
	router := layout.NewRouter(&home{})
	router.Push(New(f.store()))
	h := kittest.New(t, router)
	h.Settle()
	return f, h, router
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func TestListShowsProfilesWithoutDSN(t *testing.T) {
	_, h, _ := start(t)
	s := screen(h)
	for _, want := range []string{"main", "sqlite", "test", "postgres", "✓"} {
		if !strings.Contains(s, want) {
			t.Errorf("list misses %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "secret") || strings.Contains(s, "main.db") {
		t.Errorf("list shows a DSN:\n%s", s)
	}
}

func TestCreateProfile(t *testing.T) {
	f, h, router := start(t)
	h.Press("a")
	h.Type("event")
	h.Press("tab")
	h.Type("Summer event")
	h.Press("tab") // type: sqlite, preset
	h.Press("tab")
	h.Type("./event.db")
	h.Press("ctrl+s")
	if router.Depth() != 2 {
		t.Fatalf("form still open:\n%s", screen(h))
	}
	if s := screen(h); !strings.Contains(s, "Summer event") {
		t.Errorf("list misses the friendly name:\n%s", s)
	}
	if i := slices.IndexFunc(f.profiles, func(p Profile) bool { return p.Name == "event" }); i < 0 || f.profiles[i] != (Profile{Name: "event", Label: "Summer event", Type: "sqlite", DSN: "./event.db"}) {
		t.Fatalf("profiles: %+v", f.profiles)
	}
}

func TestRunningProfileEditSaysNextStart(t *testing.T) {
	_, h, _ := start(t)
	h.Press("e")
	if !strings.Contains(screen(h), "next start") {
		t.Fatalf("no next-start note on the running profile:\n%s", screen(h))
	}
}

func TestToggleDefault(t *testing.T) {
	f, h, _ := start(t)
	h.Press("down")
	h.Press("*")
	if f.profiles[0].Default || !f.profiles[1].Default {
		t.Fatalf("default not moved: %+v", f.profiles)
	}
	h.Press("*")
	if f.profiles[1].Default {
		t.Fatalf("default not cleared: %+v", f.profiles)
	}
}

func TestDeletingTheRunningProfileFails(t *testing.T) {
	f, h, _ := start(t)
	h.Press("delete")
	h.Press("right")
	h.Press("enter")
	if len(f.profiles) != 2 || !strings.Contains(screen(h), "in use") {
		t.Fatalf("profiles %+v\n%s", f.profiles, screen(h))
	}
}
