// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package settings

import (
	"errors"
	"slices"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

type fake struct {
	profiles []Profile
}

func (f *fake) store() *ProfileStore {
	find := func(name string) int {
		return slices.IndexFunc(f.profiles, func(p Profile) bool { return p.Name == name })
	}
	return &ProfileStore{
		Types: []string{"sqlite", "postgres", "mysql"},
		List:  func() ([]Profile, error) { return slices.Clone(f.profiles), nil },
		Put: func(old string, p Profile) error {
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

func newFake() *fake {
	return &fake{[]Profile{{Name: "main", Type: "sqlite", DSN: "./main.db", Default: true, Running: true}, {Name: "test", Type: "postgres", DSN: "postgres://secret@x/db"}}}
}

func TestChangesApplyAndSave(t *testing.T) {
	var saved []Prefs
	var applied Prefs
	p := New(Prefs{Language: "en"}, func(p Prefs) error { saved = append(saved, p); return nil },
		func(_ *gg.Window, p Prefs) { applied = p }, Env{ConfigFile: "/etc/km.yaml"})
	w := kittest.Window(t, nil, withHeader(p))
	t.Cleanup(func() { i18n.SetLang("en") })
	w.TestRender(nil)
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	if p.prefs.Theme != kit.SystemTheme || p.prefs.Activity != client.AuditAll {
		t.Fatalf("defaults %+v", p.prefs)
	}

	p.prefs.Language, p.prefs.Activity, p.changed = "de", client.AuditNotable, true
	w.TestRender(nil)
	kittest.Pump(t, w, func() bool { return len(saved) == 1 })
	if want := (Prefs{Language: "de", Activity: client.AuditNotable}); saved[0] != want || applied != want {
		t.Fatalf("saved %+v, applied %+v, want %+v", saved[0], applied, want)
	}
	if i18n.GetLang() != "de" || !strings.Contains(kittest.Texts(w), "Gespeichert.") {
		t.Fatalf("language %s:\n%s", i18n.GetLang(), kittest.Texts(w))
	}
	// only for a moment
	kittest.Pump(t, w, func() bool { w.TestStep(toldFor); return !strings.Contains(kittest.Texts(w), "Gespeichert.") })
}

func TestUnsetLanguageShowsTheActiveOne(t *testing.T) {
	i18n.SetLang("de")
	t.Cleanup(func() { i18n.SetLang("en") })
	if p := New(Prefs{}, nil, nil, Env{}); p.prefs.Language != "de" {
		t.Fatalf("language %q", p.prefs.Language)
	}
}

func TestSaveFailureKeepsTheSession(t *testing.T) {
	p := New(Prefs{Language: "en"}, func(Prefs) error { return errors.New("read-only") }, nil, Env{})
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	p.prefs.Theme, p.changed = "light", true
	w.TestRender(nil)
	kittest.Pump(t, w, func() bool { return p.failed })
	if !strings.Contains(kittest.Texts(w), "read-only") {
		t.Fatal("no error shown")
	}
}

func TestProfiles(t *testing.T) {
	f := newFake()
	p := New(Prefs{Language: "en"}, nil, nil, Env{Profiles: f.store()})
	w := kittest.Window(t, nil, withHeader(p))
	w.TestRender(nil)
	s := kittest.Texts(w)
	for _, want := range []string{"Profiles: 2 · default: main", "sqlite, main.db", "Running"} {
		if !strings.Contains(s, want) {
			t.Fatalf("card misses %q:\n%s", want, s)
		}
	}
	kittest.Click(t, w, ProfilesID)
	w.TestRender(nil)
	l := p.profiles.list
	kittest.Pump(t, w, func() bool { return len(l.Table().Items()) == 2 })
	if s := kittest.Texts(w); strings.Contains(s, "secret") || strings.Contains(s, "main.db") {
		t.Fatalf("list shows a DSN:\n%s", s)
	}

	kittest.Click(t, w, ProfileListID+"_create")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, NameID) })
	kittest.Type(t, w, NameID, "event")
	kittest.Type(t, w, LabelID, "Summer event")
	kittest.Type(t, w, DSNID, "./event.db")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return len(l.Table().Items()) == 3 })
	if got := f.profiles[2]; got != (Profile{Name: "event", Label: "Summer event", Type: "sqlite", DSN: "./event.db"}) {
		t.Fatalf("created %+v", got)
	}

	l.Table().Select("test")
	w.TestRender(nil)
	kittest.Click(t, w, DefaultID)
	if f.profiles[0].Default || !f.profiles[1].Default {
		t.Fatalf("default not moved: %+v", f.profiles)
	}

	kittest.Click(t, w, BackID)
	w.TestRender(nil)
	if p.profiles != nil {
		t.Fatal("back does not return to the settings")
	}
}

// withHeader is the page as the window shows it, with its own header.
func withHeader(p *Page) func(*gg.Window) gg.View {
	return func(w *gg.Window) gg.View {
		body := p.View(w)
		head := p.Header(w)
		if head == nil {
			head = stage.Row(0, 0, p.Actions(w)...)
		}
		return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Content: []gg.View{head, body}})
	}
}

func TestPicksThemeAndCopiesPaths(t *testing.T) {
	var saved []Prefs
	p := New(Prefs{Language: "en"}, func(p Prefs) error { saved = append(saved, p); return nil }, nil,
		Env{ConfigFile: "/home/demo/.config/keymaster/keymaster.yaml"})
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	kittest.Click(t, w, ConfigCopyID)
	w.TestRender(nil)
	if p.copied != ConfigCopyID {
		t.Fatal("path not copied")
	}
	if kittest.Shown(w, LogCopyID) || !strings.Contains(kittest.Texts(w), "off") {
		t.Fatal("no log, but it can be copied")
	}
	kittest.Click(t, w, stage.ChoiceID(ThemeID, kit.DarkTheme))
	kittest.Pump(t, w, func() bool { return len(saved) == 1 })
	if saved[0].Theme != kit.DarkTheme {
		t.Fatalf("saved %+v", saved[0])
	}
}
