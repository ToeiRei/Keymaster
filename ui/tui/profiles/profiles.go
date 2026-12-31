// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package profiles is the page for the database profiles: add, change,
// delete and pick the default. Changes are saved at once and apply at the
// next start.
package profiles

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
)

// Profile is a database profile; Running marks the one Keymaster runs on.
type Profile struct {
	// Type is a database type, or "server" with the address as DSN.
	Name, Type, DSN string
	// Label is a friendly name to show, "" to show Name.
	Label string
	// Identity and Fingerprint are of a server.
	Identity, Fingerprint string
	Default, Running      bool
}

// Store reads and saves the profiles; the frontend validates and persists.
type Store struct {
	// Types are the database types a profile can use, and "server".
	Types []string
	List  func() ([]Profile, error)
	// Put adds p, or replaces the profile old ("" adds), renaming it if the
	// names differ.
	Put    func(old string, p Profile) error
	Delete func(name string) error
	// SetDefault makes name the default profile; "" removes the default.
	SetDefault func(name string) error
}

type data struct {
	Name        string `form:"name"`
	Label       string `form:"label"`
	Type        string `form:"type"`
	DSN         string `form:"dsn"`
	Identity    string `form:"identity"`
	Fingerprint string `form:"fingerprint"`
}

// New is the profile list.
func New(s *Store) *crud.List[Profile, string] {
	list := func(context.Context) ([]Profile, error) { return s.List() }
	put := func(old string, d data) (Profile, error) {
		p := Profile{Name: d.Name, Label: d.Label, Type: d.Type, DSN: d.DSN, Identity: d.Identity, Fingerprint: d.Fingerprint}
		return p, s.Put(old, p)
	}
	rows := func() []form.Part {
		return []form.Part{
			form.NewText("name", i18n.Text("profiles.name")).Hint(i18n.Text("profiles.name_hint")),
			form.NewText("label", i18n.Text("profiles.label")).Hint(i18n.Text("profiles.label_hint")),
			form.NewRadio("type", i18n.Text("profiles.type"), s.Types, func(t string) string { return t }),
			form.NewText("dsn", i18n.Text("profiles.dsn")).Hint(i18n.Text("profiles.dsn_hint")),
			form.NewText("identity", i18n.Text("profiles.identity")).Hint(i18n.Text("profiles.identity_hint")),
			form.NewText("fingerprint", i18n.Text("profiles.fingerprint")).Hint(i18n.Text("profiles.fingerprint_hint")),
		}
	}
	toData := func(p Profile) data { return data{p.Name, p.Label, p.Type, p.DSN, p.Identity, p.Fingerprint} }
	preset := data{Type: "sqlite"}
	if len(s.Types) > 0 {
		preset.Type = s.Types[0]
	}
	return crud.New(i18n.Text("profiles.entity_singular"), i18n.Text("profiles.entity_plural"),
		func(p Profile) string { return p.Name }, list).
		Columns(
			widget.TextColumn(i18n.Text("profiles.col_name"), widget.AutoWidth(), func(p Profile) string { return p.Name }),
			widget.TextColumn(i18n.Text("profiles.col_label"), widget.AutoWidth(), func(p Profile) string { return p.Label }),
			widget.TextColumn(i18n.Text("profiles.col_type"), widget.AutoWidth(), func(p Profile) string { return p.Type }),
			mark(i18n.Text("profiles.col_default"), func(p Profile) bool { return p.Default }),
			mark(i18n.Text("profiles.col_running"), func(p Profile) bool { return p.Running }),
		).
		Create(crud.CreateForm(rows, func(_ context.Context, d data) (Profile, error) { return put("", d) }).
			Preset(func() data { return preset }).
			Duplicate(func(p Profile) data { d := toData(p); d.Name, d.Label = d.Name+"-copy", ""; return d })).
		Update(crud.UpdateForm(rows, toData, func(_ context.Context, name string, d data) (Profile, error) { return put(name, d) }).
			Info(func(p Profile) []form.Part {
				if !p.Running {
					return nil
				}
				return []form.Part{form.NewLabel(i18n.Text("profiles.running_info"))}
			})).
		Delete(func(_ context.Context, name string) error { return s.Delete(name) }).
		Actions(crud.One(i18n.Text("profiles.toggle_default"), key.NewBinding(key.WithKeys("*"), key.WithHelp("*", i18n.T("profiles.toggle_default"))), func(c *kit.Ctx, p Profile) tea.Cmd {
			name := p.Name
			if p.Default {
				name = ""
			}
			if err := s.SetDefault(name); err != nil {
				message.Open(c, message.Error, i18n.WrapError(err, "profiles.save_failed"), nil)
				return nil
			}
			return crud.Reload(c)
		})).
		ReloadAfterChange()
}

// mark is a column with a check mark where on holds.
func mark(title fmt.Stringer, on func(Profile) bool) widget.Column[Profile] {
	return widget.TextColumn(title, layout.Fit(), func(p Profile) string {
		if on(p) {
			return "✓"
		}
		return ""
	})
}
