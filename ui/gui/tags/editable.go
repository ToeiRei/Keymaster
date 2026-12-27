// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file lets the tags of one record be added and removed where they are
// shown.
package tags

import (
	"context"
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Editable are the tags of one record, added and removed where they are shown.
type Editable struct {
	// ID starts those of the tags, see [stage.TagEdit].
	ID   string
	Of   []string
	Meta *Meta
	// Show lists what has a tag, ShowLabel says so.
	Show      func(w *gg.Window, tag string)
	ShowLabel string
	// Risk says who loses access without a tag, "" if nobody does. If it says
	// something, one is asked first.
	Risk func(tag string) string
	// Save changes the tags, Done is called once that is over.
	// Busy tells that what Risk goes by is just being loaded again.
	Busy     func() bool
	Save     func(ctx context.Context, add, remove []string) error
	Done     func(*gg.Window)
	OnEscape func(*gg.Window)
}

// changing holds the IDs of the tags that are being saved.
const changing = "tags.changing"

// settled tells whether the last change is through. Until then nobody knows
// who would lose access by the next one, so there is none.
func (e Editable) settled(w *gg.Window) bool {
	m := gg.StateMapRead[string, bool](w, changing)
	return (m == nil || !m.Contains(e.ID)) && !e.Busy()
}

func (e Editable) change(w *gg.Window, add, remove []string) {
	if !e.settled(w) {
		return
	}
	gg.StateMap[string, bool](w, changing, 8).Set(e.ID, true)
	kit.Go(w, func(ctx context.Context) error { return e.Save(ctx, add, remove) }, func(w *gg.Window, err error) {
		gg.StateMap[string, bool](w, changing, 8).Delete(e.ID)
		if err != nil {
			kit.Error(w, i18n.T("tags.change.btn"), err)
		}
		e.Done(w)
	})
}

func (e Editable) remove(w *gg.Window, tag string) {
	if !e.settled(w) {
		return
	}
	do := func(w *gg.Window) { e.change(w, nil, []string{tag}) }
	if risk := e.Risk(tag); risk != "" {
		kit.ConfirmDanger(w, i18n.T("gui.tags.edit.remove", tag), risk, i18n.T("gui.tags.edit.remove_btn"), do)
		return
	}
	do(w)
}

func (e Editable) tag(name string) stage.Tag {
	hue, _ := kit.Hue(e.Meta.Color(name))
	return stage.Tag{Text: name, Color: hue}
}

// View draws the tags in as many lines of width as they take.
func (e Editable) View(s *stage.Stage, width float32) gg.View {
	shown := make([]stage.Tag, len(e.Of))
	for i, name := range e.Of {
		shown[i] = e.tag(name)
	}
	var options []stage.Option
	for _, name := range e.Meta.Names() {
		if !slices.Contains(e.Of, name) {
			options = append(options, stage.Option{Value: name, Label: name, Color: e.tag(name).Color})
		}
	}
	return s.EditTags(stage.TagEdit{
		ID: e.ID, Tags: shown, OnEscape: e.OnEscape,
		Remove:      e.remove,
		RemoveLabel: func(tag string) string { return i18n.T("gui.tags.edit.remove", tag) },
		Items: func(tag string) []stage.Item {
			return []stage.Item{
				{ID: e.ID + "_show", Icon: stage.IconSearch, Label: e.ShowLabel, Do: func(w *gg.Window) { e.Show(w, tag) }},
				{ID: e.ID + "_drop", Icon: stage.IconCross, Label: i18n.T("gui.tags.edit.remove_btn"), Danger: true, Line: true, Do: func(w *gg.Window) { e.remove(w, tag) }},
			}
		},
		Add: stage.Picker{
			Label: i18n.T("gui.tags.edit.add"), Options: options, Search: true, SearchText: i18n.T("gui.tags.edit.search"), NoMatches: i18n.T("tags.form.unknown"),
			Other: func(typed string) (stage.Option, bool) {
				name, err := client.NormalizeTag(typed)
				if err != nil || name == "" || slices.Contains(e.Of, name) || slices.Contains(e.Meta.Names(), name) {
					return stage.Option{}, false
				}
				return stage.Option{Value: name, Label: name, Note: i18n.T("tags.form.new"), Color: e.tag(name).Color}, true
			},
			Pick: func(w *gg.Window, names []string) { e.change(w, names, nil) },
		},
	}, width)
}
