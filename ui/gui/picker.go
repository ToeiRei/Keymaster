// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"context"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// ProfileChoice is a profile to start on: its name and database type.
type ProfileChoice struct {
	Name, Database string
}

// IDs of the profile picker, for tests.
const (
	PickListID  = "pick_profiles"
	PickStartID = "pick_start"
	PickQuitID  = "pick_quit"
)

// picker is the profile picker's state.
type picker struct {
	choices          []ProfileChoice
	selected, chosen string
}

// PickProfile asks in a small window which profile to start on and returns
// its name; "" when the window is closed without a choice.
func PickProfile(ctx context.Context, choices []ProfileChoice, theme string) (string, error) {
	p := newPicker(choices)
	err := open(ctx, gg.WindowCfg{
		State:  p,
		Title:  "Keymaster",
		Width:  440,
		Height: 380,

		OnInit: func(w *gg.Window) {
			gg.SetLocale(kit.Locale())
			kit.ApplyTheme(w, theme)
			w.SetView(pickerView)
			quitOnEscape(w)
			w.QueueCommand(func(w *gg.Window) { w.SetFocus(PickListID) })
		},
	})
	return p.chosen, err
}

func newPicker(choices []ProfileChoice) *picker {
	p := &picker{choices: choices}
	if len(choices) > 0 {
		p.selected = choices[0].Name
	}
	return p
}

// start takes the selected profile and closes the window.
func (p *picker) start(w *gg.Window) {
	if p.selected != "" {
		p.chosen = p.selected
		w.Close()
	}
}

// quitOnEscape closes the window on Escape, before the list takes the key.
func quitOnEscape(w *gg.Window) {
	_ = w.RegisterCommand(gg.Command{
		ID:       "pick_escape",
		Shortcut: gg.Shortcut{Key: gg.KeyEscape},
		Global:   true,
		Execute:  func(_ *gg.Event, w *gg.Window) { w.Close() },
	})
}

func pickerView(w *gg.Window) gg.View {
	p := gg.State[picker](w)
	options := make([]gg.ListboxOption, len(p.choices))
	for i, c := range p.choices {
		options[i] = gg.NewListboxOption(c.Name, c.Name+"  ·  "+c.Database, c.Name)
	}
	return gg.Column(gg.ContainerCfg{
		Sizing:  gg.FillFill,
		Padding: gg.PaddingLarge,
		Spacing: gg.SpacingMedium,

		Content: []gg.View{
			kit.Title("Keymaster"),
			kit.Wrapped(tr("profile.pick")),
			gg.Listbox(gg.ListboxCfg{
				ID:          PickListID,
				Sizing:      gg.FillFill,
				SelectedIDs: []string{p.selected},
				Data:        options,
				A11YCfg:     gg.A11YCfg{A11YLabel: tr("profile.pick")},
				OnSelect: func(ids []string, ctx gg.EventCtx) {
					if len(ids) == 1 {
						p.selected = ids[0]
					}
					// the list keeps Enter to itself
					if e := ctx.Event; e != nil && e.Type == gg.EventKeyDown && e.KeyCode == gg.KeyEnter {
						p.start(ctx.Window)
					}
				},
			}),
			kit.Buttons(
				kit.Button(PickQuitID, tr("gui.pick_quit"), func(w *gg.Window) { w.Close() }),
				kit.PrimaryButton(PickStartID, tr("gui.pick_start"), p.start, kit.Disabled(p.selected == "")),
			),
		},
	})
}
