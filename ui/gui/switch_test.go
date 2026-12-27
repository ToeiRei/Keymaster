// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests changing the database, the menu of the person and related
// settings in the app window.

package gui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/svg"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/person"
	"github.com/toeirei/keymaster/v2/ui/gui/settings"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// profileWindow has the profiles one, which is open, two and broken.
func profileWindow(t *testing.T) (w *gg.Window, two client.Client) {
	t.Helper()
	// with records, as an empty database opens the setup over everything
	one := testui.NewClient()
	testui.AccessFixture(t, one)
	other := testui.NewClient()
	testui.AccessFixture(t, other)
	two = other
	a := newApp(Options{Client: one, Database: "sqlite", Profile: "one",
		Profiles: &ProfileStore{List: func() ([]Profile, error) {
			return []Profile{{Name: "one", Type: "sqlite"}, {Name: "two", Label: "Summer event", Type: "postgres"}, {Name: "broken", Type: "mysql"}}, nil
		}},
		Open: func(name string) (Opened, error) {
			if name == "broken" {
				return Opened{}, errors.New("no route")
			}
			return Opened{two, "postgres", name}, nil
		}})
	i18n.SetLang("en")
	t.Cleanup(kit.Wait)
	w = gg.NewTestWindow(t, gg.WindowCfg{State: a, Width: 1100, Height: 720, OnInit: func(w *gg.Window) {
		w.SetSvgParser(svg.New())
		w.SetView(mainView)
		stage.Still(w, true)
		stage.WatchKeys(w)
	}})
	w.TestRender(nil)
	return w, two
}

func TestTheDatabaseIsSwitched(t *testing.T) {
	w, two := profileWindow(t)
	a := gg.State[app](w)
	a.show(w, "tags")
	w.TestRender(nil)
	before := a.pages["tags"]
	kittest.Menu(t, w, NavPersonID, NavDatabaseID+"_two")
	kittest.Pump(t, w, func() bool { return a.opts.Profile == "two" })
	w.TestRender(nil)
	if s := kittest.Texts(w); !strings.Contains(s, "Summer event") || a.title != "Keymaster · Summer event" {
		t.Errorf("not by its friendly name, title %q:\n%s", a.title, s)
	}
	if a.opts.Client != two || a.opts.Database != "postgres" || a.page != "tags" || a.pages["tags"] == before {
		t.Errorf("after the switch: %s, %s, page %s", a.opts.Profile, a.opts.Database, a.page)
	}
}

// A flow and a dialog go on with the database they were opened on, so the
// window names that one until they are closed.
func TestTheDatabaseWaitsForWhatIsInFront(t *testing.T) {
	w, two := profileWindow(t)
	a := gg.State[app](w)
	one := a.opts.Client
	a.show(w, "verify")
	w.TestRender(nil)
	a.change(w, "two")
	kittest.Pump(t, w, func() bool { return a.opened != nil })
	w.TestRender(nil)
	if a.opts.Client != one || a.title != "Keymaster · one" {
		t.Fatalf("title %q while a flow works on one", a.title)
	}
	kit.Uncover(w)
	kit.Message(w, "A", "dialog")
	w.TestRender(nil)
	if a.opts.Client != one {
		t.Fatal("changed behind a dialog")
	}
	w.DialogDismiss()
	w.TestRender(nil)
	if a.opts.Client != two || a.title != "Keymaster · Summer event" || a.opening != "" {
		t.Fatalf("title %q, still opening %q", a.title, a.opening)
	}
}

func TestADatabaseThatDoesNotOpenChangesNothing(t *testing.T) {
	w, _ := profileWindow(t)
	a := gg.State[app](w)
	before := a.opts.Client
	kittest.Menu(t, w, NavPersonID, NavDatabaseID+"_broken")
	kittest.Pump(t, w, w.DialogIsVisible)
	if a.opts.Client != before || a.opts.Profile != "one" || a.opening != "" {
		t.Errorf("changed to %s", a.opts.Profile)
	}
}

func TestThePersonLeadsToTheSettings(t *testing.T) {
	w, _ := profileWindow(t)
	kittest.Menu(t, w, NavPersonID, navItemID("settings"))
	w.TestRender(nil)
	if a := gg.State[app](w); a.page != "settings" || !kittest.Shown(w, person.NameID) {
		t.Errorf("page %s", a.page)
	}
	kittest.Click(t, w, stage.ChoiceID(person.PictureID, "night"))
	if got := gg.State[app](w).opts.Prefs.Person.Picture; got != "night" {
		t.Errorf("picture %q", got)
	}
}

func TestAClosedHintStaysClosed(t *testing.T) {
	w, _ := profileWindow(t)
	a := gg.State[app](w)
	a.show(w, "rules")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, tags.IntroCloseID) })
	kittest.Click(t, w, tags.IntroCloseID)
	w.TestRender(nil)
	if kittest.Shown(w, tags.IntroCloseID) || !a.opts.Prefs.Hidden("rules_intro") {
		t.Errorf("hidden: %q", a.opts.Prefs.HiddenHints)
	}
}

// Every pattern is drawn behind the page and what covers it.
func TestBackdropsAreBehindThePages(t *testing.T) {
	w, _ := profileWindow(t)
	a := gg.State[app](w)
	for _, name := range stage.Backdrops {
		a.opts.Prefs.Background = name
		w.InvalidateLayout()
		w.TestRender(nil)
		if stage.BackdropOf(w) != name || len(w.TestDuplicateIDs()) > 0 {
			t.Errorf("%q: shows %q, duplicates %v", name, stage.BackdropOf(w), w.TestDuplicateIDs())
		}
	}
	a.show(w, "verify")
	w.TestRender(nil)
	if kit.Covered(w) == nil {
		t.Fatal("nothing covers the window")
	}
	if !slices.Contains(stage.Backdrops, stage.BackdropOf(w)) {
		t.Error("no pattern")
	}
}

// The settings and the help are in the menu with the databases, not in the
// list of the pages, and lead back from the list of the profiles.
func TestTheMenuOfThePerson(t *testing.T) {
	w, _ := profileWindow(t)
	a := gg.State[app](w)
	kittest.Click(t, w, NavPersonID)
	w.TestRender(nil)
	for _, id := range []string{NavDatabaseID + "_one", NavDatabaseID + "_two", NavDatabaseID + "_manage", navItemID("settings"), navItemID("help")} {
		if !kittest.Shown(w, id) {
			t.Errorf("no %s", id)
		}
	}
	user := a.person.User()
	if s := kittest.Texts(w); !strings.Contains(s, user[strings.LastIndex(user, `\`)+1:]) || !strings.Contains(s, "one · SQLite") {
		t.Errorf("who and where is missing:\n%s", s)
	}
	kittest.Click(t, w, NavDatabaseID+"_manage")
	w.TestRender(nil)
	if a.page != "settings" || !kittest.Shown(w, settings.BackID) {
		t.Fatalf("no profiles on %s", a.page)
	}
	kittest.Menu(t, w, NavPersonID, navItemID("settings"))
	if kittest.Shown(w, settings.BackID) {
		t.Error("the settings show the profiles still")
	}
	kittest.Menu(t, w, NavPersonID, navItemID("help"))
	if s := kittest.Texts(w); a.page != "help" || !strings.Contains(s, "Help") {
		t.Errorf("page %s:\n%s", a.page, s)
	}
}

// The window goes by the new name of the profile in use at once.
func TestTheProfileInUseIsRenamed(t *testing.T) {
	w, _ := profileWindow(t)
	a := gg.State[app](w)
	a.opts.Profiles.List = func() ([]Profile, error) {
		return []Profile{{Name: "office", Type: "sqlite", Running: true}, {Name: "two", Type: "postgres"}}, nil
	}
	w.InvalidateLayout()
	w.TestRender(nil)
	if s := kittest.Texts(w); a.opts.Profile != "office" || a.title != "Keymaster · office" || !strings.Contains(s, "office") {
		t.Errorf("profile %q, title %q:\n%s", a.opts.Profile, a.title, s)
	}
}
