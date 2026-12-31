// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package settings

import (
	"cmp"
	"context"
	"path/filepath"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the profile list's own controls.
const (
	ProfileListID = "profiles"
	BackID        = "profiles_back"
	DefaultID     = "profiles_default"
	NameID        = "profile_name"
	LabelID       = "profile_label"
	TypeID        = "profile_type"
	DSNID         = "profile_dsn"
	IdentityID    = "profile_identity"
	FingerprintID = "profile_fingerprint"
)

// serverType is the type of a profile that uses a server.
const serverType = "server"

// Profile is a database profile.
type Profile struct {
	// Type is a database type, or "server" with the address as DSN.
	Name, Type, DSN string
	// Label is a friendly name, "" to go by Name.
	Label string
	// Identity and Fingerprint are of a server.
	Identity, Fingerprint string
	Default, Running      bool
}

// Shown is the name to show.
func (p Profile) Shown() string { return cmp.Or(p.Label, p.Name) }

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

// where is the profile's type and, for SQLite, the name of its file; other
// DSNs may hold a password.
func (p Profile) where() string {
	if p.Type != "sqlite" {
		return p.Type
	}
	file, _, _ := strings.Cut(strings.TrimPrefix(p.DSN, "file:"), "?")
	if file == "" || file == ":memory:" {
		return p.Type
	}
	return p.Type + ", " + filepath.Base(file)
}

// profiles is the profile list with a way back to the settings.
type profiles struct {
	list *crud.List[Profile]
	back func(*gg.Window)
}

func (s *profiles) View(w *gg.Window) gg.View { return s.list.View(w) }

// Header is, for the profile list, its title between the way back and its
// buttons; nil for the settings.
func (p *Page) Header(w *gg.Window) gg.View {
	if p.profiles == nil {
		return nil
	}
	views := []gg.View{
		kit.Button(BackID, i18n.T("gui.back"), p.profiles.back, kit.Icon(stage.IconLeft)),
		kit.Title(i18n.T("profiles.entity_plural")),
		stage.Gap(),
	}
	views = append(views, p.profiles.list.Actions(w)...)
	return gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, MinHeight: 32, Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: views}))
}

// Actions are the buttons of the profile list; the settings tell there that a
// change is saved.
func (p *Page) Actions(w *gg.Window) []gg.View {
	if p.profiles == nil {
		return p.saved(w)
	}
	return p.profiles.list.Actions(w)
}

// Command does what a shortcut asks of the open profile list.
func (p *Page) Command(w *gg.Window, c kit.Command) bool {
	return p.profiles != nil && p.profiles.list.Command(w, c)
}

func newProfiles(s *ProfileStore, back func(*gg.Window)) *profiles {
	load := func(context.Context) ([]Profile, error) { return s.List() }
	badge := func(on bool, id string) string {
		if on {
			return i18n.T(id)
		}
		return ""
	}
	pill := func(tone kit.Tone) func(Profile) table.Look {
		return func(Profile) table.Look { return table.Look{Tone: tone, Pill: true} }
	}
	list := crud.New(ProfileListID, i18n.T("profiles.entity_singular"), i18n.T("profiles.entity_plural"),
		func(p Profile) string { return p.Name }, load,
		table.Column[Profile]{ID: "label", Title: i18n.T("profiles.col_label"), Width: 150, Fill: true, Text: Profile.Shown},
		table.Column[Profile]{ID: "name", Title: i18n.T("profiles.col_name"), Width: 130, Rank: 1, Text: func(p Profile) string { return p.Name }},
		table.Column[Profile]{ID: "type", Title: i18n.T("profiles.col_type"), Width: 110, Rank: 1, Text: func(p Profile) string { return p.Type }},
		table.Column[Profile]{ID: "default", Title: i18n.T("profiles.col_default"), Width: 100, Text: func(p Profile) string { return badge(p.Default, "profiles.col_default") }, Look: pill(kit.ToneMuted)},
		table.Column[Profile]{ID: "running", Title: i18n.T("profiles.col_running"), Width: 100, Text: func(p Profile) string { return badge(p.Running, "profiles.col_running") }, Look: pill(kit.ToneGood)},
	).Headed().CreateLabel(i18n.T("gui.profiles.add"))
	preset := "sqlite"
	if len(s.Types) > 0 {
		preset = s.Types[0]
	}
	list.Create(func() *crud.Editor {
		return editor(s, Profile{Type: preset}, "", i18n.T("crud.btn_create")+" · "+i18n.T("profiles.entity_singular"))
	}).
		Edit(func(p Profile) *crud.Editor { return editor(s, p, p.Name, i18n.T("crud.btn_edit")+" · "+p.Shown()) }).
		Duplicate(func(p Profile) *crud.Editor {
			title := i18n.T("crud.btn_duplicate") + " · " + p.Shown()
			p.Name, p.Label = p.Name+"-copy", ""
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
		Action(crud.Action[Profile]{ID: DefaultID, Label: i18n.T("profiles.toggle_default"), Icon: stage.IconCheck, Main: true, Key: kit.Default, Do: func(w *gg.Window, ps []Profile) {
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
	dsn := form.NewText(DSNID, i18n.T("profiles.dsn"), &p.DSN).Required()
	server := []form.Field{
		form.NewText(IdentityID, i18n.T("profiles.identity"), &p.Identity).Mono().Hint(i18n.T("gui.profiles.identity")),
		form.NewText(FingerprintID, i18n.T("profiles.fingerprint"), &p.Fingerprint).Mono().Hint(i18n.T("gui.profiles.fingerprint")),
	}
	fields := []form.Field{
		form.NewText(NameID, i18n.T("profiles.name"), &p.Name).Hint(i18n.T("profiles.name_hint")).Required(),
		form.NewText(LabelID, i18n.T("profiles.label"), &p.Label).Hint(i18n.T("profiles.label_hint")),
		form.NewSelect(TypeID, i18n.T("profiles.type"), &p.Type, func() []form.Option { return types }).Required(),
		form.Group(func() []form.Field {
			if p.Type == serverType {
				return append([]form.Field{dsn.Hint(i18n.T("gui.profiles.dsn_server"))}, server...)
			}
			return []form.Field{dsn.Hint(i18n.T("gui.profiles.dsn_file"))}
		}),
	}
	if p.Running {
		fields = append(fields, form.Note(func() string { return i18n.T("profiles.running_info") }))
	}
	return &crud.Editor{
		Title: title,
		Form:  form.New(fields...),
		Save: func(context.Context) error {
			if p.Type != serverType {
				p.Identity, p.Fingerprint = "", ""
			}
			if err := s.Put(old, Profile{Name: p.Name, Label: p.Label, Type: p.Type, DSN: p.DSN, Identity: p.Identity, Fingerprint: p.Fingerprint}); err != nil {
				return errSaving(err)
			}
			return nil
		},
	}
}
