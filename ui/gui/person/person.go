// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package person is who uses Keymaster here: a name and a picture, only for
// the eyes of this user. Both stay on this computer, beside the settings.
package person

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the controls. The button of a picture is stage.ChoiceID(PictureID,
// name), with "initials" for none.
const (
	NameID    = "person_name"
	PictureID = "person_picture"
	OwnID     = "person_own"
)

const initials = "initials"

// mostName is how many characters of a name are kept.
const mostName = 60

// Person is what is saved.
type Person struct {
	// Name is a friendly one, "" to go by the user name.
	Name string
	// Picture is one of [stage.Motifs], a picture of their own that [Store]
	// has saved, or "" for the initials.
	Picture string
}

// Store shows and changes the person of a window. Only the frame thread may
// use it.
type Store struct {
	// dir is where pictures of their own are, "" if there is no place
	dir string
	get func() Person
	set func(*gg.Window, Person) error
	// user is the user name with the computer or domain before it
	user string
	// srcs are the pictures of their own read so far
	srcs map[string]string
	// typed is the name while it is not saved yet
	typed *string
	// reading is set while a picture is made
	reading bool
}

// New is the store over get and set, which saves; pictures of their own go
// to dir.
func New(dir string, get func() Person, set func(*gg.Window, Person) error) *Store {
	st := &Store{dir: dir, get: get, set: set, user: userName(), srcs: map[string]string{}}
	// before the first frame, so that no other picture is seen before it
	if name := get().Picture; own.MatchString(name) && dir != "" {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			st.register(name, data)
		}
	}
	return st
}

func userName() string {
	name := cmp.Or(os.Getenv("USER"), os.Getenv("USERNAME"))
	if u, err := user.Current(); err == nil && u.Username != "" {
		name = u.Username
	}
	host, _ := os.Hostname()
	return withHost(name, host)
}

// withHost is the user name as Windows writes it, with the computer before it:
// other systems tell it without.
func withHost(name, host string) string {
	host, _, _ = strings.Cut(host, ".")
	if name == "" || host == "" || strings.Contains(name, `\`) {
		return name
	}
	return host + `\` + name
}

// own are the names of the pictures the store has saved: only these are ever
// read or removed.
var own = regexp.MustCompile(`^avatar-[0-9a-f]{16}\.png$`)

func (st *Store) register(name string, data []byte) {
	if src, err := gg.RegisterEncodedImage(name, data); err == nil {
		st.srcs[name] = src
	}
}

const stores = "person.store"

// Use makes st the store of w; the window's view calls it each frame.
func Use(w *gg.Window, st *Store) {
	gg.StateMap[string, *Store](w, stores, 1).Set(stores, st)
}

// Of is the store of w, nil if it has none.
func Of(w *gg.Window) *Store {
	if m := gg.StateMapRead[string, *Store](w, stores); m != nil {
		st, _ := m.Get(stores)
		return st
	}
	return nil
}

// Chosen tells whether there is a name or a picture already.
func (st *Store) Chosen() bool { return st.get() != Person{} }

// User is the user name, as `computer\user`.
func (st *Store) User() string { return st.user }

// Name is the name to show: the friendly one, else the user name.
func (st *Store) Name() string {
	if st.typed != nil {
		return cmp.Or(strings.TrimSpace(*st.typed), st.user)
	}
	return cmp.Or(st.get().Name, st.user)
}

// Avatar is the picture to show.
func (st *Store) Avatar() stage.Avatar {
	p := st.get()
	return stage.Avatar{Src: st.srcs[p.Picture], Motif: p.Picture, Name: st.named()}
}

// named is what the initials are of: not of the computer or domain.
func (st *Store) named() string {
	name := st.Name()
	if name == st.user {
		name = name[strings.LastIndex(name, `\`)+1:]
	}
	return name
}

// change saves what fn does to the person.
func (st *Store) change(w *gg.Window, fn func(*Person)) bool {
	p := st.get()
	fn(&p)
	if p == st.get() {
		return true
	}
	if err := st.set(w, p); err != nil {
		kit.Error(w, i18n.T("gui.person.title"), errors.New(i18n.T("settings.save_failed", err)))
		return false
	}
	return true
}

// Commit saves a name that was typed.
func (st *Store) Commit(w *gg.Window) {
	w.AnimationRemove(NameID)
	if st.typed == nil {
		return
	}
	name := []rune(strings.Join(strings.Fields(*st.typed), " "))
	st.typed = nil
	st.change(w, func(p *Person) { p.Name = string(name[:min(len(name), mostName)]) })
}

// NameField is the field for the name. It saves once one stops typing.
func (st *Store) NameField(s *stage.Stage, width float32) gg.View {
	value := st.get().Name
	if st.typed != nil {
		value = *st.typed
	}
	return s.Input(stage.Input{ID: NameID, Value: value, Label: i18n.T("gui.person.name"), Placeholder: st.user, Width: width, Enter: st.Commit,
		Change: func(w *gg.Window, v string) {
			st.typed = &v
			w.AnimationAdd(&gg.Animate{AnimID: NameID, Delay: 700 * time.Millisecond, Callback: func(_ *gg.Animate, w *gg.Window) { st.Commit(w) }})
		}})
}

// face is how large a picture to choose is, with the ring around it.
const (
	face = 44
	ring = face + 10
)

// Pictures are the pictures to choose from, with the button for one of their
// own.
func (st *Store) Pictures(s *stage.Stage, width float32) gg.View {
	const gap = 6
	now := st.get().Picture
	var views []gg.View
	add := func(name, label string, a stage.Avatar) {
		views = append(views, st.choice(s, name, label, now == name || name == "" && st.srcs[now] == "" && !slices.Contains(stage.Motifs, now), a))
	}
	add("", i18n.T("gui.person.initials"), stage.Avatar{Name: st.named()})
	for _, m := range stage.Motifs {
		add(m, i18n.T("gui.person.motif_"+m), stage.Avatar{Motif: m, Name: st.Name()})
	}
	if src := st.srcs[now]; src != "" {
		add(now, i18n.T("gui.person.own"), stage.Avatar{Src: src, Name: st.Name()})
	}
	per := max(1, int((width+gap)/(ring+gap)))
	var rows []gg.View
	for part := range slices.Chunk(views, per) {
		rows = append(rows, stage.Row(0, gap, part...))
	}
	if st.dir != "" {
		label := i18n.T("gui.person.pick")
		if st.srcs[now] != "" {
			label = i18n.T("gui.person.pick_other")
		}
		rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Padding: gg.NewPadding(6, 0, 0, 0), Content: []gg.View{
			s.Button(stage.Button{ID: OwnID, Label: label, Icon: stage.IconUpload, Busy: st.reading, Do: st.browse})}})))
	}
	return stage.Column(0, gap, rows...)
}

func (st *Store) choice(s *stage.Stage, name, label string, on bool, a stage.Avatar) gg.View {
	id := stage.ChoiceID(PictureID, cmp.Or(name, initials))
	return s.Hint(id+"_tip", label, gg.ViewFunc(func(w *gg.Window) gg.View {
		c := stage.Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnEnter: true, ClickOnSpace: true, Width: ring, Height: ring, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(ring / 2),
			HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover}, A11YRole: gg.AccessRoleRadioButton, A11YCfg: gg.A11YCfg{A11YLabel: label},
			OnClick: func(ctx gg.EventCtx) {
				ctx.Consume()
				st.change(ctx.Window, func(p *Person) { p.Picture = name })
			}, Content: []gg.View{s.Avatar(a, face)}})
		if on {
			c.ColorBorder, c.SizeBorder, c.A11YState = s.Accent, gg.BorderPx(2), gg.AccessStateChecked
		}
		if stage.Focused(w, w.EffID(id)) {
			s.Ring(&c)
		}
		return gg.Row(c)
	}))
}

// browse picks a file in the system's dialog.
func (st *Store) browse(w *gg.Window) {
	w.NativeOpenDialog(gg.NativeOpenDialogCfg{Title: i18n.T("gui.person.pick"), Filters: []gg.NativeFileFilter{{Name: i18n.T("gui.person.pictures"), Extensions: []string{"png", "jpg", "jpeg", "gif"}}},
		OnDone: func(r gg.NativeDialogResult, w *gg.Window) {
			if paths := r.PathStrings(); r.Status == gg.DialogOK && len(paths) == 1 {
				st.Take(w, paths[0])
			}
		}})
}

// Take makes the picture at path the one of the person.
func (st *Store) Take(w *gg.Window, path string) {
	st.reading = true
	type made struct {
		name string
		data []byte
	}
	kit.Load(w, func(context.Context) (made, error) {
		data, err := round(path)
		if err != nil {
			return made{}, errors.New(i18n.T("gui.person.unreadable", err))
		}
		sum := sha256.Sum256(data)
		name := "avatar-" + hex.EncodeToString(sum[:8]) + ".png"
		if err := write(filepath.Join(st.dir, name), data); err != nil {
			return made{}, errors.New(i18n.T("settings.save_failed", err))
		}
		return made{name, data}, nil
	}, func(w *gg.Window, m made, err error) {
		st.reading = false
		if err != nil {
			kit.Error(w, i18n.T("gui.person.title"), err)
			return
		}
		before := st.get().Picture
		st.register(m.name, m.data)
		if st.change(w, func(p *Person) { p.Picture = m.name }) && before != m.name && own.MatchString(before) {
			// nothing shows the one before any more
			delete(st.srcs, before)
			kit.Go(w, func(context.Context) error { return os.Remove(filepath.Join(st.dir, before)) }, nil)
		}
	})
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create the folder: %w", err)
	}
	return os.WriteFile(path, data, 0o600)
}
