// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// ProfileChoice is a profile to start on: its name and database type.
type ProfileChoice struct {
	Name, Database string
}

// profileLabel names the database in the header: "event · sqlite", or the
// type alone without a profile.
func profileLabel(profile, database string) string {
	if profile == "" {
		return database
	}
	return profile + " · " + database
}

// profilePicker asks which profile to start on.
type profilePicker struct {
	stack  *layout.Stack
	help   *widget.KeyHelp
	chosen string
}

// [profilePicker] implements [kit.Component]
var _ kit.Component = (*profilePicker)(nil)

// [profilePicker] implements [kit.Container]
var _ kit.Container = (*profilePicker)(nil)

// [profilePicker] implements [kit.Keyed]
var _ kit.Keyed = (*profilePicker)(nil)

func newProfilePicker(choices []ProfileChoice) *profilePicker {
	p := &profilePicker{help: widget.NewKeyHelp()}
	width := 0
	for _, ch := range choices {
		width = max(width, len(ch.Name))
	}
	list := widget.NewList(choices, func(ch ProfileChoice) string {
		return fmt.Sprintf("%-*s  %s", width, ch.Name, ch.Database)
	}, func(_ *kit.Ctx, items []ProfileChoice) tea.Cmd {
		p.chosen = items[0].Name
		return tea.Quit
	})
	p.stack = layout.NewStack(layout.Vertical,
		layout.Item{Comp: &header{logoTitle, "", "profile.pick"}, Size: layout.Func(headerHeight)},
		layout.Item{Comp: list, Size: layout.Flex(1)},
		layout.Item{Comp: &footer{p.help}, Size: layout.Fit()},
	)
	p.stack.Focus = 1
	return p
}

func (p *profilePicker) Children() []kit.Component   { return []kit.Component{p.stack} }
func (p *profilePicker) FocusedChild() kit.Component { return p.stack }

func (p *profilePicker) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(p.stack, 0, 0, w, h) }

func (p *profilePicker) Bindings(*kit.Ctx) []kit.Binding {
	quit := func(*kit.Ctx) tea.Cmd { return tea.Quit }
	return []kit.Binding{{Key: keys.Cancel(), Do: quit}, {Key: keys.Quit(), Do: quit}}
}

// PickProfile asks which profile to start on and returns its name; "" when
// the user quits without choosing.
func PickProfile(ctx context.Context, choices []ProfileChoice, prefs Prefs) (string, error) {
	p := newProfilePicker(choices)
	if err := kit.Run(ctx, p, appOptions(p.help, prefs.Theme, "")...); err != nil {
		return "", err
	}
	return p.chosen, nil
}
