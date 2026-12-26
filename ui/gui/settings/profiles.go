// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package settings

import (
	"context"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the profile list's own controls.
const (
	ProfileListID = "profiles"
	BackID        = "profiles_back"
	DefaultID     = "profiles_default"
	NameID        = "profile_name"
	TypeID        = "profile_type"
	DSNID         = "profile_dsn"
	IdentityID    = "profile_identity"
	FingerprintID = "profile_fingerprint"
)

// Profile is a database profile.
type Profile struct {
	// Type is a database type, or "server" with the address as DSN.
	Name, Type, DSN string
	// Identity and Fingerprint are of a server.
	Identity, Fingerprint string
	Default, Running      bool
}

// ProfileStore reads and saves the profiles; the frontend validates nothing.
type ProfileStore struct {
	Types []string
	List  func() ([]Profile, error)
	// Put adds p, or replaces the profile old ("" adds), renaming it if the
	// names differ.
	Put    func(old string, p Profile) error
	Delete func(name string) error
	// SetDefault makes name the default profile; "" removes the default.
	SetDefault func(name string) error
}

// profiles is the profile list with a way back to the settings.
type profiles struct {
	list *crud.List[Profile]
	back func(*gg.Window)
}

func (s *profiles) View(w *gg.Window) gg.View {
	head := gg.Row(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, VAlign: gg.VAlignMiddle, Content: []gg.View{
		kit.Button(BackID, i18n.T("gui.back"), s.back),
		kit.Title(i18n.T("profiles.entity_plural")),
	}})
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: []gg.View{head, s.list.View(w)}})
}

func mark(on bool) string {
	if on {
		return "✓"
	}
	return ""
}

func newProfiles(s *ProfileStore, back func(*gg.Window)) *profiles {
	load := func(context.Context) ([]Profile, error) { return s.List() }
	list := crud.New(ProfileListID, i18n.T("profiles.entity_singular"), i18n.T("profiles.entity_plural"),
		func(p Profile) string { return p.Name }, load,
		table.Column[Profile]{ID: "name", Title: i18n.T("profiles.col_name"), Width: 200, Text: func(p Profile) string { return p.Name }},
		table.Column[Profile]{ID: "type", Title: i18n.T("profiles.col_type"), Text: func(p Profile) string { return p.Type }},
		table.Column[Profile]{ID: "default", Title: i18n.T("profiles.col_default"), Text: func(p Profile) string { return mark(p.Default) }},
		table.Column[Profile]{ID: "running", Title: i18n.T("profiles.col_running"), Text: func(p Profile) string { return mark(p.Running) }},
	)
	preset := "sqlite"
	if len(s.Types) > 0 {
		preset = s.Types[0]
	}
	list.Create(func() *crud.Editor {
		return editor(s, Profile{Type: preset}, "", i18n.T("crud.btn_create")+" · "+i18n.T("profiles.entity_singular"))
	}).
		Edit(func(p Profile) *crud.Editor { return editor(s, p, p.Name, i18n.T("crud.btn_edit")+" · "+p.Name) }).
		Duplicate(func(p Profile) *crud.Editor {
			title := i18n.T("crud.btn_duplicate") + " · " + p.Name
			p.Name += "-copy"
			p.Default, p.Running = false, false
			return editor(s, p, "", title)
		}).
		Delete(func(_ context.Context, ps []Profile) error {
			for _, p := range ps {
				if err := s.Delete(p.Name); err != nil {
					return err
				}
			}
			return nil
		}).
		Action(crud.Action[Profile]{ID: DefaultID, Label: i18n.T("profiles.toggle_default"), Do: func(w *gg.Window, ps []Profile) {
			name := ps[0].Name
			if ps[0].Default {
				name = ""
			}
			if err := s.SetDefault(name); err != nil {
				kit.Error(w, i18n.T("profiles.entity_plural"), errSaving(err))
			}
			list.Reload(w)
		}})
	return &profiles{list, back}
}

// editor edits p, saved as a new profile if old is "".
func editor(s *ProfileStore, p Profile, old, title string) *crud.Editor {
	types := make([]form.Option, len(s.Types))
	for i, t := range s.Types {
		types[i] = form.Option{Value: t, Label: t}
	}
	fields := []form.Field{
		form.NewText(NameID, i18n.T("profiles.name"), &p.Name).Required(),
		form.Note(func() string { return i18n.T("profiles.name_hint") }),
		form.NewSelect(TypeID, i18n.T("profiles.type"), &p.Type, func() []form.Option { return types }).Required(),
		form.NewText(DSNID, i18n.T("profiles.dsn"), &p.DSN).Required(),
		form.Note(func() string { return i18n.T("profiles.dsn_hint") }),
		form.NewText(IdentityID, i18n.T("profiles.identity"), &p.Identity),
		form.Note(func() string { return i18n.T("profiles.identity_hint") }),
		form.NewText(FingerprintID, i18n.T("profiles.fingerprint"), &p.Fingerprint),
		form.Note(func() string { return i18n.T("profiles.fingerprint_hint") }),
	}
	if p.Running {
		fields = append(fields, form.Note(func() string { return i18n.T("profiles.running_info") }))
	}
	return &crud.Editor{
		Title: title,
		Form:  form.New(fields...),
		Save: func(context.Context) error {
			if err := s.Put(old, Profile{Name: p.Name, Type: p.Type, DSN: p.DSN, Identity: p.Identity, Fingerprint: p.Fingerprint}); err != nil {
				return errSaving(err)
			}
			return nil
		},
	}
}
